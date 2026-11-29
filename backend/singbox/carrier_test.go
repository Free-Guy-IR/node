//go:build !windows

package singbox

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/pasarguard/node/backend/singbox/api"
	statscmd "github.com/pasarguard/node/backend/singbox/api/proto"
	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/config"
)

type heldSingBoxStats struct {
	statscmd.UnimplementedStatsServiceServer
	mu       sync.Mutex
	counters map[string]int64
	hold     chan struct{}
	holding  chan struct{}
}

func (s *heldSingBoxStats) GetSysStats(context.Context, *statscmd.SysStatsRequest) (*statscmd.SysStatsResponse, error) {
	return &statscmd.SysStatsResponse{Uptime: 1}, nil
}

func (s *heldSingBoxStats) QueryStats(_ context.Context, req *statscmd.QueryStatsRequest) (*statscmd.QueryStatsResponse, error) {
	s.mu.Lock()
	resp := &statscmd.QueryStatsResponse{}
	for name, value := range s.counters {
		if !ledgerMatches(name, req.GetPatterns()) {
			continue
		}
		resp.Stat = append(resp.Stat, &statscmd.Stat{Name: name, Value: value})
		if req.GetReset_() {
			s.counters[name] = 0
		}
	}
	hold, holding := s.hold, s.holding
	s.hold, s.holding = nil, nil
	s.mu.Unlock()
	if hold != nil {
		close(holding)
		<-hold
	}
	return resp, nil
}

func (s *heldSingBoxStats) add(name string, value int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counters[name] += value
}

func (s *heldSingBoxStats) holdNextQuery() (<-chan struct{}, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	hold, holding := make(chan struct{}), make(chan struct{})
	s.hold, s.holding = hold, holding
	return holding, sync.OnceFunc(func() { close(hold) })
}

func newHeldSingBox(t *testing.T, stats *heldSingBoxStats) *SingBox {
	t.Helper()
	dir := t.TempDir()
	exe := filepath.Join(dir, "sing-box-carrier-model")
	script := "#!/bin/sh\ncase \"$1\" in version) echo \"sing-box version 1.0.0-carrier-model\"; exit 0;; esac\nexec sleep 300\n"
	if err := os.WriteFile(exe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	statscmd.RegisterStatsServiceServer(server, stats)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	client, err := api.NewClient(listener.Addr().(*net.TCPAddr).Port)
	if err != nil {
		t.Fatal(err)
	}

	cfg, err := NewConfig(`{"log":{"level":"error"},"inbounds":[{"type":"vless","tag":"vless-in","listen":"127.0.0.1","listen_port":1,"users":[]}],"outbounds":[{"type":"direct"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	core, err := NewCore(exe, filepath.Join(dir, "config"), 64, 64)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := core.Start(cfg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(core.Stop)
	return &SingBox{config: cfg, cfg: &config.Config{StartupLogTailSize: 64}, core: core, client: client, cancelFunc: func() {}}
}

func TestUnreadCountersTakenFromOneSingBoxAreBilledOnceByTheNext(t *testing.T) {
	old, oldCore := newLedgerSingBox(t)
	oldCore.add("user>>>1.alice>>>traffic>>>downlink", 1000)
	oldCore.add(ledgerHy2Down, 700)
	expectLedger(t, "outbounds read on the old backend", mustLedgerRead(t, old, common.StatType_Outbounds, "", true), map[string]int64{"Hysteria2/downlink": 700})
	oldCore.add(ledgerHy2Down, 50)
	old.keepUnreadCounters(context.Background())

	carried := old.TakeUnreadCounters()
	if again := old.TakeUnreadCounters(); len(again) != 0 {
		t.Fatalf("the old backend still holds %v after it handed its counters over", again)
	}
	next, _ := newLedgerSingBox(t)
	next.AdoptUnreadCounters(carried)

	expectLedger(t, "users", billedUsers(t, next, common.StatType_UsersStat, "", true), map[string]int64{"1.alice/downlink": 1000})
	expectLedger(t, "users read again", billedUsers(t, next, common.StatType_UsersStat, "", true), map[string]int64{})
	expectLedger(t, "outbounds", mustLedgerRead(t, next, common.StatType_Outbounds, "", true), map[string]int64{"Hysteria2/downlink": 50})
	expectLedger(t, "inbounds", mustLedgerRead(t, next, common.StatType_Inbounds, "", true), map[string]int64{"Hysteria2/downlink": 750})
	expectLedger(t, "inbounds read again", mustLedgerRead(t, next, common.StatType_Inbounds, "", true), map[string]int64{})
}

func TestASingBoxShutdownWaitsForARestartDrainInFlightAndHandsItsCountersOver(t *testing.T) {
	const alice = "user>>>1.alice>>>traffic>>>downlink"
	stats := &heldSingBoxStats{counters: map[string]int64{}}
	sb := newHeldSingBox(t, stats)
	stats.add(alice, 1000)
	holding, release := stats.holdNextQuery()
	defer release()

	restarted := make(chan error, 1)
	go func() { restarted <- sb.restartCoreWithConfig(sb.config) }()
	select {
	case <-holding:
	case <-time.After(10 * time.Second):
		t.Fatal("the restart never drained the core")
	}

	shutDown := make(chan struct{})
	go func() {
		sb.Shutdown()
		close(shutDown)
	}()
	var handed map[string]int64
	taken := false
	select {
	case <-shutDown:
		handed, taken = sb.TakeUnreadCounters(), true
	case <-time.After(300 * time.Millisecond):
	}
	release()
	select {
	case <-shutDown:
	case <-time.After(10 * time.Second):
		t.Fatal("the shutdown never finished")
	}
	if !taken {
		handed = sb.TakeUnreadCounters()
	}
	if err := <-restarted; err != nil && !errors.Is(err, errShutDown) {
		t.Fatalf("the restart that raced the shutdown: %v", err)
	}
	users := map[string]int64{}
	for name, value := range handed {
		if strings.HasPrefix(name, userCounterPrefix) {
			users[name] = value
		}
	}
	if len(users) != 1 || users[alice] != 1000 {
		t.Fatalf("the shutdown handed over %v, want the 1000 bytes the restart drain had in flight", handed)
	}
}
