package singbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pasarguard/node/common"
)

// userEntryForType extracts the sing-box user object a given inbound type needs
// from a common.User, if that user actually has the matching proxy sub-message
// configured. The name is always the user's email. Returns false when the user
// has no email or no proxy of that type.
//
//   - hysteria2   -> {name, password}
//   - vless       -> {name, uuid, flow}
//   - vmess       -> {name, uuid}
//   - trojan      -> {name, password}
//   - shadowsocks -> {name, password}
//   - tuic        -> {name, uuid, password}
func userEntryForType(user *common.User, typ string) (userEntry, bool) {
	email := user.GetEmail()
	if email == "" {
		return userEntry{}, false
	}
	proxies := user.GetProxies()
	switch typ {
	case "hysteria2":
		p := proxies.GetHysteria2()
		if p.GetPassword() == "" {
			return userEntry{}, false
		}
		return userEntry{Name: email, Password: p.GetPassword()}, true
	case "vless":
		p := proxies.GetVless()
		if p == nil {
			return userEntry{}, false
		}
		return userEntry{Name: email, UUID: p.GetId(), Flow: p.GetFlow()}, true
	case "vmess":
		p := proxies.GetVmess()
		if p == nil {
			return userEntry{}, false
		}
		return userEntry{Name: email, UUID: p.GetId()}, true
	case "trojan":
		p := proxies.GetTrojan()
		if p == nil {
			return userEntry{}, false
		}
		return userEntry{Name: email, Password: p.GetPassword()}, true
	case "shadowsocks":
		p := proxies.GetShadowsocks()
		if p == nil {
			return userEntry{}, false
		}
		return userEntry{Name: email, Password: p.GetPassword()}, true
	case "tuic":
		p := proxies.GetTuic()
		if p == nil {
			return userEntry{}, false
		}
		return userEntry{Name: email, UUID: p.GetUuid(), Password: p.GetPassword()}, true
	default:
		return userEntry{}, false
	}
}

// syncUsers replaces the full user list of every indexed inbound: a user is
// kept on an inbound only if it (a) carries the proxy sub-message matching that
// inbound's type and (b) lists the inbound's tag in its Inbounds. Mirrors xray's
// Config.syncUsers (full resync).
func (c *Config) syncUsers(users []*common.User) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, inbound := range c.inbounds {
		inbound.users = make(map[string]userEntry)
	}

	for _, user := range users {
		for _, tag := range user.GetInbounds() {
			inbound, ok := c.inbounds[tag]
			if !ok {
				continue
			}
			entry, ok := userEntryForType(user, inbound.typ)
			if !ok {
				continue
			}
			inbound.users[entry.Name] = entry
		}
	}
}

// updateUsers upserts/removes only the given users against every indexed
// inbound, leaving all other already-synced users untouched. A user is
// added/updated on an inbound's tag if it is active there (has the matching
// proxy for that inbound's type and lists that tag), otherwise it is removed
// from that inbound if present. Mirrors xray's Config.updateUsers/
// buildInboundUpdates incremental-merge semantics.
func (c *Config) updateUsers(users []*common.User) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, user := range users {
		email := user.GetEmail()
		if email == "" {
			continue
		}

		activeTags := make(map[string]struct{})
		for _, tag := range user.GetInbounds() {
			activeTags[tag] = struct{}{}
		}

		for tag, inbound := range c.inbounds {
			if _, isActive := activeTags[tag]; isActive {
				if entry, ok := userEntryForType(user, inbound.typ); ok {
					inbound.users[email] = entry
					continue
				}
			}
			delete(inbound.users, email)
		}
	}
}

// upsertUser is the single-user form of updateUsers, used by SyncUser.
func (c *Config) upsertUser(user *common.User) {
	c.updateUsers([]*common.User{user})
}

// singBoxSyncDebounceWindow is how long enqueueSync waits, after the most
// recent call to join a batch, before flushing it - it slides forward on
// every new call that joins an in-flight batch, so a trickle of syncs a
// couple seconds apart keeps extending the wait instead of each one
// triggering its own restart.
//
// singBoxSyncDebounceMaxWait caps that sliding window so sustained load
// can't delay a batch indefinitely: once this much time has passed since
// the batch's first call, it flushes regardless of how recently the last
// one joined.
//
// Both values come from live production log analysis: restart gaps
// (each one a separate SyncUser call, each disconnecting every Hysteria2
// user on the node) ranged from ~1s to ~25s apart. A single fixed window
// can only ever catch bursts tighter than itself - short windows miss
// most of that spread, long ones needlessly delay genuinely isolated
// syncs. The sliding window keeps genuinely close-together syncs merged
// however long the burst runs, while the max-wait cap keeps that bound
// well clear of the widely-spaced (13s, 25s) gaps that should just apply
// on their own.
const (
	singBoxSyncDebounceWindow  = 2 * time.Second
	singBoxSyncDebounceMaxWait = 8 * time.Second
)

// singBoxPendingBatch accumulates config mutators from every SyncUser/
// SyncUsers/UpdateUsers call that arrives during one debounce window, so
// they can all be applied with a single restart. done is closed (not sent
// on) once the batch's restart has completed, waking every caller waiting
// on it at once; err is only safe to read after that close happens-before
// relationship. mutators/lastActivity/deadline are only ever read or
// written while holding the owning SingBox's batchMu.
type singBoxPendingBatch struct {
	mutators     []func(*Config)
	done         chan struct{}
	err          error
	lastActivity time.Time
	deadline     time.Time
}

// SyncUser applies a single user's membership across all indexed inbounds and
// applies the resulting config to sing-box.
//
// Deviation from xray worth double-checking: xray's SyncUser/UpdateUsers add or
// remove a user live via the xray HandlerService gRPC API with no core restart.
// sing-box's experimental.v2ray_api only registers a StatsService (confirmed by
// reading experimental/v2rayapi/server.go on the dev box - only
// RegisterStatsServiceServer is called, there is no handler/proxyman-command
// equivalent). Our custom sing-box fork instead exposes a clash_api
// /inbounds/{tag}/users endpoint that lets us swap an inbound's user set live;
// when that endpoint is available every one of SyncUser/SyncUsers/UpdateUsers/
// UpdateUsersAndRestart applies with no restart. When it is not (older sing-box,
// api unreachable, or a rejected update) they fall back to rewriting the config
// file and restarting the process (brief connection drop for all users on this
// node). enqueueSync (below) coalesces rapid successive calls so that fallback
// restart, when it happens, happens as infrequently as possible.
func (s *SingBox) SyncUser(ctx context.Context, user *common.User) error {
	return s.enqueueSync(func(c *Config) { c.upsertUser(user) })
}

// SyncUsers fully replaces the user list on every indexed inbound and applies
// the resulting config to sing-box.
func (s *SingBox) SyncUsers(ctx context.Context, users []*common.User) error {
	return s.enqueueSync(func(c *Config) { c.syncUsers(users) })
}

// UpdateUsers incrementally merges the given users and applies the resulting
// config to sing-box.
//
// Note: kept as a distinct method (rather than aliasing) to preserve the
// Backend interface's semantics/call sites; on the fallback path it behaves
// identically to UpdateUsersAndRestart.
func (s *SingBox) UpdateUsers(ctx context.Context, users []*common.User) error {
	return s.enqueueSync(func(c *Config) { c.updateUsers(users) })
}

// UpdateUsersAndRestart behaves identically to UpdateUsers on this backend -
// see UpdateUsers's doc comment.
func (s *SingBox) UpdateUsersAndRestart(ctx context.Context, users []*common.User) error {
	return s.UpdateUsers(ctx, users)
}

// enqueueSync merges concurrent/rapid-succession user-sync requests into a
// single restart instead of one restart per call. Every caller that lands in
// the same batch still blocks until that batch's restart is confirmed applied
// (or failed) and gets that exact result back, preserving the original
// synchronous contract of SyncUser/SyncUsers/UpdateUsers - only the number of
// underlying restarts changes, not the caller-visible semantics.
func (s *SingBox) enqueueSync(mutate func(*Config)) error {
	b := s.enqueue(mutate)
	<-b.done
	return b.err
}

// QueueUser adds user's membership to the current (or a new) pending batch and
// returns immediately, without waiting for that batch to flush.
//
// Why this exists alongside enqueueSync/SyncUser: the panel's node bridge
// sends a burst of individually-queued users to this node over ONE
// client-streaming SyncUser RPC - the controller/rpc layer's loop calls
// stream.Recv() for the next message only after backend.SyncUser() returns
// for the current one. If SyncUser blocks until its batch flushes (as
// enqueueSync does), that receive loop stalls for the same duration, so the
// next already-in-flight message on the wire is never read in time to join
// the same batch - every message ends up starting (and waiting out) its own
// batch, and coalescing never actually happens despite the debounce logic
// being "correct" in isolation. This was caught by burst-testing against a
// real panel: 8 users synced back-to-back on one stream still produced 7
// restarts.
//
// QueueUser breaks that stall: the controller/rpc layer calls this instead
// of SyncUser when the backend supports it (see the nonBlockingUserSyncer
// interface check in controller/rpc/user.go), so it can immediately go back
// to stream.Recv() for the next message. Every message already sent by the
// client lands in the same batch, and the whole stream's worth of users
// restarts sing-box exactly once.
//
// Trade-off: the caller no longer learns whether the eventual restart
// succeeds (the stream ack now just means "queued", not "applied"). A failed
// flush is logged from flushBatch instead of returned to a waiter. This is
// judged acceptable because a failing restart is an infrastructure problem
// (bad generated config, sing-box binary/env issue) rather than something
// retryable per-user, and it will surface again on the very next sync for
// any of the same users.
func (s *SingBox) QueueUser(ctx context.Context, user *common.User) error {
	s.enqueue(func(c *Config) { c.upsertUser(user) })
	return nil
}

// enqueue adds mutate to the current pending batch (starting a new one and
// scheduling its flush check if none is pending) and returns that batch
// without waiting on it - enqueueSync blocks on the returned batch's done
// channel itself, QueueUser does not.
func (s *SingBox) enqueue(mutate func(*Config)) *singBoxPendingBatch {
	s.batchMu.Lock()
	b := s.batch
	isNew := b == nil
	now := time.Now()
	if isNew {
		b = &singBoxPendingBatch{
			done:     make(chan struct{}),
			deadline: now.Add(singBoxSyncDebounceMaxWait),
		}
		s.batch = b
	}
	b.mutators = append(b.mutators, mutate)
	b.lastActivity = now
	s.batchMu.Unlock()

	if isNew {
		s.scheduleFlushCheck(b)
	}

	return b
}

// scheduleFlushCheck flushes b once singBoxSyncDebounceWindow has passed
// with no further calls joining it, or once singBoxSyncDebounceMaxWait has
// elapsed since it was created, whichever comes first. It re-schedules
// itself with a fresh timer rather than resetting an existing one, which
// sidesteps the well-known race between time.Timer.Reset and a timer that
// may have already fired (see the time.Timer docs) at the cost of a few
// harmless extra timer firings under sustained load. Because this chain
// only ever calls flushBatch(b) once and then stops (it returns instead of
// rescheduling right after), b.done can never be closed twice.
func (s *SingBox) scheduleFlushCheck(b *singBoxPendingBatch) {
	time.AfterFunc(singBoxSyncDebounceWindow, func() {
		s.batchMu.Lock()
		if s.batch != b {
			// Already flushed.
			s.batchMu.Unlock()
			return
		}
		quiet := time.Since(b.lastActivity)
		atDeadline := !time.Now().Before(b.deadline)
		s.batchMu.Unlock()

		if quiet >= singBoxSyncDebounceWindow || atDeadline {
			s.flushBatch(b)
			return
		}
		s.scheduleFlushCheck(b)
	})
}

// flushBatch applies every mutator collected in b to a single cloned
// candidate config and applies it to sing-box once for the whole batch.
// Detaching b from s.batch happens before the (potentially slow) restart so
// calls arriving while a restart is already in flight start a fresh batch
// instead of blocking indefinitely on batchMu.
func (s *SingBox) flushBatch(b *singBoxPendingBatch) {
	s.batchMu.Lock()
	if s.batch == b {
		s.batch = nil
	}
	mutators := b.mutators
	s.batchMu.Unlock()

	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	candidate, err := s.config.Clone()
	if err == nil {
		for _, m := range mutators {
			m(candidate)
		}
		if s.config.sameUsers(candidate) {
			// The batch's net effect left every indexed inbound's user set
			// unchanged - the common case, since most syncs are traffic/online
			// updates or touch users in no indexed inbound. A restart here
			// would drop every session for nothing, so adopt the candidate
			// (cheap, keeps other fields current) without one.
			s.setConfig(candidate)
		} else if reloadErr := s.hotReloadUsersUnlessShutDown(candidate); reloadErr == nil {
			// The user set changed, but our custom sing-box lets us swap it live
			// through the clash_api /inbounds/{tag}/users endpoint (like xray's
			// HandlerService) - so the change takes effect with zero restart and
			// zero dropped sessions. Adopt the candidate to keep the stored
			// config current for the next real restart.
			s.setConfig(candidate)
		} else {
			// Live update unavailable (older sing-box without the endpoint, api
			// unreachable, or the update was rejected) - fall back to the safe
			// restart path so the change is never silently lost.
			log.Printf("sing-box: user hot-reload unavailable, falling back to restart: %v", reloadErr)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			err = s.applyConfigWithRestart(ctx, candidate)
			cancel()
		}
	}

	if err != nil {
		log.Printf("sing-box: batched user sync failed (%d user(s) in batch): %v", len(mutators), err)
	}

	b.err = err
	close(b.done)
}

func (s *SingBox) hotReloadUsersUnlessShutDown(candidate *Config) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.shutDown {
		return errShutDown
	}
	return s.hotReloadUsers(candidate)
}

// hotReloadUsers pushes every indexed inbound's user set from the candidate
// into the already-running core via the clash_api /inbounds/{tag}/users
// endpoint our custom sing-box exposes. On success the change is live with no
// restart and no dropped sessions - the sing-box counterpart to xray's live
// AddUser/RemoveUser. Any failure (endpoint absent on an older sing-box, api
// unreachable, or a rejected update on any tag) is returned so the caller falls
// back to the restart path and the change is never lost.
func (s *SingBox) hotReloadUsers(candidate *Config) error {
	port := candidate.ClashPort()
	if port == 0 {
		return fmt.Errorf("clash api port is not set")
	}
	sets := candidate.UserSets()
	if len(sets) == 0 {
		return nil
	}
	secret := candidate.clashAPISecret()
	client := &http.Client{Timeout: 5 * time.Second}
	for tag, set := range sets {
		endpoint := fmt.Sprintf("http://127.0.0.1:%d/inbounds/%s/users", port, url.PathEscape(tag))
		body, err := json.Marshal(map[string]any{"type": set.Type, "users": set.Users})
		if err != nil {
			return err
		}
		req, err := http.NewRequest(http.MethodPut, endpoint, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		if secret != "" {
			req.Header.Set("Authorization", "Bearer "+secret)
		}
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("user hot-reload for %q: %w", tag, err)
		}
		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("user hot-reload for %q: status %d: %s", tag, resp.StatusCode, strings.TrimSpace(withoutSecret(string(respBody), secret)))
		}
	}
	return nil
}

// applyConfigWithRestart restarts the core with candidate, waits for the API to
// become healthy, and rolls back to the previous config on any failure. Mirrors
// xray's Xray.applyConfigWithRestart/restorePreviousConfig.
func (s *SingBox) applyConfigWithRestart(ctx context.Context, candidate *Config) error {
	previous := s.config

	if err := s.restartCoreWithConfig(candidate); err != nil {
		if restoreErr := s.restorePreviousConfig(previous); restoreErr != nil {
			return fmt.Errorf("%w; failed to restore previous sing-box config: %v", err, restoreErr)
		}
		return err
	}

	if err := s.checkStatus(ctx); err != nil {
		if restoreErr := s.restorePreviousConfig(previous); restoreErr != nil {
			return fmt.Errorf("%w; failed to restore previous sing-box config: %v", err, restoreErr)
		}
		return err
	}

	s.setConfig(candidate)
	return nil
}

func (s *SingBox) restorePreviousConfig(previous *Config) error {
	if previous == nil {
		return errors.New("previous sing-box config is nil")
	}

	log.Println("restoring previous sing-box config after failed restart")
	if err := s.restartCoreWithConfig(previous); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := s.checkStatus(ctx); err != nil {
		return err
	}

	s.setConfig(previous)
	return nil
}

func withoutSecret(text, secret string) string {
	if secret == "" {
		return text
	}
	return strings.ReplaceAll(text, secret, maskedClashSecret)
}
