package xray

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pasarguard/node/common"
)

type sizedSource struct {
	addr    *net.TCPAddr
	written atomic.Int64
}

func startSizedSource(t *testing.T, size int) *sizedSource {
	t.Helper()

	listener, err := net.Listen("tcp4", net.JoinHostPort(userTrafficHost(t), "0"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	source := &sizedSource{addr: listener.Addr().(*net.TCPAddr)}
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
					source.written.Add(int64(n))
					left -= n
					if err != nil {
						return
					}
				}
			}()
		}
	}()
	return source
}

func downloadToEnd(t *testing.T, inboundPort int, id uuid.UUID, size int) int64 {
	t.Helper()

	source := startSizedSource(t, size)
	conn := openVlessStream(t, inboundPort, id, source.addr)
	_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	received, err := io.Copy(io.Discard, conn)
	_ = conn.Close()
	if err != nil {
		t.Fatalf("a %d byte download stopped after %d bytes: %v", size, received, err)
	}
	if got := source.written.Load(); got != int64(size) {
		t.Fatalf("the source wrote %d bytes, want %d", got, size)
	}
	if received < int64(size) {
		t.Fatalf("the client received %d bytes of a %d byte download", received, size)
	}
	return int64(size)
}

func readCounters(ctx context.Context, back *Xray, statType common.StatType, reset bool) (map[string]int64, error) {
	resp, err := back.GetStats(ctx, &common.StatRequest{Type: statType, Reset_: reset})
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64)
	for _, stat := range resp.GetStats() {
		if stat.GetValue() != 0 {
			out[stat.GetName()+"|"+stat.GetType()] += stat.GetValue()
		}
	}
	return out, nil
}

func mustReadCounters(t *testing.T, back *Xray, statType common.StatType, reset bool) map[string]int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := readCounters(ctx, back, statType, reset)
	if err != nil {
		t.Fatalf("GetStats(%s, reset=%v): %v", statType, reset, err)
	}
	return out
}

func onlyNames(counters map[string]int64, names ...string) map[string]int64 {
	out := make(map[string]int64)
	for key, value := range counters {
		name, _, _ := strings.Cut(key, "|")
		for _, want := range names {
			if name == want {
				out[key] = value
			}
		}
	}
	return out
}

func describeCounters(counters map[string]int64) string {
	keys := make([]string, 0, len(counters))
	for key := range counters {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", key, counters[key]))
	}
	return "{" + strings.Join(parts, " ") + "}"
}

func expectCounters(t *testing.T, what string, got, want map[string]int64) {
	t.Helper()
	if describeCounters(got) != describeCounters(want) {
		t.Fatalf("%s: got %s, want %s", what, describeCounters(got), describeCounters(want))
	}
}

func waitForCounters(t *testing.T, back *Xray, statType common.StatType, names []string, want map[string]int64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got := onlyNames(mustReadCounters(t, back, statType, false), names...)
		if describeCounters(got) == describeCounters(want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the core never counted %s, it holds %s", describeCounters(want), describeCounters(got))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func waitForAtLeast(t *testing.T, back *Xray, statType common.StatType, want map[string]int64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got := mustReadCounters(t, back, statType, false)
		short := false
		for key, value := range want {
			if got[key] < value {
				short = true
			}
		}
		if !short {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the core never counted at least %s, it holds %s", describeCounters(want), describeCounters(got))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func liveCorePID(back *Xray) int {
	state := back.core.state.Load()
	if state == nil || state.cmd == nil || state.cmd.Process == nil {
		return 0
	}
	return state.cmd.Process.Pid
}

func downlink(name string, bytes int64) map[string]int64 {
	if bytes == 0 {
		return map[string]int64{}
	}
	return map[string]int64{name + "|downlink": bytes}
}

func TestAFullSyncThatChangesNoUserKeepsTheCoreItsConnectionsAndItsUnreadTraffic(t *testing.T) {
	forEachXrayBinary(t, fullSyncThatChangesNoUserKeepsTheCore)
}

func fullSyncThatChangesNoUserKeepsTheCore(t *testing.T, binary string) {
	aliceID, bobID := uuid.New(), uuid.New()
	alice := sessionUser("1.alice", aliceID, sessionTestInbound)
	bob := sessionUser("2.bob", bobID, sessionTestInbound)
	back, inboundPort := startSessionBackend(t, binary, alice, bob)

	moved := downloadToEnd(t, inboundPort, aliceID, 48<<20)
	waitForCounters(t, back, common.StatType_UsersStat, []string{"1.alice"}, downlink("1.alice", moved))

	stream := openVlessStream(t, inboundPort, bobID, startByteSource(t))
	requireFlowing(t, stream, "before the full sync")
	pid := liveCorePID(back)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := back.SyncUsers(ctx, []*common.User{bob, alice}); err != nil {
		t.Fatalf("a full sync with the same users: %v", err)
	}

	if after := liveCorePID(back); after != pid {
		t.Fatalf("a full sync that changed no user restarted the core (pid %d, then %d)", pid, after)
	}
	requireFlowing(t, stream, "after a full sync that changed no user")
	expectCounters(t, "the unread traffic of 1.alice after a full sync that changed no user",
		onlyNames(mustReadCounters(t, back, common.StatType_UsersStat, true), "1.alice"), downlink("1.alice", moved))
}

func TestEveryCoreRestartCarriesTheUnreadTrafficOverExactlyOnce(t *testing.T) {
	forEachXrayBinary(t, func(t *testing.T, binary string) {
		restarts := map[string]func(back *Xray, alice, carol *common.User) error{
			"full sync that adds a user": func(back *Xray, alice, carol *common.User) error {
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
				defer cancel()
				return back.SyncUsers(ctx, []*common.User{carol, alice})
			},
			"update with restart": func(back *Xray, _, carol *common.User) error {
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
				defer cancel()
				return back.UpdateUsersAndRestart(ctx, []*common.User{carol})
			},
			"restart": func(back *Xray, _, _ *common.User) error {
				return back.Restart()
			},
		}
		for name, restart := range restarts {
			t.Run(name, func(t *testing.T) { carryOverRestart(t, binary, restart) })
		}
	})
}

func carryOverRestart(t *testing.T, binary string, restart func(back *Xray, alice, carol *common.User) error) {
	aliceID := uuid.New()
	alice := sessionUser("1.alice", aliceID, sessionTestInbound)
	back, inboundPort := startSessionBackend(t, binary, alice)

	before := downloadToEnd(t, inboundPort, aliceID, 40<<20)
	waitForCounters(t, back, common.StatType_UsersStat, []string{"1.alice"}, downlink("1.alice", before))
	waitForCounters(t, back, common.StatType_Outbounds, []string{"direct"}, downlink("direct", before))
	pid := liveCorePID(back)

	if err := restart(back, alice, sessionUser("3.carol", uuid.New(), sessionTestInbound)); err != nil {
		t.Fatalf("restart: %v", err)
	}
	if after := liveCorePID(back); after == pid || after == 0 {
		t.Fatalf("the core was not restarted (pid %d, then %d)", pid, after)
	}

	expectCounters(t, "users after the restart", onlyNames(mustReadCounters(t, back, common.StatType_UsersStat, true), "1.alice"), downlink("1.alice", before))
	expectCounters(t, "outbounds after the restart", onlyNames(mustReadCounters(t, back, common.StatType_Outbounds, true), "direct"), downlink("direct", before))
	expectCounters(t, "users read again", onlyNames(mustReadCounters(t, back, common.StatType_UsersStat, true), "1.alice"), map[string]int64{})
	expectCounters(t, "outbounds read again", onlyNames(mustReadCounters(t, back, common.StatType_Outbounds, true), "direct"), map[string]int64{})

	after := downloadToEnd(t, inboundPort, aliceID, 24<<20)
	waitForCounters(t, back, common.StatType_UsersStat, []string{"1.alice"}, downlink("1.alice", after))
	expectCounters(t, "users after traffic on the new core", onlyNames(mustReadCounters(t, back, common.StatType_UsersStat, true), "1.alice"), downlink("1.alice", after))
	expectCounters(t, "outbounds after traffic on the new core", onlyNames(mustReadCounters(t, back, common.StatType_Outbounds, true), "direct"), downlink("direct", after))
}

func TestFullSyncsRacingStatsReadsAndUserPushesBillEveryByteOnce(t *testing.T) {
	forEachXrayBinary(t, fullSyncsRacingStatsReadsAndUserPushes)
}

type billed struct {
	mu    sync.Mutex
	bytes map[string]int64
	reads int
}

func (b *billed) add(counters map[string]int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for key, value := range counters {
		b.bytes[key] += value
	}
	b.reads++
}

func (b *billed) snapshot() (map[string]int64, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make(map[string]int64, len(b.bytes))
	for key, value := range b.bytes {
		out[key] = value
	}
	return out, b.reads
}

func raceReads(ctx context.Context, back *Xray, statType common.StatType, into *billed, done <-chan struct{}) {
	for {
		readCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		counters, err := readCounters(readCtx, back, statType, true)
		cancel()
		if err == nil {
			into.add(counters)
		} else {
			time.Sleep(2 * time.Millisecond)
		}
		select {
		case <-done:
			return
		default:
		}
	}
}

func racePushes(t *testing.T, ctx context.Context, back *Xray, dave uuid.UUID, done <-chan struct{}) {
	for push := 0; ; push++ {
		inbounds := []string{sessionTestInbound}
		if push%2 == 1 {
			inbounds = nil
		}
		if err := back.SyncUser(ctx, sessionUser("4.dave", dave, inbounds...)); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("a SyncUser push racing the full sync failed: %v", err)
		}
		select {
		case <-done:
			return
		default:
		}
	}
}

func fullSyncsRacingStatsReadsAndUserPushes(t *testing.T, binary string) {
	ids := map[string]uuid.UUID{"1.alice": uuid.New(), "2.bob": uuid.New()}
	alice := sessionUser("1.alice", ids["1.alice"], sessionTestInbound)
	bob := sessionUser("2.bob", ids["2.bob"], sessionTestInbound)
	carol := sessionUser("3.carol", uuid.New(), sessionTestInbound)
	daveID := uuid.New()
	back, inboundPort := startSessionBackend(t, binary, alice, bob)

	users := &billed{bytes: make(map[string]int64)}
	outbounds := &billed{bytes: make(map[string]int64)}
	moved := map[string]int64{}
	random := rand.New(rand.NewPCG(1, 2))
	withCarol := false
	restarts, racedRestarts := 0, 0

	const rounds = 6
	for round := range rounds {
		thisRound := map[string]int64{}
		for _, email := range []string{"1.alice", "2.bob"} {
			thisRound[email] = downloadToEnd(t, inboundPort, ids[email], (4+random.IntN(28))<<20)
			moved[email] += thisRound[email]
		}
		waitForAtLeast(t, back, common.StatType_UsersStat, map[string]int64{
			"1.alice|downlink": thisRound["1.alice"], "2.bob|downlink": thisRound["2.bob"]})
		waitForAtLeast(t, back, common.StatType_Outbounds, downlink("direct", thisRound["1.alice"]+thisRound["2.bob"]))

		if round%3 != 2 {
			withCarol = !withCarol
		}
		set := []*common.User{alice, bob}
		if withCarol {
			set = append(set, carol)
		}
		pid := liveCorePID(back)
		racing := round%3 != 0

		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		done := make(chan struct{})
		var wg sync.WaitGroup
		if racing {
			for _, read := range []struct {
				statType common.StatType
				into     *billed
			}{{common.StatType_UsersStat, users}, {common.StatType_UsersStat, users}, {common.StatType_Outbounds, outbounds}} {
				wg.Add(1)
				go func() {
					defer wg.Done()
					raceReads(ctx, back, read.statType, read.into, done)
				}()
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				racePushes(t, ctx, back, daveID, done)
			}()
		}

		syncErr := back.SyncUsers(ctx, set)
		close(done)
		wg.Wait()
		if err := back.SyncUser(ctx, sessionUser("4.dave", daveID)); err != nil {
			t.Fatalf("round %d: removing the pushed user: %v", round, err)
		}
		cancel()
		if syncErr != nil {
			t.Fatalf("round %d: full sync: %v", round, syncErr)
		}

		if liveCorePID(back) != pid {
			restarts++
			if racing {
				racedRestarts++
			}
		}
		_, userReads := users.snapshot()
		_, outboundReads := outbounds.snapshot()
		t.Logf("round %d: racing=%v, core restarted=%v, %d user reads and %d outbound reads so far",
			round, racing, liveCorePID(back) != pid, userReads, outboundReads)
	}

	users.add(mustReadCounters(t, back, common.StatType_UsersStat, true))
	outbounds.add(mustReadCounters(t, back, common.StatType_Outbounds, true))
	if restarts < 4 || racedRestarts < 2 {
		t.Fatalf("only %d full syncs restarted the core, %d of them with racing reads", restarts, racedRestarts)
	}

	billedUsers, _ := users.snapshot()
	billedOut, _ := outbounds.snapshot()
	want := map[string]int64{"1.alice|downlink": moved["1.alice"], "2.bob|downlink": moved["2.bob"]}
	expectCounters(t, "the traffic billed to the users across the racing full syncs", onlyNames(billedUsers, "1.alice", "2.bob"), want)
	expectCounters(t, "the traffic billed to the direct outbound across the racing full syncs",
		onlyNames(billedOut, "direct"), downlink("direct", moved["1.alice"]+moved["2.bob"]))
	expectCounters(t, "a reset read after everything was billed", onlyNames(mustReadCounters(t, back, common.StatType_UsersStat, true), "1.alice", "2.bob"), map[string]int64{})
}
