package controller

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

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
	return nil
}

func (f *fakeSpeedBackend) SupportsSpeedCaps() bool { return f.supported }
func (f *fakeSpeedBackend) RefusesSpeedCaps() bool  { return f.refused }

func speedController(t *testing.T, b backend.Backend, backendType common.BackendType) *Controller {
	t.Helper()
	return &Controller{backend: b, primaryType: backendType, speedCaps: speedcap.Open(filepath.Join(t.TempDir(), "speedcaps.json"))}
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
	fake := &fakeSpeedBackend{failures: []error{errors.New("connection refused")}}
	c := speedController(t, fake, common.BackendType_XRAY)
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
