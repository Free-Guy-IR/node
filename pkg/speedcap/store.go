package speedcap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const stateVersion = 1

var ErrPersist = errors.New("speed caps could not be persisted")

type Entry struct {
	Email       string   `json:"email"`
	Down        uint64   `json:"down_bps"`
	Up          uint64   `json:"up_bps"`
	Revision    uint64   `json:"revision"`
	InboundTags []string `json:"inbound_tags,omitempty"`
}

type State struct {
	Version int     `json:"version"`
	Floor   uint64  `json:"floor"`
	Entries []Entry `json:"entries"`
}

type Request struct {
	Entries    []Entry
	ReplaceAll bool
	Snapshot   uint64
}

type Change struct {
	Entries    []Entry
	ReplaceAll bool
	Snapshot   uint64
}

type Rejection struct {
	Email  string
	Reason string
}

type Outcome struct {
	Rejected  []Rejection
	Stale     []string
	HighWater uint64
	Changed   int
	Pushed    bool
}

type PushFunc func(context.Context, Change) error

type record struct {
	down     uint64
	up       uint64
	revision uint64
	tags     string
}

func canonicalTags(down, up uint64, tags []string) string {
	if down == 0 && up == 0 {
		return ""
	}
	kept := make([]string, 0, len(tags))
	for _, tag := range tags {
		if tag != "" {
			kept = append(kept, tag)
		}
	}
	sort.Strings(kept)
	var b strings.Builder
	for _, tag := range slices.Compact(kept) {
		b.WriteString(strconv.Itoa(len(tag)))
		b.WriteByte(':')
		b.WriteString(tag)
	}
	return b.String()
}

func splitTags(key string) []string {
	var tags []string
	for key != "" {
		colon := strings.IndexByte(key, ':')
		size, _ := strconv.Atoi(key[:colon])
		tags = append(tags, key[colon+1:colon+1+size])
		key = key[colon+1+size:]
	}
	return tags
}

type Store struct {
	mu         sync.Mutex
	path       string
	floor      uint64
	records    map[string]record
	failed     bool
	synced     uint64
	epoch      atomic.Uint64
	leaseGen   uint64
	leaseArmed bool
}

func Normalize(email string) string {
	return strings.ToLower(email)
}

func NewMemoryStore() *Store {
	s := &Store{records: make(map[string]record)}
	s.epoch.Store(1)
	return s
}

func (s *Store) dirtyLocked() bool {
	return s.failed || s.epoch.Load() != s.synced
}

func (s *Store) pushLocked(ctx context.Context, change Change, push PushFunc) error {
	epoch := s.epoch.Load()
	if err := push(ctx, change); err != nil {
		s.failed = true
		return err
	}
	s.failed = false
	s.synced = epoch
	return nil
}

func Open(path string) *Store {
	s := NewMemoryStore()
	s.path = path
	if path == "" {
		return s
	}
	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return s
	case err != nil:
		log.Printf("speed caps: %s could not be read, starting without caps until the panel resends them: %v", path, err)
		return s
	}
	var state State
	if err := json.Unmarshal(raw, &state); err != nil {
		kept := fmt.Sprintf("%s.corrupt-%d", path, time.Now().Unix())
		if renameErr := os.Rename(path, kept); renameErr != nil {
			log.Printf("speed caps: %s is corrupt (%v) and could not be moved aside: %v", path, err, renameErr)
		} else {
			log.Printf("speed caps: %s is corrupt (%v), kept as %s, starting without caps until the panel resends them", path, err, kept)
		}
		return s
	}
	s.floor = state.Floor
	for _, entry := range state.Entries {
		key := Normalize(entry.Email)
		if key == "" || entry.Revision == 0 {
			continue
		}
		s.records[key] = record{down: entry.Down, up: entry.Up, revision: entry.Revision, tags: canonicalTags(entry.Down, entry.Up, entry.InboundTags)}
	}
	return s
}

func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

func invalidReason(entry Entry) string {
	switch {
	case entry.Email == "":
		return "email must not be empty"
	case entry.Revision == 0:
		return "revision must be positive"
	}
	return ""
}

func accepts(stored, revision, floor uint64, replaceAll bool, snapshot uint64) bool {
	if replaceAll {
		return stored <= snapshot || revision > stored
	}
	return revision > max(stored, floor)
}

type plan struct {
	floor    uint64
	records  map[string]record
	changed  []string
	rejected []Rejection
	stale    []string
}

func (s *Store) plan(request Request) plan {
	p := s.planChanges(request)
	p.markStale(request.Entries)
	return p
}

func (s *Store) planChanges(request Request) plan {
	p := plan{floor: s.floor, records: make(map[string]record, len(s.records))}
	for key, rec := range s.records {
		p.records[key] = rec
	}
	ignored := request.ReplaceAll && request.Snapshot < s.floor

	touched := make(map[string]struct{})
	listed := make(map[string]struct{})
	for _, entry := range request.Entries {
		key := Normalize(entry.Email)
		if reason := invalidReason(entry); reason != "" {
			p.rejected = append(p.rejected, Rejection{Email: entry.Email, Reason: reason})
			continue
		}
		if request.ReplaceAll {
			listed[key] = struct{}{}
		}
		stored, known := p.records[key]
		if ignored || !accepts(stored.revision, entry.Revision, p.floor, request.ReplaceAll, request.Snapshot) {
			continue
		}
		revision := entry.Revision
		if request.ReplaceAll {
			revision = max(revision, request.Snapshot)
		}
		updated := record{down: entry.Down, up: entry.Up, revision: revision, tags: canonicalTags(entry.Down, entry.Up, entry.InboundTags)}
		if known && stored == updated {
			continue
		}
		p.records[key] = updated
		touched[key] = struct{}{}
	}

	if ignored {
		return p
	}

	if request.ReplaceAll {
		for key, rec := range p.records {
			if _, ok := listed[key]; ok || rec.revision > request.Snapshot {
				continue
			}
			delete(p.records, key)
			touched[key] = struct{}{}
		}
		if request.Snapshot != p.floor {
			touched[""] = struct{}{}
		}
		p.floor = request.Snapshot
		for key, rec := range p.records {
			if rec.down == 0 && rec.up == 0 && rec.revision <= p.floor {
				delete(p.records, key)
			}
		}
	}

	for key := range touched {
		p.changed = append(p.changed, key)
	}
	sort.Strings(p.changed)
	return p
}

func (p *plan) markStale(entries []Entry) {
	reported := make(map[string]struct{})
	for _, entry := range entries {
		if invalidReason(entry) != "" {
			continue
		}
		key := Normalize(entry.Email)
		if _, seen := reported[key]; seen {
			continue
		}
		if current := p.records[key]; current.down != entry.Down || current.up != entry.Up || current.tags != canonicalTags(entry.Down, entry.Up, entry.InboundTags) {
			reported[key] = struct{}{}
			p.stale = append(p.stale, entry.Email)
		}
	}
}

func stateOf(floor uint64, records map[string]record) State {
	state := State{Version: stateVersion, Floor: floor, Entries: make([]Entry, 0, len(records))}
	for key, rec := range records {
		state.Entries = append(state.Entries, Entry{Email: key, Down: rec.down, Up: rec.up, Revision: rec.revision, InboundTags: splitTags(rec.tags)})
	}
	sort.Slice(state.Entries, func(i, j int) bool { return state.Entries[i].Email < state.Entries[j].Email })
	return state
}

func (s *Store) persist(state State) error {
	if s.path == "" {
		return nil
	}
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return err
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func highWater(floor uint64, records map[string]record) uint64 {
	high := floor
	for _, rec := range records {
		high = max(high, rec.revision)
	}
	return high
}

func (s *Store) mirrorLocked() Change {
	state := stateOf(s.floor, s.records)
	return Change{Entries: state.Entries, ReplaceAll: true, Snapshot: s.floor}
}

func (s *Store) diffLocked(keys []string) Change {
	change := Change{Entries: make([]Entry, 0, len(keys))}
	for _, key := range keys {
		rec := s.records[key]
		change.Entries = append(change.Entries, Entry{Email: key, Down: rec.down, Up: rec.up, Revision: rec.revision, InboundTags: splitTags(rec.tags)})
	}
	return change
}

func (s *Store) Apply(ctx context.Context, request Request, push PushFunc) (Outcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if request.ReplaceAll {
		s.leaseArmed = false
	}
	return s.applyLocked(ctx, request, push)
}

func (s *Store) applyLocked(ctx context.Context, request Request, push PushFunc) (Outcome, error) {
	p := s.plan(request)
	outcome := Outcome{Rejected: p.rejected, Stale: p.stale, Changed: len(p.changed)}
	if len(p.changed) > 0 {
		if err := s.persist(stateOf(p.floor, p.records)); err != nil {
			return outcome, fmt.Errorf("%w: %v", ErrPersist, err)
		}
		s.floor, s.records = p.floor, p.records
	}
	outcome.HighWater = highWater(s.floor, s.records)

	dirty := s.dirtyLocked()
	if len(p.changed) == 0 && !dirty {
		return outcome, nil
	}
	change := s.mirrorLocked()
	if !dirty && !request.ReplaceAll {
		change = s.diffLocked(p.changed)
	}
	if err := s.pushLocked(ctx, change, push); err != nil {
		return outcome, err
	}
	outcome.Pushed = true
	return outcome, nil
}

func (s *Store) ArmLease() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leaseGen++
	s.leaseArmed = true
	return s.leaseGen
}

func (s *Store) EndLease() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leaseArmed = false
}

func (s *Store) ExpireLease(ctx context.Context, lease uint64, push PushFunc) (bool, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.leaseArmed || lease != s.leaseGen {
		return false, 0, nil
	}
	cleared := len(s.records)
	_, err := s.applyLocked(ctx, Request{ReplaceAll: true, Snapshot: highWater(s.floor, s.records)}, push)
	if errors.Is(err, ErrPersist) {
		return false, 0, err
	}
	s.leaseArmed = false
	return true, cleared, err
}

func (s *Store) Sync(ctx context.Context, push PushFunc) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pushLocked(ctx, s.mirrorLocked(), push)
}

func (s *Store) MarkDirty() {
	if s == nil {
		return
	}
	s.epoch.Add(1)
}

func (s *Store) Dirty() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dirtyLocked()
}

func (s *Store) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return stateOf(s.floor, s.records)
}

func (s *Store) HighWater() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return highWater(s.floor, s.records)
}
