package controller

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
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
	c := speedController(t, &fakeSpeedBackend{}, common.BackendType_SING_BOX)
	_, err := c.ApplyUserSpeeds(context.Background(), speedEntryRequest("12", 10_000_000, 1))
	requireCode(t, err, codes.Unimplemented)
	if c.BaseInfoResponse().GetSupportsSpeedCap() {
		t.Fatal("a sing-box primary reports speed cap support")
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
	if err := c.ReplaceBackend(context.Background(), &common.Backend{Type: common.BackendType_XRAY}); err != nil {
		t.Fatal(err)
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

func TestCapsFromAPanelThatSendsNoSnapshotAfterStartAreClearedAtTheLease(t *testing.T) {
	fake := &fakeSpeedBackend{core: speedcap.NewMemoryStore()}
	c := leaseController(t, fake, 300*time.Millisecond)
	seedLeaseCaps(t, c)

	startFromPanel(t, c)
	time.Sleep(700 * time.Millisecond)

	state := requireNodeAndCoreAgree(t, c, fake)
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
