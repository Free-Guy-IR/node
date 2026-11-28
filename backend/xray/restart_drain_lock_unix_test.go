//go:build !windows

package xray

import (
	"context"
	"errors"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"
	statsCommand "github.com/xtls/xray-core/app/stats/command"

	"github.com/pasarguard/node/common"
)

type heldStatsService struct {
	statsCommand.UnimplementedStatsServiceServer
	mu       sync.Mutex
	counters map[string]int64
	hold     chan struct{}
	holding  chan struct{}
	hang     bool
	queries  int
}

func (s *heldStatsService) GetSysStats(context.Context, *statsCommand.SysStatsRequest) (*statsCommand.SysStatsResponse, error) {
	return &statsCommand.SysStatsResponse{}, nil
}

func (s *heldStatsService) QueryStats(ctx context.Context, req *statsCommand.QueryStatsRequest) (*statsCommand.QueryStatsResponse, error) {
	s.mu.Lock()
	s.queries++
	if s.hang {
		s.mu.Unlock()
		<-ctx.Done()
		return nil, ctx.Err()
	}
	resp := &statsCommand.QueryStatsResponse{}
	for name, value := range s.counters {
		if !strings.Contains(name, req.GetPattern()) {
			continue
		}
		resp.Stat = append(resp.Stat, &statsCommand.Stat{Name: name, Value: value})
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

func (s *heldStatsService) add(name string, value int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counters[name] += value
}

func (s *heldStatsService) countQueries(hang bool) func() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hang, s.queries = hang, 0
	return func() int {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.queries
	}
}

func (s *heldStatsService) holdNextQuery() (<-chan struct{}, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	hold, holding := make(chan struct{}), make(chan struct{})
	s.hold, s.holding = hold, holding
	return holding, sync.OnceFunc(func() { close(hold) })
}

func rawCoreDownlink(t *testing.T, back *Xray, email string) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	name := "user>>>" + email + ">>>traffic>>>downlink"
	resp, err := (*back.handler.StatsServiceClient).QueryStats(ctx, &statsCommand.QueryStatsRequest{Pattern: name})
	if err != nil {
		t.Fatalf("QueryStats on the running core: %v", err)
	}
	for _, stat := range resp.GetStat() {
		if stat.GetName() == name {
			return stat.GetValue()
		}
	}
	return 0
}

func TestVersionDoesNotWaitBehindARestartDrainingAStoppedCore(t *testing.T) {
	forEachXrayBinary(t, func(t *testing.T, binary string) {
		back, _ := startSessionBackend(t, binary, sessionUser("1.alice", uuid.New(), sessionTestInbound))
		pid := liveCorePID(back)
		if err := syscall.Kill(pid, syscall.SIGSTOP); err != nil {
			t.Fatal(err)
		}
		resume := sync.OnceFunc(func() { _ = syscall.Kill(pid, syscall.SIGCONT) })
		defer resume()

		config := back.activeConfig()
		restarted := make(chan error, 1)
		go func() { restarted <- back.restartCoreWithConfig(config) }()
		time.Sleep(time.Second)

		asked := time.Now()
		answered := make(chan time.Duration, 1)
		go func() {
			_ = back.Version()
			answered <- time.Since(asked)
		}()
		select {
		case waited := <-answered:
			select {
			case err := <-restarted:
				t.Fatalf("the restart of the stopped core ended before Version was asked: %v", err)
			default:
			}
			t.Logf("Version answered in %s while the restart drained the stopped core", waited.Round(time.Millisecond))
		case <-time.After(time.Second):
			resume()
			t.Errorf("Version waited over 1s behind the restart draining the stopped core, it answered after %s", (<-answered).Round(time.Millisecond))
		}
		resume()
		if err := <-restarted; err != nil {
			t.Fatalf("restart: %v", err)
		}
	})
}

func TestAPanelReadBetweenTheRestartDrainAndItsLockBillsEachByteOnce(t *testing.T) {
	forEachXrayBinary(t, func(t *testing.T, binary string) {
		aliceID := uuid.New()
		back, inboundPort := startSessionBackend(t, binary, sessionUser("1.alice", aliceID, sessionTestInbound))
		first := downloadToEnd(t, inboundPort, aliceID, 8<<20)
		waitForCounters(t, back, common.StatType_UsersStat, []string{"1.alice"}, downlink("1.alice", first))
		pid := liveCorePID(back)
		config := back.activeConfig()

		back.mu.RLock()
		release := sync.OnceFunc(back.mu.RUnlock)
		defer release()
		restarted := make(chan error, 1)
		go func() { restarted <- back.restartCoreWithConfig(config) }()
		waitUntil(t, "the restart drained the core while a reader held the lock", func() bool {
			return rawCoreDownlink(t, back, "1.alice") == 0
		})

		second := downloadToEnd(t, inboundPort, aliceID, 4<<20)
		waitUntil(t, "the core counted the traffic that followed the drain", func() bool {
			return rawCoreDownlink(t, back, "1.alice") == second
		})
		expectCounters(t, "the users read between the drain and the lock", onlyNames(mustReadCounters(t, back, common.StatType_UsersStat, true), "1.alice"), downlink("1.alice", first+second))
		if got := liveCorePID(back); got != pid {
			t.Fatalf("the core was replaced (pid %d, now %d) while a reader held the lock", pid, got)
		}

		release()
		if err := <-restarted; err != nil {
			t.Fatalf("restart: %v", err)
		}
		if liveCorePID(back) == pid {
			t.Fatalf("the restart kept pid %d", pid)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := back.checkXrayStatus(ctx); err != nil {
			t.Fatalf("the restarted core never answered: %v", err)
		}
		expectCounters(t, "the users read after the restart", onlyNames(mustReadCounters(t, back, common.StatType_UsersStat, true), "1.alice"), map[string]int64{})
	})
}

func TestTrafficCountedWhileARestartWaitsForItsLockIsBilled(t *testing.T) {
	forEachXrayBinary(t, func(t *testing.T, binary string) {
		aliceID := uuid.New()
		back, inboundPort := startSessionBackend(t, binary, sessionUser("1.alice", aliceID, sessionTestInbound))
		first := downloadToEnd(t, inboundPort, aliceID, 8<<20)
		waitForCounters(t, back, common.StatType_UsersStat, []string{"1.alice"}, downlink("1.alice", first))
		pid := liveCorePID(back)
		config := back.activeConfig()

		back.mu.RLock()
		release := sync.OnceFunc(back.mu.RUnlock)
		defer release()
		restarted := make(chan error, 1)
		go func() { restarted <- back.restartCoreWithConfig(config) }()
		waitUntil(t, "the restart drained the core while a reader held the lock", func() bool {
			return rawCoreDownlink(t, back, "1.alice") == 0
		})
		second := downloadToEnd(t, inboundPort, aliceID, 4<<20)
		waitUntil(t, "the core counted the traffic that followed the drain", func() bool {
			return rawCoreDownlink(t, back, "1.alice") == second
		})

		release()
		if err := <-restarted; err != nil {
			t.Fatalf("restart: %v", err)
		}
		if liveCorePID(back) == pid {
			t.Fatalf("the restart kept pid %d", pid)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := back.checkXrayStatus(ctx); err != nil {
			t.Fatalf("the restarted core never answered: %v", err)
		}
		expectCounters(t, "the users read after the restart", onlyNames(mustReadCounters(t, back, common.StatType_UsersStat, true), "1.alice"), downlink("1.alice", first+second))
	})
}

func TestAShutdownWaitsForARestartDrainInFlightAndHandsItsCountersOver(t *testing.T) {
	const alice = "user>>>1.alice>>>traffic>>>downlink"
	stats := &heldStatsService{counters: map[string]int64{}}
	x := newFakeCoreXray(t, stats)
	if err := x.restartCoreWithConfig(x.config); err != nil {
		t.Fatal(err)
	}
	stats.add(alice, 1000)
	holding, release := stats.holdNextQuery()
	defer release()

	restarted := make(chan error, 1)
	go func() { restarted <- x.restartCoreWithConfig(x.config) }()
	select {
	case <-holding:
	case <-time.After(10 * time.Second):
		t.Fatal("the restart never drained the core")
	}

	shutDown := make(chan struct{})
	go func() {
		x.Shutdown()
		close(shutDown)
	}()
	var handed map[string]int64
	taken := false
	select {
	case <-shutDown:
		handed, taken = x.TakeUnreadCounters(), true
	case <-time.After(300 * time.Millisecond):
	}
	release()
	select {
	case <-shutDown:
	case <-time.After(10 * time.Second):
		t.Fatal("the shutdown never finished")
	}
	if !taken {
		handed = x.TakeUnreadCounters()
	}
	if err := <-restarted; err != nil && !errors.Is(err, errShutDown) {
		t.Fatalf("the restart that raced the shutdown: %v", err)
	}
	if len(handed) != 1 || handed[alice] != 1000 {
		t.Fatalf("the shutdown handed over %v, want the 1000 bytes the restart drain had in flight", handed)
	}
}

func TestARestartDrainsAgainUnderTheLockOnlyWhenTheFirstDrainAnswered(t *testing.T) {
	stats := &heldStatsService{counters: map[string]int64{}}
	x := newFakeCoreXray(t, stats)
	if err := x.restartCoreWithConfig(x.config); err != nil {
		t.Fatal(err)
	}

	queries := stats.countQueries(false)
	if err := x.restartCoreWithConfig(x.config); err != nil {
		t.Fatal(err)
	}
	if got := queries(); got != 2 {
		t.Fatalf("a restart of a core that answers drained it %d times, want 2", got)
	}

	queries = stats.countQueries(true)
	started := time.Now()
	if err := x.restartCoreWithConfig(x.config); err != nil {
		t.Fatal(err)
	}
	if got := queries(); got != 1 {
		t.Fatalf("a restart of a core whose drain did not answer drained it %d times, want 1", got)
	}
	t.Logf("the restart of a core whose drain did not answer took %s", time.Since(started).Round(time.Millisecond))
}
