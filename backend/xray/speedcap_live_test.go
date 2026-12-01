package xray

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/config"
	"github.com/pasarguard/node/pkg/netutil"
	"github.com/pasarguard/node/pkg/speedcap"
)

const speedCapTag = "speed-vless"

type speedHarness struct {
	t          *testing.T
	backend    *Xray
	store      *speedcap.Store
	storePath  string
	serverPort int
	alice      *common.User
	bob        *common.User
	alicePort  int
	bobPort    int
	target     *streamingTarget
}

func requireLiveXray(t *testing.T) string {
	t.Helper()
	binary := installedXrayBinary()
	if _, err := os.Stat(binary); err != nil {
		t.Skipf("xray binary not found at %s", binary)
	}
	return binary
}

func speedServerConfig(t *testing.T, port int) *Config {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"log":       map[string]any{"loglevel": "warning"},
		"inbounds":  []any{revokeServerInbound(revokeCase{tag: speedCapTag, protocol: Vless, network: "tcp"}, port)},
		"outbounds": []any{directOutbound(t)},
	})
	if err != nil {
		t.Fatal(err)
	}
	xrayConfig, err := NewConfig(string(raw), nil)
	if err != nil {
		t.Fatal(err)
	}
	return xrayConfig
}

func startSpeedBackend(t *testing.T, binary string, h *speedHarness) *Xray {
	t.Helper()
	cfg := &config.Config{
		XrayExecutablePath:  binary,
		XrayAssetsPath:      assetsPath,
		GeneratedConfigPath: t.TempDir(),
		LogBufferSize:       1000,
		SpeedCapFile:        h.storePath,
	}
	h.store = speedcap.Open(h.storePath)
	backend, err := NewWithSpeedCaps(context.Background(), speedServerConfig(t, h.serverPort), []*common.User{h.alice, h.bob}, netutil.FindFreePort(), netutil.FindFreePort(), cfg, h.store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(backend.Shutdown)
	h.backend = backend
	return backend
}

func startSpeedHarness(t *testing.T) *speedHarness {
	t.Helper()
	binary := requireLiveXray(t)
	h := &speedHarness{
		t:          t,
		storePath:  filepath.Join(t.TempDir(), "speedcaps.json"),
		serverPort: netutil.FindFreePort(),
		alice:      revokeTestUser("21", []string{speedCapTag}),
		bob:        revokeTestUser("22", []string{speedCapTag}),
		target:     startStreamingTarget(t),
	}
	startSpeedBackend(t, binary, h)

	h.alicePort, h.bobPort = netutil.FindFreePort(), netutil.FindFreePort()
	var inbounds, outbounds, rules []any
	for _, route := range []struct {
		name string
		port int
		user *common.User
	}{{"alice", h.alicePort, h.alice}, {"bob", h.bobPort, h.bob}} {
		inbounds = append(inbounds, map[string]any{
			"tag":      "in-" + route.name,
			"listen":   "127.0.0.1",
			"port":     route.port,
			"protocol": "dokodemo-door",
			"settings": map[string]any{"address": h.target.host(), "port": h.target.port(), "network": "tcp"},
		})
		outbounds = append(outbounds, revokeClientOutbound(revokeCase{tag: speedCapTag, protocol: Vless, network: "tcp"}, "out-"+route.name, h.serverPort, route.user))
		rules = append(rules, map[string]any{"type": "field", "inboundTag": []string{"in-" + route.name}, "outboundTag": "out-" + route.name})
	}
	startSpeedClient(t, binary, map[string]any{
		"log":       map[string]any{"loglevel": "warning"},
		"inbounds":  inbounds,
		"outbounds": outbounds,
		"routing":   map[string]any{"rules": rules},
	})
	waitForListener(t, h.alicePort)
	waitForListener(t, h.bobPort)
	return h
}

func startSpeedClient(t *testing.T, binary string, clientConfig map[string]any) {
	t.Helper()
	raw, err := json.Marshal(clientConfig)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	configFile := filepath.Join(dir, "client.json")
	if err := os.WriteFile(configFile, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	clientBinary := filepath.Join(dir, "xray-speed-client")
	content, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(clientBinary, content, 0o755); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	cmd := exec.Command(clientBinary, "run", "-c", configFile)
	cmd.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+assetsPath)
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		t.Fatalf("start xray client: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if t.Failed() {
			t.Logf("xray client output:\n%s", output.String())
		}
	})
}

func (h *speedHarness) apply(request speedcap.Request) speedcap.Outcome {
	h.t.Helper()
	outcome, err := h.store.Apply(context.Background(), request, h.backend.PushSpeedCaps)
	if err != nil {
		h.t.Fatalf("the core did not take the speed caps: %v", err)
	}
	return outcome
}

func capEntry(email string, down, revision uint64) speedcap.Entry {
	return speedcap.Entry{Email: email, Down: down, Revision: revision}
}

func probesMbps(probes []*streamProbe, window time.Duration) float64 {
	sum := func() int64 {
		var total int64
		for _, p := range probes {
			total += p.received.Load()
		}
		return total
	}
	before := sum()
	start := time.Now()
	time.Sleep(window)
	return float64(sum()-before) * 8 / time.Since(start).Seconds() / 1e6
}

func requireNear(t *testing.T, label string, got, want, tolerance float64) {
	t.Helper()
	if math.Abs(got-want) > want*tolerance {
		t.Fatalf("%s carried %.2f Mbit/s, want %.2f +-%.0f%%", label, got, want, tolerance*100)
	}
	t.Logf("%s carried %.2f Mbit/s (cap %.2f)", label, got, want)
}

func openProbes(t *testing.T, port, count int) []*streamProbe {
	t.Helper()
	probes := make([]*streamProbe, 0, count)
	for range count {
		probes = append(probes, openStreamProbe(t, port))
	}
	for _, p := range probes {
		p.waitForBytes(t, "download", 64*1024)
	}
	return probes
}

func requireOpen(t *testing.T, label string, probes []*streamProbe) {
	t.Helper()
	for _, p := range probes {
		if !p.isOpen() {
			t.Fatalf("a %s connection was closed", label)
		}
	}
}

func TestSpeedCapReachesALiveConnectionWithoutTouchingAccounts(t *testing.T) {
	h := startSpeedHarness(t)
	if !h.backend.SupportsSpeedCaps() {
		t.Fatal("the core did not take the speed caps the node pushed after it started")
	}
	alice := openProbes(t, h.alicePort, 4)
	bob := openProbes(t, h.bobPort, 1)

	accountsBefore, err := h.backend.config.ToBytes()
	if err != nil {
		t.Fatal(err)
	}
	h.apply(speedcap.Request{Entries: []speedcap.Entry{capEntry("21", 8_000_000, 1)}})
	time.Sleep(2 * time.Second)
	requireNear(t, "alice capped on her open connections", probesMbps(alice, 5*time.Second), 8, 0.10)
	if got := probesMbps(bob, 2*time.Second); got < 15 {
		t.Fatalf("uncapped bob on the same inbound carried only %.2f Mbit/s", got)
	}
	accountsAfter, err := h.backend.config.ToBytes()
	if err != nil {
		t.Fatal(err)
	}
	if string(accountsBefore) != string(accountsAfter) {
		t.Fatal("a speed cap change altered the core config the accounts are built from")
	}
	requireOpen(t, "capped", alice)
	requireOpen(t, "bystander", bob)

	h.apply(speedcap.Request{Entries: []speedcap.Entry{capEntry("21", 0, 2)}})
	time.Sleep(time.Second)
	if got := probesMbps(alice, 2*time.Second); got < 40 {
		t.Fatalf("alice carried only %.2f Mbit/s after her cap was removed", got)
	}
	requireOpen(t, "uncapped again", alice)
}

func TestAScopedCapFromTheNodeCoversOnlyTheListedInbound(t *testing.T) {
	h := startSpeedHarness(t)
	alice := openProbes(t, h.alicePort, 4)

	elsewhere := capEntry("21", 8_000_000, 1)
	elsewhere.InboundTags = []string{"another-inbound"}
	h.apply(speedcap.Request{Entries: []speedcap.Entry{elsewhere}})
	time.Sleep(time.Second)
	if got := probesMbps(alice, 3*time.Second); got < 40 {
		t.Fatalf("alice, capped only on another inbound, carried %.2f Mbit/s", got)
	}

	here := capEntry("21", 8_000_000, 2)
	here.InboundTags = []string{"another-inbound", speedCapTag}
	h.apply(speedcap.Request{Entries: []speedcap.Entry{here}})
	time.Sleep(2 * time.Second)
	requireNear(t, "alice once the scope names her inbound", probesMbps(alice, 5*time.Second), 8, 0.10)
	requireOpen(t, "scoped", alice)
}

func TestTheCoreFollowsTheNodeThroughADelayedSnapshot(t *testing.T) {
	h := startSpeedHarness(t)
	alice := openProbes(t, h.alicePort, 4)

	h.apply(speedcap.Request{ReplaceAll: true, Snapshot: 100, Entries: []speedcap.Entry{capEntry("21", 8_000_000, 100)}})
	h.apply(speedcap.Request{Entries: []speedcap.Entry{capEntry("21", 16_000_000, 101)}})
	h.apply(speedcap.Request{ReplaceAll: true, Snapshot: 100, Entries: []speedcap.Entry{capEntry("21", 8_000_000, 100)}})
	time.Sleep(2 * time.Second)
	requireNear(t, "alice after a delayed snapshot", probesMbps(alice, 5*time.Second), 16, 0.10)

	h.apply(speedcap.Request{Entries: []speedcap.Entry{capEntry("21", 4_000_000, 99)}})
	time.Sleep(time.Second)
	requireNear(t, "alice after a stale diff", probesMbps(alice, 3*time.Second), 16, 0.10)
}

type windowRecorder struct {
	mu      sync.Mutex
	start   time.Time
	buckets []int64
	total   atomic.Int64
}

const recorderBucket = 250 * time.Millisecond

func (w *windowRecorder) add(n int) {
	w.total.Add(int64(n))
	w.mu.Lock()
	defer w.mu.Unlock()
	index := int(time.Since(w.start) / recorderBucket)
	for len(w.buckets) <= index {
		w.buckets = append(w.buckets, 0)
	}
	w.buckets[index] += int64(n)
}

func (w *windowRecorder) maxPerSecond() (int64, int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	per := int(time.Second / recorderBucket)
	var best int64
	at := 0
	for i := 0; i+per <= len(w.buckets); i++ {
		var sum int64
		for _, b := range w.buckets[i : i+per] {
			sum += b
		}
		if sum > best {
			best, at = sum, i
		}
	}
	return best, at
}

func persistentDownloads(t *testing.T, port, count int, recorder *windowRecorder) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	var done sync.WaitGroup
	for range count {
		done.Add(1)
		go func() {
			defer done.Done()
			buffer := make([]byte, 64*1024)
			for ctx.Err() == nil {
				conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
				if err != nil {
					time.Sleep(50 * time.Millisecond)
					continue
				}
				stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
				for {
					n, err := conn.Read(buffer)
					recorder.add(n)
					if err != nil {
						break
					}
				}
				stop()
				_ = conn.Close()
				time.Sleep(50 * time.Millisecond)
			}
		}()
	}
	return func() {
		cancel()
		done.Wait()
	}
}

func TestSpeedCapsHoldThroughACoreRestartWithThePanelOffline(t *testing.T) {
	h := startSpeedHarness(t)
	const capBps = 8_000_000
	h.apply(speedcap.Request{Entries: []speedcap.Entry{capEntry("21", capBps, 1)}})

	recorder := &windowRecorder{start: time.Now()}
	stop := persistentDownloads(t, h.alicePort, 4, recorder)
	defer stop()
	time.Sleep(4 * time.Second)

	restartedAt := time.Since(recorder.start)
	h.backend.readyPoll = 3 * time.Second
	if err := h.backend.Restart(); err != nil {
		t.Fatal(err)
	}
	afterRestart := recorder.total.Load()
	time.Sleep(6 * time.Second)
	stop()

	perSecondLimit := int64(float64(capBps) / 8 * 2 * 1.10)
	if most, at := recorder.maxPerSecond(); most > perSecondLimit {
		t.Fatalf("a 1 s window starting %s in carried %d bytes, more than the %d a %d bit/s cap with its 1 s burst allows; the restart was at %s",
			time.Duration(at)*recorderBucket, most, perSecondLimit, capBps, restartedAt)
	}
	carried := recorder.total.Load() - afterRestart
	if carried == 0 {
		t.Fatal("no traffic passed after the restart, the test cannot tell a capped core from a dead one")
	}
	most, _ := recorder.maxPerSecond()
	t.Logf("largest 1 s window %d bytes (limit %d), %d bytes carried in the 6 s after the restart (%.2f Mbit/s)", most, perSecondLimit, carried, float64(carried)*8/6/1e6)
}

func TestSpeedCapsAreInForceWhenANewNodeProcessStartsTheCore(t *testing.T) {
	h := startSpeedHarness(t)
	const capBps = 8_000_000
	h.apply(speedcap.Request{Entries: []speedcap.Entry{capEntry("21", capBps, 1)}})
	h.backend.Shutdown()

	recorder := &windowRecorder{start: time.Now()}
	stop := persistentDownloads(t, h.alicePort, 4, recorder)
	defer stop()
	startSpeedBackend(t, requireLiveXray(t), h)
	time.Sleep(5 * time.Second)
	stop()

	perSecondLimit := int64(float64(capBps) / 8 * 2 * 1.10)
	if most, at := recorder.maxPerSecond(); most > perSecondLimit {
		t.Fatalf("a 1 s window starting %s after the new core started carried %d bytes, more than %d", time.Duration(at)*recorderBucket, most, perSecondLimit)
	}
	if recorder.total.Load() == 0 {
		t.Fatal("no traffic passed through the new core")
	}
	most, _ := recorder.maxPerSecond()
	t.Logf("largest 1 s window %d bytes (limit %d), %d bytes while downloads waited for and then used the new core", most, perSecondLimit, recorder.total.Load())
	if !h.backend.SupportsSpeedCaps() {
		t.Fatal("the new core did not take the stored caps")
	}
}
