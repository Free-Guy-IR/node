package controller

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/pasarguard/node/backend"
	"github.com/pasarguard/node/backend/xray"
	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/pkg/speedcap"
)

type fakeSpeedBackend struct {
	backend.Backend
	pushes    []speedcap.Change
	failures  []error
	supported bool
	refused   bool
	core      *speedcap.Store
}

func (f *fakeSpeedBackend) Started() bool   { return true }
func (f *fakeSpeedBackend) Version() string { return "26.3.27" }

func (f *fakeSpeedBackend) PushSpeedCaps(_ context.Context, change speedcap.Change) error {
	if len(f.failures) > 0 {
		err := f.failures[0]
		f.failures = f.failures[1:]
		if errors.Is(err, xray.ErrSpeedCapUnsupported) {
			f.refused = true
		}
		return err
	}
	f.supported = true
	f.pushes = append(f.pushes, change)
	if f.core != nil {
		request := speedcap.Request{Entries: change.Entries, ReplaceAll: change.ReplaceAll, Snapshot: change.Snapshot}
		if _, err := f.core.Apply(context.Background(), request, func(context.Context, speedcap.Change) error { return nil }); err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeSpeedBackend) SupportsSpeedCaps() bool { return f.supported }
func (f *fakeSpeedBackend) RefusesSpeedCaps() bool  { return f.refused }

func speedController(t *testing.T, b backend.Backend, backendType common.BackendType) *Controller {
	t.Helper()
	return &Controller{backend: b, primaryType: backendType, speedCaps: speedcap.Open(filepath.Join(t.TempDir(), "speedcaps.json"))}
}

func syncedSpeedController(t *testing.T, fake *fakeSpeedBackend) *Controller {
	t.Helper()
	c := speedController(t, fake, common.BackendType_XRAY)
	if err := c.speedCaps.Sync(context.Background(), fake.PushSpeedCaps); err != nil {
		t.Fatal(err)
	}
	if c.speedCaps.Dirty() {
		t.Fatal("the store is still dirty after the core took the whole set")
	}
	fake.pushes = nil
	return c
}

func speedEntryRequest(email string, down, revision uint64) *common.SetUserSpeedsRequest {
	return &common.SetUserSpeedsRequest{Entries: []*common.SpeedEntry{{Email: email, DownBps: down, Revision: revision}}}
}

func requireCode(t *testing.T, err error, want codes.Code) {
	t.Helper()
	if got := status.Code(err); got != want {
		t.Fatalf("got %v (%v), want %v", got, err, want)
	}
}

func TestSpeedCapsWithoutABackendAreRetriedLater(t *testing.T) {
	c := &Controller{speedCaps: speedcap.NewMemoryStore()}
	_, err := c.ApplyUserSpeeds(context.Background(), speedEntryRequest("12", 10_000_000, 1))
	requireCode(t, err, codes.Unavailable)
}

func TestSpeedCapsOnANonXrayPrimaryAreUnsupported(t *testing.T) {
	c := speedController(t, &fakeSpeedBackend{supported: true}, common.BackendType_WIREGUARD)
	_, err := c.ApplyUserSpeeds(context.Background(), speedEntryRequest("12", 10_000_000, 1))
	requireCode(t, err, codes.Unimplemented)
	if c.BaseInfoResponse().GetSupportsSpeedCap() {
		t.Fatal("a wireguard primary reports speed cap support")
	}
}

func TestSpeedCapsOnAnUnpatchedCoreAreUnsupported(t *testing.T) {
	fake := &fakeSpeedBackend{failures: []error{xray.ErrSpeedCapUnsupported}}
	c := speedController(t, fake, common.BackendType_XRAY)
	_, err := c.ApplyUserSpeeds(context.Background(), speedEntryRequest("12", 10_000_000, 1))
	requireCode(t, err, codes.Unimplemented)

	_, err = c.ApplyUserSpeeds(context.Background(), speedEntryRequest("12", 10_000_000, 2))
	requireCode(t, err, codes.Unimplemented)
	if c.BaseInfoResponse().GetSupportsSpeedCap() {
		t.Fatal("an unpatched core reports speed cap support")
	}
}

func TestSpeedCapsAreRetriedUntilTheCoreTakesThem(t *testing.T) {
	fake := &fakeSpeedBackend{}
	c := syncedSpeedController(t, fake)
	fake.failures = []error{errors.New("connection refused")}
	_, err := c.ApplyUserSpeeds(context.Background(), speedEntryRequest("12", 10_000_000, 1))
	requireCode(t, err, codes.Unavailable)

	response, err := c.ApplyUserSpeeds(context.Background(), speedEntryRequest("12", 10_000_000, 1))
	if err != nil {
		t.Fatal(err)
	}
	if response.GetHighWater() != 1 || len(response.GetRejected()) != 0 {
		t.Fatalf("unexpected response %v", response)
	}
	if len(fake.pushes) != 1 || !fake.pushes[0].ReplaceAll || len(fake.pushes[0].Entries) != 1 {
		t.Fatalf("the retry pushed %+v, want the whole set once", fake.pushes)
	}
	if !c.BaseInfoResponse().GetSupportsSpeedCap() {
		t.Fatal("a core that took the caps does not report support")
	}
}

func TestSpeedCapResponseCarriesRejectionsAndTheHighWater(t *testing.T) {
	c := speedController(t, &fakeSpeedBackend{}, common.BackendType_XRAY)
	request := &common.SetUserSpeedsRequest{Entries: []*common.SpeedEntry{
		{Email: "", DownBps: 10_000_000, Revision: 4},
		{Email: "13", DownBps: 10_000_000, Revision: 57},
		{Email: "14", DownBps: 10_000_000},
	}}
	response, err := c.ApplyUserSpeeds(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if response.GetHighWater() != 57 {
		t.Fatalf("high water %d, want 57", response.GetHighWater())
	}
	if len(response.GetRejected()) != 2 {
		t.Fatalf("rejected %v, want the empty email and the zero revision", response.GetRejected())
	}
	for _, rejection := range response.GetRejected() {
		if rejection.GetBackend() != "xray" || rejection.GetReason() == "" {
			t.Fatalf("incomplete rejection %v", rejection)
		}
	}

	stale, err := c.ApplyUserSpeeds(context.Background(), speedEntryRequest("13", 1, 2))
	if err != nil || len(stale.GetRejected()) != 0 || stale.GetHighWater() != 57 {
		t.Fatalf("a stale entry answered %v, %v; want a quiet success with high water 57", stale, err)
	}
}

func TestARetryAfterAFailedCoreApplyIsAppliedAndNotStale(t *testing.T) {
	fake := &fakeSpeedBackend{core: speedcap.NewMemoryStore()}
	c := syncedSpeedController(t, fake)
	fake.failures = []error{errors.New("connection refused")}

	_, err := c.ApplyUserSpeeds(context.Background(), speedEntryRequest("12", 10_000_000, 1))
	requireCode(t, err, codes.Unavailable)

	response, err := c.ApplyUserSpeeds(context.Background(), speedEntryRequest("12", 10_000_000, 1))
	if err != nil {
		t.Fatal(err)
	}
	if len(response.GetStale()) != 0 {
		t.Fatalf("the retry of a change the core missed answered stale %v", response.GetStale())
	}
	core := fake.core.State().Entries
	if len(core) != 1 || core[0].Email != "12" || core[0].Down != 10_000_000 {
		t.Fatalf("the core holds %+v after the retry, want 12 capped at 10 Mbit/s", core)
	}

	response, err = c.ApplyUserSpeeds(context.Background(), speedEntryRequest("12", 20_000_000, 1))
	if err != nil {
		t.Fatal(err)
	}
	if len(response.GetStale()) != 1 || response.GetStale()[0] != "12" {
		t.Fatalf("an equal revision with another cap answered stale %v, want [12]", response.GetStale())
	}
	if core := fake.core.State().Entries; core[0].Down != 10_000_000 {
		t.Fatalf("an equal revision with another cap changed the core to %+v", core)
	}
}

func (f *fakeSpeedBackend) Shutdown() {}

func leaseController(t *testing.T, fake *fakeSpeedBackend, lease time.Duration) *Controller {
	t.Helper()
	c := syncedSpeedController(t, fake)
	c.speedCapLease = lease
	c.newBackend = func(context.Context, *common.Backend, int, int) (backend.Backend, error) { return fake, nil }
	t.Cleanup(c.stopSpeedCapLease)
	return c
}

func startFromPanel(t *testing.T, c *Controller) {
	t.Helper()
	c.NewRequest()
	if err := c.ReplaceBackend(context.Background(), &common.Backend{Type: common.BackendType_XRAY}); err != nil {
		t.Fatal(err)
	}
	c.NewRequest()
}

func keepPanelTalking(t *testing.T, c *Controller) {
	t.Helper()
	stop := make(chan struct{})
	done := make(chan struct{})
	c.NewRequest()
	go func() {
		defer close(done)
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				c.NewRequest()
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		<-done
	})
}

func waitForTheLeaseToClear(t *testing.T, c *Controller, fake *fakeSpeedBackend, within time.Duration) speedcap.State {
	t.Helper()
	deadline := time.Now().Add(within)
	for len(c.speedCaps.State().Entries) != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("the lease did not clear the caps within %s: %+v", within, c.speedCaps.State())
		}
		time.Sleep(10 * time.Millisecond)
	}
	return requireNodeAndCoreAgree(t, c, fake)
}

func blockTheStoreDirectory(t *testing.T, path string) func() {
	t.Helper()
	dir := filepath.Dir(path)
	moved := dir + ".moved"
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.Remove(dir); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(moved, dir); err != nil {
			t.Fatal(err)
		}
	}
}

func applySpeeds(t *testing.T, c *Controller, request *common.SetUserSpeedsRequest) *common.SetUserSpeedsResponse {
	t.Helper()
	response, err := c.ApplyUserSpeeds(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func speedSnapshot(snapshot uint64, entries ...*common.SpeedEntry) *common.SetUserSpeedsRequest {
	return &common.SetUserSpeedsRequest{ReplaceAll: true, SnapshotRevision: snapshot, Entries: entries}
}

func requireNodeAndCoreAgree(t *testing.T, c *Controller, fake *fakeSpeedBackend) speedcap.State {
	t.Helper()
	node, core := c.speedCaps.State(), fake.core.State()
	if node.Floor != core.Floor || len(node.Entries) != len(core.Entries) {
		t.Fatalf("the node holds %+v, the core %+v", node, core)
	}
	for i := range node.Entries {
		if !reflect.DeepEqual(node.Entries[i], core.Entries[i]) {
			t.Fatalf("the node holds %+v, the core %+v", node, core)
		}
	}
	return node
}

func seedLeaseCaps(t *testing.T, c *Controller) {
	t.Helper()
	applySpeeds(t, c, speedSnapshot(100, &common.SpeedEntry{Email: "12", DownBps: 10_000_000, Revision: 100}))
	applySpeeds(t, c, speedEntryRequest("13", 20_000_000, 105))
}

func TestCapsFromAPanelThatKeepsCallingWithoutASnapshotAreClearedAtTheSecondLeaseCheck(t *testing.T) {
	fake := &fakeSpeedBackend{core: speedcap.NewMemoryStore()}
	c := leaseController(t, fake, 300*time.Millisecond)
	seedLeaseCaps(t, c)

	keepPanelTalking(t, c)
	started := time.Now()
	startFromPanel(t, c)

	state := waitForTheLeaseToClear(t, c, fake, 3*time.Second)
	if took := time.Since(started); took < 600*time.Millisecond {
		t.Fatalf("a panel that keeps calling lost its caps %s after its Start, before the second lease check at 600ms", took.Round(time.Millisecond))
	}
	if len(state.Entries) != 0 || state.Floor != 105 {
		t.Fatalf("after the lease the node holds %+v, want no entries and the floor at the high water 105", state)
	}

	response := applySpeeds(t, c, speedEntryRequest("13", 20_000_000, 103))
	if len(response.GetStale()) != 1 || response.GetHighWater() != 105 {
		t.Fatalf("a delayed diff below the high water answered %v, want it stale with high water 105", response)
	}
	if state := requireNodeAndCoreAgree(t, c, fake); len(state.Entries) != 0 {
		t.Fatalf("a delayed diff below the high water revived %+v", state)
	}

	applySpeeds(t, c, speedSnapshot(106, &common.SpeedEntry{Email: "12", DownBps: 10_000_000, Revision: 100}))
	state = requireNodeAndCoreAgree(t, c, fake)
	if len(state.Entries) != 1 || state.Entries[0].Email != "12" || state.Entries[0].Down != 10_000_000 {
		t.Fatalf("a panel that came back with a snapshot at the high water left %+v", state)
	}
}

func TestASnapshotInsideTheLeaseKeepsTheCaps(t *testing.T) {
	fake := &fakeSpeedBackend{core: speedcap.NewMemoryStore()}
	c := leaseController(t, fake, 300*time.Millisecond)
	seedLeaseCaps(t, c)

	keepPanelTalking(t, c)
	startFromPanel(t, c)
	applySpeeds(t, c, speedSnapshot(110, &common.SpeedEntry{Email: "12", DownBps: 10_000_000, Revision: 100}))
	time.Sleep(700 * time.Millisecond)

	state := requireNodeAndCoreAgree(t, c, fake)
	if len(state.Entries) != 1 || state.Entries[0].Email != "12" {
		t.Fatalf("a panel that sent its snapshot inside the lease lost its caps: %+v", state)
	}
}

func TestACoreRestartTheNodeStartsNeitherArmsNorClearsTheLease(t *testing.T) {
	fake := &fakeSpeedBackend{core: speedcap.NewMemoryStore()}
	c := leaseController(t, fake, 300*time.Millisecond)
	seedLeaseCaps(t, c)
	keepPanelTalking(t, c)

	restartCore := func() {
		c.speedCaps.MarkDirty()
		if err := c.speedCaps.Sync(context.Background(), fake.PushSpeedCaps); err != nil {
			t.Fatal(err)
		}
	}
	restartCore()
	time.Sleep(700 * time.Millisecond)
	if state := requireNodeAndCoreAgree(t, c, fake); len(state.Entries) != 2 {
		t.Fatalf("a core restart the node started cleared the caps: %+v", state)
	}

	startFromPanel(t, c)
	applySpeeds(t, c, speedSnapshot(110, &common.SpeedEntry{Email: "12", DownBps: 10_000_000, Revision: 100}))
	restartCore()
	time.Sleep(700 * time.Millisecond)
	if state := requireNodeAndCoreAgree(t, c, fake); len(state.Entries) != 1 {
		t.Fatalf("a core restart after the panel's snapshot re-armed the lease: %+v", state)
	}

	startFromPanel(t, c)
	restartCore()
	if state := waitForTheLeaseToClear(t, c, fake, 3*time.Second); state.Floor != 110 {
		t.Fatalf("after a core restart inside the lease the node holds %+v, want no entries and the floor at the high water 110", state)
	}
}

func TestOneStrayRequestFromAnOtherwiseSilentPanelKeepsItsCaps(t *testing.T) {
	fake := &fakeSpeedBackend{core: speedcap.NewMemoryStore()}
	c := leaseController(t, fake, 300*time.Millisecond)
	seedLeaseCaps(t, c)

	startFromPanel(t, c)
	time.Sleep(210 * time.Millisecond)
	c.NewRequest()
	time.Sleep(1100 * time.Millisecond)

	state := requireNodeAndCoreAgree(t, c, fake)
	if len(state.Entries) != 2 || state.Floor != 100 {
		t.Fatalf("four leases after a Start that the panel followed with a single request 0.7 lease later, the node holds %+v, want both caps kept at floor 100", state)
	}
}

func TestAPanelThatFallsSilentAfterAStartKeepsTheCapsPastTheLease(t *testing.T) {
	fake := &fakeSpeedBackend{core: speedcap.NewMemoryStore()}
	c := leaseController(t, fake, 300*time.Millisecond)
	seedLeaseCaps(t, c)

	startFromPanel(t, c)
	time.Sleep(1200 * time.Millisecond)

	state := requireNodeAndCoreAgree(t, c, fake)
	if len(state.Entries) != 2 || state.Floor != 100 {
		t.Fatalf("four leases after a Start the panel never followed with a request, the node holds %+v, want both caps kept at floor 100", state)
	}
}

func TestASnapshotReadBeforeANewerDiffLandsAfterThePanelWasSilentPastTheLease(t *testing.T) {
	fake := &fakeSpeedBackend{core: speedcap.NewMemoryStore()}
	c := leaseController(t, fake, 300*time.Millisecond)
	seedLeaseCaps(t, c)

	startFromPanel(t, c)
	time.Sleep(1200 * time.Millisecond)
	keepPanelTalking(t, c)

	response := applySpeeds(t, c, speedSnapshot(104, &common.SpeedEntry{Email: "12", DownBps: 10_000_000, Revision: 100}))
	if len(response.GetStale()) != 0 || response.GetHighWater() != 105 {
		t.Fatalf("the snapshot the panel read before its diff 105 answered %v, want it applied with high water 105", response)
	}
	time.Sleep(700 * time.Millisecond)
	state := requireNodeAndCoreAgree(t, c, fake)
	want := []speedcap.Entry{{Email: "12", Down: 10_000_000, Revision: 104}, {Email: "13", Down: 20_000_000, Revision: 105}}
	if !reflect.DeepEqual(state.Entries, want) || state.Floor != 104 {
		t.Fatalf("after the panel came back with its snapshot the node holds %+v, want %+v at floor 104", state, want)
	}
}

func TestAPanelBackFromASilenceHasAWholeLeaseToSendItsSnapshot(t *testing.T) {
	fake := &fakeSpeedBackend{core: speedcap.NewMemoryStore()}
	c := leaseController(t, fake, 300*time.Millisecond)
	seedLeaseCaps(t, c)

	startFromPanel(t, c)
	time.Sleep(1150 * time.Millisecond)
	back := time.Now()
	keepPanelTalking(t, c)
	time.Sleep(250 * time.Millisecond)
	if state := requireNodeAndCoreAgree(t, c, fake); len(state.Entries) != 2 {
		t.Fatalf("the lease cleared the caps %s after the panel came back from a silence: %+v", time.Since(back).Round(time.Millisecond), state)
	}

	state := waitForTheLeaseToClear(t, c, fake, 3*time.Second)
	if took := time.Since(back); took < 300*time.Millisecond || state.Floor != 105 {
		t.Fatalf("a panel back from a silence that sent no snapshot lost its caps %s after it came back, with %+v; want them kept a whole lease of 300ms, then cleared to the floor 105", took.Round(time.Millisecond), state)
	}
}

func TestACheckOfAnOlderLeaseNeverReplacesTheTimerOfANewerStartOrOfAClosedNode(t *testing.T) {
	fake := &fakeSpeedBackend{core: speedcap.NewMemoryStore()}
	c := leaseController(t, fake, time.Hour)
	startFromPanel(t, c)
	older := c.armedLease
	startFromPanel(t, c)
	c.mu.RLock()
	newer := c.leaseTimer
	c.mu.RUnlock()

	c.renewSpeedCapLease(older, true)
	c.mu.RLock()
	kept := c.leaseTimer
	c.mu.RUnlock()
	if kept != newer {
		t.Fatal("a check of the lease of an older Start replaced the timer of the newer one")
	}

	c.stopSpeedCapLease()
	c.renewSpeedCapLease(c.armedLease, true)
	c.mu.RLock()
	left := c.leaseTimer
	c.mu.RUnlock()
	if left != nil {
		left.Stop()
		t.Fatal("a check of the lease armed a new timer after the node stopped the lease")
	}
}

type hangingSpeedBackend struct {
	*fakeSpeedBackend
	hang atomic.Bool
	hung chan struct{}
	once sync.Once
}

func (h *hangingSpeedBackend) PushSpeedCaps(ctx context.Context, change speedcap.Change) error {
	if h.hang.Load() {
		h.once.Do(func() { close(h.hung) })
		<-ctx.Done()
		return ctx.Err()
	}
	return h.fakeSpeedBackend.PushSpeedCaps(ctx, change)
}

func TestAStartDoesNotWaitOutAHungLeaseEndPush(t *testing.T) {
	h := &hangingSpeedBackend{fakeSpeedBackend: &fakeSpeedBackend{core: speedcap.NewMemoryStore()}, hung: make(chan struct{})}
	c := &Controller{backend: h, primaryType: common.BackendType_XRAY, speedCaps: speedcap.Open(filepath.Join(t.TempDir(), "speedcaps.json")), speedCapLease: 300 * time.Millisecond, syncDrainGrace: 200 * time.Millisecond}
	c.newBackend = func(context.Context, *common.Backend, int, int) (backend.Backend, error) { return h, nil }
	t.Cleanup(c.stopSpeedCapLease)
	if err := c.speedCaps.Sync(context.Background(), h.PushSpeedCaps); err != nil {
		t.Fatal(err)
	}
	seedLeaseCaps(t, c)

	keepPanelTalking(t, c)
	h.hang.Store(true)
	startFromPanel(t, c)
	select {
	case <-h.hung:
	case <-time.After(5 * time.Second):
		t.Fatal("the lease end never pushed to the core")
	}
	h.hang.Store(false)

	begin := time.Now()
	if err := c.ReplaceBackend(context.Background(), &common.Backend{Type: common.BackendType_XRAY}); err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(begin); waited > 3*time.Second {
		t.Fatalf("a Start waited %s behind a lease-end push the core never answered, past the %s drain grace", waited.Round(time.Millisecond), c.syncDrainGrace)
	}
}

func TestALeaseEndThatCannotSaveKeepsTheCapsAndTriesAgain(t *testing.T) {

	fake := &fakeSpeedBackend{core: speedcap.NewMemoryStore()}
	c := leaseController(t, fake, 300*time.Millisecond)
	seedLeaseCaps(t, c)
	unblock := blockTheStoreDirectory(t, c.speedCaps.Path())

	keepPanelTalking(t, c)
	startFromPanel(t, c)
	time.Sleep(1000 * time.Millisecond)
	if state := requireNodeAndCoreAgree(t, c, fake); len(state.Entries) != 2 {
		t.Fatalf("a lease end that could not save the cleared set left %+v, want both caps kept on the node and the core", state)
	}

	unblock()
	if state := waitForTheLeaseToClear(t, c, fake, 3*time.Second); state.Floor != 105 {
		t.Fatalf("the lease end after the save works again left %+v, want no entries and the floor at the high water 105", state)
	}
}

func TestTheScopeReachesTheStoreAndTheCore(t *testing.T) {
	fake := &fakeSpeedBackend{core: speedcap.NewMemoryStore()}
	c := syncedSpeedController(t, fake)
	scoped := &common.SpeedEntry{Email: "12", DownBps: 10_000_000, Revision: 1, InboundTags: []string{"vmess-in", "vless-in"}}
	response := applySpeeds(t, c, &common.SetUserSpeedsRequest{Entries: []*common.SpeedEntry{scoped}})
	if len(response.GetStale()) != 0 || len(response.GetRejected()) != 0 {
		t.Fatalf("unexpected response %v", response)
	}
	state := requireNodeAndCoreAgree(t, c, fake)
	if want := []string{"vless-in", "vmess-in"}; len(state.Entries) != 1 || !reflect.DeepEqual(state.Entries[0].InboundTags, want) {
		t.Fatalf("the node holds %+v, want the scope %v", state, want)
	}

	narrower := &common.SpeedEntry{Email: "12", DownBps: 10_000_000, Revision: 1, InboundTags: []string{"vless-in"}}
	response = applySpeeds(t, c, &common.SetUserSpeedsRequest{Entries: []*common.SpeedEntry{narrower}})
	if !reflect.DeepEqual(response.GetStale(), []string{"12"}) {
		t.Fatalf("an equal revision with another scope answered stale %v", response.GetStale())
	}
}
