package speedcap

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestALeaseEndThatCannotSaveClearsNothingAndStaysArmed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "caps")
	s := Open(filepath.Join(dir, "speedcaps.json"))
	core := newRecordingCore()
	apply(t, s, core, diff(e("12", 10_000_000, 0, 7)))
	moved := dir + ".moved"
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	lease := s.ArmLease()
	expired, cleared, err := s.ExpireLease(context.Background(), lease, core.push)
	if expired || cleared != 0 || !errors.Is(err, ErrPersist) {
		t.Fatalf("a lease end that could not save the cleared set answered expired %v, cleared %d, err %v; want not expired, nothing cleared and the persist error", expired, cleared, err)
	}
	requireCap(t, s, "12", 10_000_000)
	requireCoreMatches(t, s, core)

	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(moved, dir); err != nil {
		t.Fatal(err)
	}
	expired, cleared, err = s.ExpireLease(context.Background(), lease, core.push)
	if !expired || cleared != 1 || err != nil {
		t.Fatalf("the same lease after the save works again answered expired %v, cleared %d, err %v; want it to end now and clear the one cap", expired, cleared, err)
	}
	if state := s.State(); len(state.Entries) != 0 || state.Floor != 7 {
		t.Fatalf("after the lease the node holds %+v, want no entries and the floor at the high water 7", state)
	}
	requireCoreMatches(t, s, core)
	if again, _, _ := s.ExpireLease(context.Background(), lease, core.push); again {
		t.Fatal("a lease that already ended ended a second time")
	}
}

func TestAnEndedLeaseLeavesNothingForItsEndToClear(t *testing.T) {
	s, core := newSyncedStore(t)
	apply(t, s, core, diff(e("12", 10_000_000, 0, 7)))

	lease := s.ArmLease()
	s.EndLease()
	if expired, cleared, err := s.ExpireLease(context.Background(), lease, core.push); expired || cleared != 0 || err != nil {
		t.Fatalf("the end of a lease the panel had already ended answered expired %v, cleared %d, err %v", expired, cleared, err)
	}
	requireCap(t, s, "12", 10_000_000)
	requireCoreMatches(t, s, core)
}
