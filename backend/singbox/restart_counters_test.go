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

func freeLoopbackPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

func freeAPIPort(t *testing.T) int {
	t.Helper()
	for range 50 {
		first, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := first.Addr().(*net.TCPAddr).Port
		next, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port+1)))
		_ = first.Close()
		if err == nil {
			_ = next.Close()
			return port
		}
	}
	t.Fatal("no free pair of adjacent loopback ports for the stats and clash APIs")
	return 0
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
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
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
	for attempt := 1; ; attempt++ {
		port := freeLoopbackPort(t)
		sbConfig, err := NewConfig(fmt.Sprintf(`{
		"log": {"level": "warn"},
		"inbounds": [{"type": "vless", "tag": "vless-in", "listen": "127.0.0.1", "listen_port": %d, "users": []}],
		"outbounds": [{"type": "direct"}]
	}`, port))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		sb, err := New(ctx, sbConfig, users, freeAPIPort(t), &config.Config{
			SingBoxExecutablePath: bin,
			GeneratedConfigPath:   t.TempDir(),
			LogBufferSize:         1000,
			StartupLogTailSize:    200,
		})
		cancel()
		if err == nil {
			t.Cleanup(sb.Shutdown)
			t.Logf("sing-box under test: %s", sb.Version())
			return sb, port
		}
		if attempt == 3 || !strings.Contains(err.Error(), "address already in use") {
			t.Fatalf("New: %v", err)
		}
		t.Logf("start attempt %d lost a port to another socket, retrying: %v", attempt, err)
	}
}

func restartSingBox(t *testing.T, sb *SingBox) {
	t.Helper()
	for attempt := 1; ; attempt++ {
		err := sb.Restart()
		if err == nil {
			return
		}
		if attempt == 3 || !strings.Contains(err.Error(), "address already in use") {
			t.Fatalf("Restart: %v", err)
		}
		t.Logf("restart attempt %d lost a port to another socket, retrying: %v", attempt, err)
	}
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
	before := waitForSingBoxUserBytes(t, sb, "1.alice", moved)
	pid := singBoxPID(sb)
	started := time.Now()
	restartSingBox(t, sb)
	if singBoxPID(sb) == pid {
		t.Fatalf("Restart kept pid %d", pid)
	}
	deadline := time.Now().Add(15 * time.Second)
	var after int64
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		resp, err := sb.GetStats(ctx, &common.StatRequest{Type: common.StatType_UsersStat, Reset_: true})
		cancel()
		if err == nil {
			for _, stat := range resp.GetStats() {
				if stat.GetName() == "1.alice" {
					after += stat.GetValue()
				}
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the restarted core never answered: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Logf("1.alice had %d unread bytes; the restart took %s and the next reset read returned %d", before, time.Since(started).Round(time.Millisecond), after)
	if after < before {
		t.Errorf("a sing-box restart lost %d unread bytes of 1.alice", before-after)
	}
}
