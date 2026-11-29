package singbox

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/config"
)

func singBoxUnderTest(t *testing.T) string {
	t.Helper()
	binary := os.Getenv("SINGBOX_SMOKE_BINARY")
	if binary == "" {
		t.Skip("SINGBOX_SMOKE_BINARY names no sing-box binary")
	}
	return binary
}

func singBoxPID(sb *SingBox) int {
	state := sb.core.state.Load()
	if state == nil || state.cmd == nil || state.cmd.Process == nil {
		return 0
	}
	return state.cmd.Process.Pid
}

func sizedTarget(t *testing.T, size int) *net.TCPAddr {
	t.Helper()
	listener, err := net.Listen("tcp4", net.JoinHostPort(userTrafficHost(t), "0"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		chunk := make([]byte, 32*1024)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				for left := size; left > 0; {
					n, err := conn.Write(chunk[:min(left, len(chunk))])
					left -= n
					if err != nil {
						return
					}
				}
			}()
		}
	}()
	return listener.Addr().(*net.TCPAddr)
}

func vlessDownload(t *testing.T, port int, id uuid.UUID, size int) int64 {
	t.Helper()
	target := sizedTarget(t, size)
	conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	request := []byte{0}
	request = append(request, id[:]...)
	request = append(request, 0, 1)
	request = binary.BigEndian.AppendUint16(request, uint16(target.Port))
	request = append(request, 1)
	request = append(request, target.IP.To4()...)
	if _, err := conn.Write(request); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	received, err := io.Copy(io.Discard, conn)
	if err != nil || received < int64(size) {
		t.Fatalf("a %d byte download through sing-box received %d bytes (err %v)", size, received, err)
	}
	return int64(size)
}

func singBoxUserBytes(t *testing.T, sb *SingBox, email string, reset bool) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := sb.GetStats(ctx, &common.StatRequest{Type: common.StatType_UsersStat, Reset_: reset})
	if err != nil {
		t.Fatalf("GetStats(UsersStat, reset=%v): %v", reset, err)
	}
	var total int64
	for _, stat := range resp.GetStats() {
		if stat.GetName() == email {
			total += stat.GetValue()
		}
	}
	return total
}

func waitForSingBoxUserBytes(t *testing.T, sb *SingBox, email string, want int64) int64 {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got := singBoxUserBytes(t, sb, email, false)
		if got >= want || time.Now().After(deadline) {
			return got
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func vlessSingBoxUser(email string, id uuid.UUID) *common.User {
	return &common.User{Email: email, Inbounds: []string{"vless-in"}, Proxies: &common.Proxy{Vless: &common.Vless{Id: id.String()}}}
}

func startVlessSingBox(t *testing.T, users ...*common.User) (*SingBox, int) {
	t.Helper()
	bin := singBoxUnderTest(t)
	port := loopbackPortsBelowTheEphemeralRange(t, 1)
	sbConfig, err := NewConfig(fmt.Sprintf(`{
		"log": {"level": "warn"},
		"inbounds": [{"type": "vless", "tag": "vless-in", "listen": "127.0.0.1", "listen_port": %d, "users": []}],
		"outbounds": [{"type": "direct"}]
	}`, port))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	statsPort, clashPort := singBoxAPIPorts(t)
	sb, err := New(ctx, sbConfig, users, statsPort, clashPort, &config.Config{
		SingBoxExecutablePath: bin,
		GeneratedConfigPath:   t.TempDir(),
		LogBufferSize:         1000,
		StartupLogTailSize:    200,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(sb.Shutdown)
	t.Logf("sing-box under test: %s", sb.Version())
	return sb, port
}

func rawSingBoxCounters(t *testing.T, sb *SingBox) map[string]int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := sb.client.QueryStats(ctx, "", false)
	if err != nil {
		t.Fatalf("QueryStats on the running core: %v", err)
	}
	out := map[string]int64{}
	for _, stat := range resp.GetStat() {
		if stat.GetValue() != 0 {
			out[stat.GetName()] = stat.GetValue()
		}
	}
	return out
}

func billedSingBoxCounters(t *testing.T, sb *SingBox, statType common.StatType) map[string]int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := sb.GetStats(ctx, &common.StatRequest{Type: statType, Reset_: true})
	if err != nil {
		t.Fatalf("GetStats(%s, reset): %v", statType, err)
	}
	out := map[string]int64{}
	for _, stat := range resp.GetStats() {
		if stat.GetValue() != 0 {
			out[stat.GetName()+">>>"+stat.GetLink()+">>>"+stat.GetType()] += stat.GetValue()
		}
	}
	return out
}

func withPrefix(counters map[string]int64, prefix string) map[string]int64 {
	out := map[string]int64{}
	for name, value := range counters {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			out[rest] = value
		}
	}
	return out
}

func expectSingBoxCounters(t *testing.T, what string, got, want map[string]int64) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func waitForSingBoxAPI(t *testing.T, sb *SingBox) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, err := sb.GetSysStats(ctx)
		cancel()
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the restarted core never answered: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func expectUnreadTrafficBilledOnce(t *testing.T, sb *SingBox, before map[string]int64) {
	t.Helper()
	users := withPrefix(before, "user>>>")
	inbounds := withPrefix(before, "inbound>>>")
	if len(users) == 0 || len(inbounds) == 0 {
		t.Fatalf("the core held no user or inbound traffic before the restart: %v", before)
	}
	expectSingBoxCounters(t, "users billed after the restart", billedSingBoxCounters(t, sb, common.StatType_UsersStat), users)
	expectSingBoxCounters(t, "inbounds billed after the restart", billedSingBoxCounters(t, sb, common.StatType_Inbounds), inbounds)
	expectSingBoxCounters(t, "outbounds billed after the restart", billedSingBoxCounters(t, sb, common.StatType_Outbounds), inbounds)
	expectSingBoxCounters(t, "users billed again", billedSingBoxCounters(t, sb, common.StatType_UsersStat), map[string]int64{})
	expectSingBoxCounters(t, "inbounds billed again", billedSingBoxCounters(t, sb, common.StatType_Inbounds), map[string]int64{})
}

func TestASingBoxFullSyncThatAddsAUserKeepsTheCoreAndTheUnreadTraffic(t *testing.T) {
	aliceID, carolID := uuid.New(), uuid.New()
	alice := vlessSingBoxUser("1.alice", aliceID)
	sb, port := startVlessSingBox(t, alice)

	moved := vlessDownload(t, port, aliceID, 24<<20)
	before := waitForSingBoxUserBytes(t, sb, "1.alice", moved)
	pid := singBoxPID(sb)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := sb.SyncUsers(ctx, []*common.User{alice, vlessSingBoxUser("3.carol", carolID)}); err != nil {
		t.Fatalf("a full sync that adds carol: %v", err)
	}
	restarted := singBoxPID(sb) != pid
	after := singBoxUserBytes(t, sb, "1.alice", true)
	t.Logf("1.alice moved %d bytes, %d unread before the full sync; the full sync restarted the core: %v; read after it: %d", moved, before, restarted, after)
	if restarted {
		t.Errorf("a full sync that adds a user restarted sing-box")
	}
	if after < before {
		t.Errorf("a full sync that adds a user lost %d unread bytes of 1.alice", before-after)
	}
}

func TestAUserAddedToARunningSingBoxIsBilled(t *testing.T) {
	aliceID, carolID := uuid.New(), uuid.New()
	alice := vlessSingBoxUser("1.alice", aliceID)
	sb, port := startVlessSingBox(t, alice)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pid := singBoxPID(sb)
	if err := sb.SyncUsers(ctx, []*common.User{alice, vlessSingBoxUser("3.carol", carolID)}); err != nil {
		t.Fatalf("a full sync that adds carol: %v", err)
	}
	moved := vlessDownload(t, port, carolID, 16<<20)
	billed := waitForSingBoxUserBytes(t, sb, "3.carol", moved)
	t.Logf("carol, added while the core ran (restarted %v), moved %d bytes and was billed %d", singBoxPID(sb) != pid, moved, billed)
	if billed < moved {
		t.Errorf("carol, added to a running core, moved %d bytes but %d were counted", moved, billed)
	}
}

func TestASingBoxRestartKeepsTheUnreadTraffic(t *testing.T) {
	aliceID := uuid.New()
	sb, port := startVlessSingBox(t, vlessSingBoxUser("1.alice", aliceID))

	moved := vlessDownload(t, port, aliceID, 24<<20)
	waitForSingBoxUserBytes(t, sb, "1.alice", moved)
	before := rawSingBoxCounters(t, sb)
	pid := singBoxPID(sb)
	started := time.Now()
	if err := sb.Restart(); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	if singBoxPID(sb) == pid {
		t.Fatalf("Restart kept pid %d", pid)
	}
	waitForSingBoxAPI(t, sb)
	t.Logf("1.alice moved %d bytes; the core held %v before the restart, which took %s", moved, before, time.Since(started).Round(time.Millisecond))
	expectUnreadTrafficBilledOnce(t, sb, before)
}

func TestAUserSyncWhoseHotReloadFailsRestartsAndKeepsTheUnreadTraffic(t *testing.T) {
	aliceID, carolID := uuid.New(), uuid.New()
	alice := vlessSingBoxUser("1.alice", aliceID)
	sb, port := startVlessSingBox(t, alice)

	moved := vlessDownload(t, port, aliceID, 24<<20)
	waitForSingBoxUserBytes(t, sb, "1.alice", moved)
	before := rawSingBoxCounters(t, sb)
	pid := singBoxPID(sb)

	unreachable := loopbackPortsBelowTheEphemeralRange(t, 1)
	sb.config.mu.Lock()
	sb.config.clashPort = unreachable
	sb.config.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := sb.SyncUsers(ctx, []*common.User{alice, vlessSingBoxUser("3.carol", carolID)}); err != nil {
		t.Fatalf("a full sync that adds carol while the hot-reload endpoint is unreachable: %v", err)
	}
	if singBoxPID(sb) == pid {
		t.Fatalf("the user sync whose hot-reload failed kept pid %d instead of restarting", pid)
	}
	t.Logf("1.alice moved %d bytes; the core held %v before the fallback restart", moved, before)
	expectUnreadTrafficBilledOnce(t, sb, before)

	carolMoved := vlessDownload(t, port, carolID, 4<<20)
	if billed := waitForSingBoxUserBytes(t, sb, "3.carol", carolMoved); billed != carolMoved {
		t.Errorf("carol, added by the fallback restart, moved %d bytes and was billed %d", carolMoved, billed)
	}
}

func TestTrafficCountedWhileASingBoxRestartWaitsForItsLockIsBilled(t *testing.T) {
	aliceID := uuid.New()
	sb, port := startVlessSingBox(t, vlessSingBoxUser("1.alice", aliceID))

	first := vlessDownload(t, port, aliceID, 16<<20)
	waitForSingBoxUserBytes(t, sb, "1.alice", first)
	pid := singBoxPID(sb)
	config := sb.activeConfig()

	sb.mu.RLock()
	release := sync.OnceFunc(sb.mu.RUnlock)
	defer release()
	restarted := make(chan error, 1)
	go func() { restarted <- sb.restartCoreWithConfig(config) }()
	deadline := time.Now().Add(10 * time.Second)
	for withPrefix(rawSingBoxCounters(t, sb), "user>>>")["1.alice>>>traffic>>>downlink"] != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the restart never drained the core while a reader held the lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
	second := vlessDownload(t, port, aliceID, 8<<20)
	deadline = time.Now().Add(10 * time.Second)
	for withPrefix(rawSingBoxCounters(t, sb), "user>>>")["1.alice>>>traffic>>>downlink"] != second {
		if time.Now().After(deadline) {
			t.Fatal("the core never counted the traffic that followed the drain")
		}
		time.Sleep(10 * time.Millisecond)
	}

	release()
	if err := <-restarted; err != nil {
		t.Fatalf("restart: %v", err)
	}
	if singBoxPID(sb) == pid {
		t.Fatalf("the restart kept pid %d", pid)
	}
	waitForSingBoxAPI(t, sb)
	expectSingBoxCounters(t, "users billed after the restart", billedSingBoxCounters(t, sb, common.StatType_UsersStat), map[string]int64{"1.alice>>>traffic>>>downlink": first + second})
}
