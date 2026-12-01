package speedcap

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

type recordingCore struct {
	pushes []Change
	fail   error
	state  *Store
}

func newRecordingCore() *recordingCore {
	return &recordingCore{state: NewMemoryStore()}
}

func (c *recordingCore) push(_ context.Context, change Change) error {
	if c.fail != nil {
		return c.fail
	}
	c.pushes = append(c.pushes, change)
	c.state.plainApply(Request(change))
	return nil
}

func (s *Store) plainApply(request Request) {
	p := s.plan(request)
	s.floor, s.records = p.floor, p.records
}

func (c *recordingCore) last() Change {
	return c.pushes[len(c.pushes)-1]
}

func e(email string, down, up, revision uint64) Entry {
	return Entry{Email: email, Down: down, Up: up, Revision: revision}
}

func diff(entries ...Entry) Request {
	return Request{Entries: entries}
}

func snapshot(s uint64, entries ...Entry) Request {
	return Request{Entries: entries, ReplaceAll: true, Snapshot: s}
}

func caps(t *testing.T, s *Store, email string) (uint64, uint64) {
	t.Helper()
	for _, entry := range s.State().Entries {
		if entry.Email == Normalize(email) {
			return entry.Down, entry.Up
		}
	}
	return 0, 0
}

func requireCap(t *testing.T, s *Store, email string, down uint64) {
	t.Helper()
	if got, _ := caps(t, s, email); got != down {
		t.Fatalf("%s is capped at %d, want %d", email, got, down)
	}
}

func apply(t *testing.T, s *Store, core *recordingCore, request Request) Outcome {
	t.Helper()
	outcome, err := s.Apply(context.Background(), request, core.push)
	if err != nil {
		t.Fatal(err)
	}
	return outcome
}

func newSyncedStore(t *testing.T) (*Store, *recordingCore) {
	t.Helper()
	s := Open(filepath.Join(t.TempDir(), "speedcaps.json"))
	core := newRecordingCore()
	if err := s.Sync(context.Background(), core.push); err != nil {
		t.Fatal(err)
	}
	return s, core
}

func requireCoreMatches(t *testing.T, s *Store, core *recordingCore) {
	t.Helper()
	if got, want := core.state.State(), s.State(); !reflect.DeepEqual(got, want) {
		t.Fatalf("the core holds %+v, the node stored %+v", got, want)
	}
}

func TestScopedDiffPushesOnlyTheListedEmail(t *testing.T) {
	s, core := newSyncedStore(t)
	apply(t, s, core, diff(e("alice", 10_000_000, 0, 1), e("bob", 20_000_000, 0, 2)))
	before := len(core.pushes)

	apply(t, s, core, diff(e("alice", 15_000_000, 0, 3)))
	if len(core.pushes) != before+1 {
		t.Fatalf("expected one push, got %d", len(core.pushes)-before)
	}
	pushed := core.last()
	if pushed.ReplaceAll || len(pushed.Entries) != 1 || !reflect.DeepEqual(pushed.Entries[0], e("alice", 15_000_000, 0, 3)) {
		t.Fatalf("a scoped change pushed %+v", pushed)
	}
	requireCap(t, s, "bob", 20_000_000)
	requireCoreMatches(t, s, core)
}

func TestZeroCapsRemoveTheCapAndAStaleDiffStaysIgnored(t *testing.T) {
	s, core := newSyncedStore(t)
	apply(t, s, core, diff(e("alice", 10_000_000, 0, 4)))
	apply(t, s, core, diff(e("alice", 0, 0, 5)))
	requireCap(t, s, "alice", 0)

	pushes := len(core.pushes)
	outcome := apply(t, s, core, diff(e("alice", 10_000_000, 0, 4)))
	if len(core.pushes) != pushes || outcome.Changed != 0 || len(outcome.Rejected) != 0 {
		t.Fatalf("a stale diff below the tombstone was applied or reported: %+v", outcome)
	}
	requireCap(t, s, "alice", 0)
	requireCoreMatches(t, s, core)
}

func TestDelayedSnapshotKeepsTheNewerDiff(t *testing.T) {
	s, core := newSyncedStore(t)
	apply(t, s, core, snapshot(10, e("x", 10_000_000, 0, 10)))
	apply(t, s, core, diff(e("x", 20_000_000, 0, 11)))
	apply(t, s, core, snapshot(10, e("x", 10_000_000, 0, 10)))
	requireCap(t, s, "x", 20_000_000)

	outcome := apply(t, s, core, diff(e("x", 5_000_000, 0, 9)))
	if outcome.Changed != 0 || len(outcome.Rejected) != 0 {
		t.Fatalf("a diff at or below the snapshot changed state: %+v", outcome)
	}
	requireCap(t, s, "x", 20_000_000)
	requireCoreMatches(t, s, core)
}

func TestDelayedDiffAfterASnapshotThatDroppedTheEmailIsIgnored(t *testing.T) {
	s, core := newSyncedStore(t)
	apply(t, s, core, diff(e("x", 10_000_000, 0, 3)))
	apply(t, s, core, snapshot(9))
	requireCap(t, s, "x", 0)

	apply(t, s, core, diff(e("x", 30_000_000, 0, 7)))
	requireCap(t, s, "x", 0)
	requireCoreMatches(t, s, core)
}

func TestSnapshotBelowTheFloorIsAQuietNoOp(t *testing.T) {
	s, core := newSyncedStore(t)
	apply(t, s, core, snapshot(12, e("x", 10_000_000, 0, 4)))
	pushes := len(core.pushes)

	outcome := apply(t, s, core, snapshot(11, e("y", 10_000_000, 0, 5)))
	if outcome.Changed != 0 || len(outcome.Rejected) != 0 || len(core.pushes) != pushes {
		t.Fatalf("a snapshot below the floor changed or pushed something: %+v", outcome)
	}
	if got := s.State().Floor; got != 12 {
		t.Fatalf("floor moved to %d", got)
	}
	requireCap(t, s, "y", 0)
}

func TestRetryAfterAFailedCoreApplyReachesTheCore(t *testing.T) {
	s, core := newSyncedStore(t)
	core.fail = errors.New("core restarting")
	if _, err := s.Apply(context.Background(), diff(e("alice", 10_000_000, 0, 1)), core.push); err == nil {
		t.Fatal("a failed core apply reported success")
	}
	requireCap(t, s, "alice", 10_000_000)
	if !s.Dirty() {
		t.Fatal("the store did not remember that the core missed a change")
	}

	core.fail = nil
	apply(t, s, core, diff(e("alice", 10_000_000, 0, 1)))
	if !core.last().ReplaceAll {
		t.Fatal("the retry did not resend the whole set to the core")
	}
	if s.Dirty() {
		t.Fatal("the store still thinks the core is behind")
	}
	requireCoreMatches(t, s, core)
}

func TestLowerPanelCounterIsRecoveredByASnapshotAtTheHighWater(t *testing.T) {
	s, core := newSyncedStore(t)
	apply(t, s, core, snapshot(40, e("x", 10_000_000, 0, 50), e("y", 30_000_000, 0, 57)))

	outcome := apply(t, s, core, diff(e("x", 99_000_000, 0, 1)))
	if outcome.Changed != 0 || outcome.HighWater != 57 {
		t.Fatalf("a diff below the stored revisions answered %+v, want no change and high water 57", outcome)
	}
	requireCap(t, s, "x", 10_000_000)

	outcome = apply(t, s, core, snapshot(57, e("x", 5_000_000, 0, 2), e("z", 7_000_000, 0, 3)))
	requireCap(t, s, "x", 5_000_000)
	requireCap(t, s, "z", 7_000_000)
	requireCap(t, s, "y", 0)
	if outcome.HighWater != 57 {
		t.Fatalf("high water %d after the recovery snapshot, want 57", outcome.HighWater)
	}
	requireCoreMatches(t, s, core)
}

func TestSnapshotWinsWhenTheNodeHasNothingNewer(t *testing.T) {
	const base = 1_000
	s, core := newSyncedStore(t)
	apply(t, s, core, diff(e("x", 20_000_000, 0, base+10)))
	apply(t, s, core, snapshot(base+10, e("x", 10_000_000, 0, base-5)))
	requireCap(t, s, "x", 10_000_000)
	requireCoreMatches(t, s, core)
}

func TestSnapshotAtRevisionZero(t *testing.T) {
	s, core := newSyncedStore(t)
	outcome, err := s.Apply(context.Background(), snapshot(0), core.push)
	if err != nil || outcome.Changed != 0 || len(outcome.Rejected) != 0 {
		t.Fatalf("an empty snapshot at revision 0 answered %+v, %v", outcome, err)
	}

	apply(t, s, core, snapshot(0, e("x", 10_000_000, 0, 1)))
	requireCap(t, s, "x", 10_000_000)
	requireCoreMatches(t, s, core)
}

func TestInvalidEntriesAreRejectedAndTheRestApplied(t *testing.T) {
	s, core := newSyncedStore(t)
	outcome := apply(t, s, core, diff(e("", 10_000_000, 0, 3), e("y", 10_000_000, 0, 0), e("z", 10_000_000, 0, 4)))
	if len(outcome.Rejected) != 2 {
		t.Fatalf("rejected %+v, want the empty email and the zero revision", outcome.Rejected)
	}
	for _, rejection := range outcome.Rejected {
		if rejection.Reason == "" {
			t.Fatalf("a rejection has no reason: %+v", rejection)
		}
	}
	requireCap(t, s, "z", 10_000_000)
	requireCap(t, s, "y", 0)
}

func TestDuplicateDiffIsAQuietNoOp(t *testing.T) {
	s, core := newSyncedStore(t)
	apply(t, s, core, diff(e("x", 10_000_000, 0, 3)))
	pushes := len(core.pushes)
	outcome := apply(t, s, core, diff(e("x", 10_000_000, 0, 3)))
	if outcome.Changed != 0 || len(outcome.Rejected) != 0 || len(core.pushes) != pushes {
		t.Fatalf("a duplicate diff changed, rejected or pushed: %+v", outcome)
	}
}

func TestEveryAcceptedChangeIsOnDiskBeforeTheCoreSeesIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "speedcaps.json")
	s := Open(path)
	var onDisk State
	push := func(_ context.Context, change Change) error {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, &onDisk)
	}
	if _, err := s.Apply(context.Background(), diff(e("alice", 10_000_000, 2_000_000, 1), e("bob", 0, 0, 2)), push); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(onDisk, s.State()) {
		t.Fatalf("the core was told before the state hit the disk: disk %+v, memory %+v", onDisk, s.State())
	}

	reopened := Open(path)
	if !reflect.DeepEqual(reopened.State(), s.State()) {
		t.Fatalf("reopened state %+v, want %+v", reopened.State(), s.State())
	}
	if !reopened.Dirty() {
		t.Fatal("a reopened store must resend its state to the next core")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("the store file mode is %v", info.Mode().Perm())
		}
	}
}

func TestPersistFailureLeavesTheStateAndTheCoreUntouched(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s := Open(filepath.Join(blocker, "speedcaps.json"))
	core := newRecordingCore()
	_, err := s.Apply(context.Background(), diff(e("alice", 10_000_000, 0, 1)), core.push)
	if !errors.Is(err, ErrPersist) {
		t.Fatalf("expected a persistence error, got %v", err)
	}
	if len(core.pushes) != 0 {
		t.Fatal("the core was told about a change that is not on disk")
	}
	requireCap(t, s, "alice", 0)
}

func TestCorruptStoreIsMovedAsideAndTheNodeStarts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "speedcaps.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Open(path)
	if len(s.State().Entries) != 0 {
		t.Fatal("caps appeared from a corrupt store")
	}
	names, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	kept := false
	for _, entry := range names {
		if strings.HasPrefix(entry.Name(), "speedcaps.json.corrupt-") {
			kept = true
		}
	}
	if !kept {
		t.Fatal("the corrupt store was not kept for inspection")
	}
}

func TestMarkDirtyMakesTheNextChangeResendEverything(t *testing.T) {
	s, core := newSyncedStore(t)
	apply(t, s, core, diff(e("alice", 10_000_000, 0, 1)))
	s.MarkDirty()
	apply(t, s, core, diff(e("bob", 20_000_000, 0, 2)))
	if pushed := core.last(); !pushed.ReplaceAll || len(pushed.Entries) != 2 {
		t.Fatalf("after a core start the next change pushed %+v instead of the whole set", pushed)
	}
	requireCoreMatches(t, s, core)
}

func TestStaleNamesEveryEntryWhoseCapIsNotInForce(t *testing.T) {
	s, core := newSyncedStore(t)
	apply(t, s, core, diff(e("x", 10_000_000, 0, 5)))

	outcome := apply(t, s, core, diff(e("x", 99_000_000, 0, 5), e("y", 10_000_000, 0, 6)))
	if !reflect.DeepEqual(outcome.Stale, []string{"x"}) {
		t.Fatalf("an equal revision with another cap answered stale %v, want [x]", outcome.Stale)
	}
	outcome = apply(t, s, core, diff(e("x", 10_000_000, 0, 5)))
	if len(outcome.Stale) != 0 {
		t.Fatalf("an equal revision with the cap in force answered stale %v", outcome.Stale)
	}

	apply(t, s, core, snapshot(20, e("x", 10_000_000, 0, 5), e("y", 10_000_000, 0, 6)))
	outcome = apply(t, s, core, diff(e("z", 10_000_000, 0, 19), e("w", 10_000_000, 0, 21)))
	if !reflect.DeepEqual(outcome.Stale, []string{"z"}) {
		t.Fatalf("a diff the floor covers answered stale %v, want [z]", outcome.Stale)
	}
	outcome = apply(t, s, core, diff(e("z", 0, 0, 19), e("x", 10_000_000, 0, 3)))
	if len(outcome.Stale) != 0 {
		t.Fatalf("older entries whose caps are already in force answered stale %v", outcome.Stale)
	}

	apply(t, s, core, diff(e("x", 30_000_000, 0, 25)))
	outcome = apply(t, s, core, snapshot(22, e("x", 10_000_000, 0, 20), e("y", 10_000_000, 0, 6), e("w", 10_000_000, 0, 21)))
	if !reflect.DeepEqual(outcome.Stale, []string{"x"}) {
		t.Fatalf("a snapshot entry the node kept a newer value for answered stale %v, want [x]", outcome.Stale)
	}
	requireCap(t, s, "x", 30_000_000)

	outcome = apply(t, s, core, snapshot(21, e("x", 30_000_000, 0, 1), e("y", 1, 0, 1), e("", 1, 0, 1)))
	if !reflect.DeepEqual(outcome.Stale, []string{"y"}) || len(outcome.Rejected) != 1 {
		t.Fatalf("a snapshot below the floor answered stale %v and rejected %v, want only the entry whose cap differs stale and the invalid one rejected", outcome.Stale, outcome.Rejected)
	}

	outcome = apply(t, s, core, diff(e("v", 10_000_000, 0, 40)))
	if len(outcome.Stale) != 0 {
		t.Fatalf("an applied entry was reported stale: %v", outcome.Stale)
	}
	requireCap(t, s, "v", 10_000_000)
	requireCoreMatches(t, s, core)
}

func TestInvalidSnapshotEntriesCountAsNotListed(t *testing.T) {
	s, core := newSyncedStore(t)
	apply(t, s, core, diff(e("x", 10_000_000, 0, 3), e("y", 20_000_000, 0, 4)))
	outcome := apply(t, s, core, snapshot(9, e("x", 10_000_000, 0, 0), e("y", 20_000_000, 0, 4)))
	if len(outcome.Rejected) != 1 {
		t.Fatalf("rejected %v, want the revision 0 entry", outcome.Rejected)
	}
	requireCap(t, s, "x", 0)
	requireCap(t, s, "y", 20_000_000)
	if got := s.State(); len(got.Entries) != 1 || got.Entries[0].Email != "y" || got.Floor != 9 {
		t.Fatalf("an invalid entry kept an old record: %+v", got)
	}
	requireCoreMatches(t, s, core)
}

func TestStaleComparesTheUploadCapToo(t *testing.T) {
	s, core := newSyncedStore(t)
	apply(t, s, core, diff(e("x", 10_000_000, 5_000_000, 5)))

	outcome := apply(t, s, core, diff(e("x", 10_000_000, 7_000_000, 5)))
	if !reflect.DeepEqual(outcome.Stale, []string{"x"}) {
		t.Fatalf("an equal revision whose upload cap differs answered stale %v, want [x]", outcome.Stale)
	}
	outcome = apply(t, s, core, diff(e("x", 10_000_000, 5_000_000, 5)))
	if len(outcome.Stale) != 0 {
		t.Fatalf("an equal revision with both caps in force answered stale %v", outcome.Stale)
	}
}

func TestMarkDirtyDoesNotWaitBehindAHungPush(t *testing.T) {
	s := NewMemoryStore()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	pushing := make(chan struct{})
	hung := func(ctx context.Context, _ Change) error {
		close(pushing)
		<-ctx.Done()
		return ctx.Err()
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = s.Apply(ctx, diff(e("12", 1_000_000, 0, 1)), hung)
	}()
	<-pushing
	marked := make(chan time.Duration, 1)
	go func() {
		begin := time.Now()
		s.MarkDirty()
		marked <- time.Since(begin)
	}()
	select {
	case waited := <-marked:
		if waited > 100*time.Millisecond {
			t.Fatalf("MarkDirty waited %s behind a hung core push", waited)
		}
	case <-time.After(time.Second):
		t.Fatal("MarkDirty waited behind a hung core push")
	}
	<-done
}

func TestARestartDuringAPushLeavesTheStoreDirty(t *testing.T) {
	s, core := newSyncedStore(t)
	restartsMidPush := func(ctx context.Context, change Change) error {
		s.MarkDirty()
		return core.push(ctx, change)
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.Apply(context.Background(), diff(e("12", 1_000_000, 0, 1)), restartsMidPush)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a core restart during a push deadlocked the store")
	}
	if !s.Dirty() {
		t.Fatal("a core that restarted during the push is taken as caught up")
	}
	apply(t, s, core, diff(e("13", 2_000_000, 0, 2)))
	if !core.last().ReplaceAll {
		t.Fatal("the change after a restart during a push did not resend the whole set")
	}
	requireCoreMatches(t, s, core)
}
