package speedcap

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func scopedEntry(email string, down, revision uint64, tags ...string) Entry {
	return Entry{Email: email, Down: down, Revision: revision, InboundTags: tags}
}

func TestTheScopeIsPartOfTheStoredCap(t *testing.T) {
	s, core := newSyncedStore(t)
	apply(t, s, core, diff(scopedEntry("alice", 10_000_000, 1, "in-b", "in-a", "in-b", "")))
	want := []Entry{scopedEntry("alice", 10_000_000, 1, "in-a", "in-b")}
	if got := s.State().Entries; !reflect.DeepEqual(got, want) {
		t.Fatalf("the node stored %+v, want %+v", got, want)
	}
	if got := core.last().Entries; !reflect.DeepEqual(got, want) {
		t.Fatalf("the core was sent %+v, want %+v", got, want)
	}
	raw, err := os.ReadFile(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"inbound_tags":["in-a","in-b"]`) {
		t.Fatalf("the store file lacks the scope: %s", raw)
	}
	if got := Open(s.Path()).State().Entries; !reflect.DeepEqual(got, want) {
		t.Fatalf("a reopened store holds %+v, want %+v", got, want)
	}

	outcome := apply(t, s, core, diff(scopedEntry("alice", 10_000_000, 2, "in-c")))
	if outcome.Changed != 1 || !reflect.DeepEqual(core.last().Entries, []Entry{scopedEntry("alice", 10_000_000, 2, "in-c")}) {
		t.Fatalf("a change of scope alone was not applied and pushed: %+v, pushed %+v", outcome, core.last())
	}
	requireCoreMatches(t, s, core)
}

func TestStaleComparesTheScope(t *testing.T) {
	s, core := newSyncedStore(t)
	apply(t, s, core, diff(scopedEntry("alice", 10_000_000, 5, "in-a", "in-b")))
	for _, c := range []struct {
		name  string
		entry Entry
		stale bool
	}{
		{"the same scope in another order with a duplicate", scopedEntry("alice", 10_000_000, 5, "in-b", "in-a", "in-a"), false},
		{"a narrower scope at the same revision", scopedEntry("alice", 10_000_000, 5, "in-a"), true},
		{"no scope at the same revision", scopedEntry("alice", 10_000_000, 5), true},
		{"an older entry with the enforced scope", scopedEntry("alice", 10_000_000, 3, "in-a", "in-b"), false},
		{"an older entry with another scope", scopedEntry("alice", 10_000_000, 3, "in-c"), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			outcome := apply(t, s, core, diff(c.entry))
			if got := len(outcome.Stale) == 1; got != c.stale {
				t.Fatalf("stale %v, want stale=%v", outcome.Stale, c.stale)
			}
		})
	}

	outcome := apply(t, s, core, diff(scopedEntry("alice", 0, 6, "in-a")))
	if len(outcome.Stale) != 0 {
		t.Fatalf("a removal that names a scope is reported stale: %v", outcome.Stale)
	}
	if got := s.State().Entries; !reflect.DeepEqual(got, []Entry{e("alice", 0, 0, 6)}) {
		t.Fatalf("a tombstone keeps a scope: %+v", got)
	}
	requireCoreMatches(t, s, core)
}
