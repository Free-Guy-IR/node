package xray

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pasarguard/node/backend/xray/api"
	"github.com/pasarguard/node/common"
)

func unrevokedInbounds(x *Xray) map[string]bool {
	out := map[string]bool{}
	for _, inbound := range x.activeConfig().InboundConfigs {
		inbound.mu.RLock()
		if inbound.unrevoked {
			out[inbound.Tag] = true
		}
		inbound.mu.RUnlock()
	}
	return out
}

func anyUnsettled(x *Xray) bool {
	for _, inbound := range x.activeConfig().InboundConfigs {
		inbound.mu.RLock()
		unsettled := len(inbound.unsettled) > 0
		inbound.mu.RUnlock()
		if unsettled {
			return true
		}
	}
	return false
}

func TestTheUnrevokedMarkFollowsOnlyASuccessfulFallbackRemoval(t *testing.T) {
	cases := []struct {
		name      string
		stockCore bool
		removeErr error
		wantMark  bool
	}{
		{"patched core revokes", false, nil, false},
		{"stock core removes", true, nil, true},
		{"stock core fails the removal", true, errors.New("rpc error: code = Unavailable desc = connection refused"), false},
		{"stock core reports the user absent", true, errors.New("app/proxyman/inbound: User 1.alice not found."), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			x, service := newRecordingXrayWith(t, &fakeInboundService{stockCore: c.stockCore, removeErr: c.removeErr})
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := x.SyncUser(ctx, userOnInbounds("1.alice", "a")); err != nil {
				t.Fatal(err)
			}
			service.take()
			err := x.SyncUser(ctx, userOnInbounds("1.alice"))
			t.Logf("operations %v, error %v, unrevoked %v, unsettled %v", service.take(), err, unrevokedInbounds(x), anyUnsettled(x))
			if got := unrevokedInbounds(x)["a"]; got != c.wantMark {
				t.Fatalf("inbound a unrevoked = %v, want %v", got, c.wantMark)
			}
			if c.removeErr != nil && !strings.Contains(c.removeErr.Error(), "not found") && !anyUnsettled(x) {
				t.Fatal("a failed removal left no unsettled user, so a full sync could keep the core")
			}
		})
	}
}

func TestBatchUpdatesAndCredentialSwapsOnAStockCoreMarkTheInbound(t *testing.T) {
	x, service := newRecordingXray(t, true)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := x.UpdateUsers(ctx, []*common.User{userOnInbounds("1.alice", "a", "c"), userOnInbounds("2.bob", "b")}); err != nil {
		t.Fatal(err)
	}
	service.take()
	if err := x.UpdateUsers(ctx, []*common.User{userOnInbounds("1.alice", "a")}); err != nil {
		t.Fatal(err)
	}
	marks := unrevokedInbounds(x)
	t.Logf("batch removal from c: operations %v, unrevoked %v", service.take(), marks)
	if !marks["c"] || marks["b"] || marks["a"] {
		t.Fatalf("after a batch removal from c only c must be marked, got %v", marks)
	}

	rotated := userOnInbounds("2.bob", "b")
	rotated.Proxies.Vless.Id = uuid.NewString()
	if err := x.SyncUser(ctx, rotated); err != nil {
		t.Fatal(err)
	}
	t.Logf("credential swap on b: operations %v, unrevoked %v", service.take(), unrevokedInbounds(x))
	if !unrevokedInbounds(x)["b"] {
		t.Fatal("a credential swap the stock core could not revoke left inbound b unmarked")
	}
}

func coreRevokesSessions(t *testing.T, back *Xray) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return !errors.Is(back.handler.RevokeInboundUser(ctx, sessionTestInbound, "0.nobody"), api.ErrRevokeUnsupported)
}

func openFlowingStream(t *testing.T, inboundPort int, id uuid.UUID, source *net.TCPAddr) net.Conn {
	t.Helper()
	conn := openVlessStream(t, inboundPort, id, source)
	requireFlowing(t, conn, "when opened")
	return conn
}

func stillFlowing(conn net.Conn, window time.Duration) bool {
	_ = conn.SetReadDeadline(time.Now().Add(window))
	moved, err := io.Copy(io.Discard, conn)
	return moved > 0 && errors.Is(err, os.ErrDeadlineExceeded)
}

func TestTheUnrevokedMarkLivesUntilTheFullSyncThatRestartsACoreThatCannotRevoke(t *testing.T) {
	forEachXrayBinary(t, func(t *testing.T, binary string) {
		aliceID, bobID := uuid.New(), uuid.New()
		alice := sessionUser("1.alice", aliceID, sessionTestInbound)
		bob := sessionUser("2.bob", bobID, sessionTestInbound)
		back, inboundPort := startSessionBackend(t, binary, alice, bob)
		if coreRevokesSessions(t, back) {
			t.Skip("this core revokes sessions, so no removal falls back to a plain remove")
		}
		source := startByteSource(t)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		bobStream := openFlowingStream(t, inboundPort, bobID, source)
		if err := back.SyncUser(ctx, sessionUser("2.bob", bobID)); err != nil {
			t.Fatal(err)
		}
		t.Logf("after the incremental removal: unrevoked %v, bob still flowing %v", unrevokedInbounds(back), stillFlowing(bobStream, time.Second))

		moved := downloadToEnd(t, inboundPort, aliceID, 24<<20)
		waitForCounters(t, back, common.StatType_UsersStat, []string{"1.alice"}, downlink("1.alice", moved))
		restarted := fullSyncRestarted(t, back, "the first full sync after the removal", alice)
		flowing := stillFlowing(bobStream, 2*time.Second)
		billed := onlyNames(mustReadCounters(t, back, common.StatType_UsersStat, true), "1.alice")
		t.Logf("first full sync: restarted %v, bob still flowing %v, unrevoked after %v, alice billed %v of %d", restarted, flowing, unrevokedInbounds(back), billed, moved)
		if !restarted || flowing {
			t.Fatalf("the full sync after an unrevoked removal must restart the core and cut bob (restarted %v, flowing %v)", restarted, flowing)
		}
		if billed["1.alice|downlink"] != moved {
			t.Fatalf("the restart lost or repeated alice's unread traffic: billed %v, moved %d", billed, moved)
		}
		if marks := unrevokedInbounds(back); len(marks) != 0 {
			t.Fatalf("the mark survived the restart: %v", marks)
		}
		if fullSyncRestarted(t, back, "a second unchanged full sync", alice) {
			t.Fatal("a second unchanged full sync restarted the core again")
		}

		if err := back.SyncUser(ctx, bob); err != nil {
			t.Fatalf("re-adding bob: %v", err)
		}
		readded := openFlowingStream(t, inboundPort, bobID, source)
		t.Logf("bob re-added: his new stream flows, unrevoked %v", unrevokedInbounds(back))
		t.Logf("full sync after the re-add restarted the core: %v", fullSyncRestarted(t, back, "the full sync after the re-add", alice, bob))
		_ = readded.Close()
		_ = openFlowingStream(t, inboundPort, bobID, source).Close()
	})
}

func TestACoreThatRevokesKeepsTheSkipAfterRemovalsAndRotations(t *testing.T) {
	forEachXrayBinary(t, func(t *testing.T, binary string) {
		aliceID, bobID := uuid.New(), uuid.New()
		alice := sessionUser("1.alice", aliceID, sessionTestInbound)
		bob := sessionUser("2.bob", bobID, sessionTestInbound)
		back, inboundPort := startSessionBackend(t, binary, alice, bob)
		if !coreRevokesSessions(t, back) {
			t.Skip("this core cannot revoke sessions")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		bobStream := openFlowingStream(t, inboundPort, bobID, startByteSource(t))
		if err := back.SyncUser(ctx, sessionUser("2.bob", bobID)); err != nil {
			t.Fatal(err)
		}
		if stillFlowing(bobStream, time.Second) {
			t.Fatal("a core that revokes left a removed user's stream flowing")
		}
		rotated := sessionUser("1.alice", uuid.New(), sessionTestInbound)
		if err := back.SyncUser(ctx, rotated); err != nil {
			t.Fatal(err)
		}
		if err := back.SyncUser(ctx, bob); err != nil {
			t.Fatal(err)
		}
		if err := back.SyncUser(ctx, sessionUser("2.bob", bobID)); err != nil {
			t.Fatal(err)
		}
		if marks := unrevokedInbounds(back); len(marks) != 0 {
			t.Fatalf("a core that revokes marked %v", marks)
		}
		if fullSyncRestarted(t, back, "a full sync after removals and a rotation", rotated) {
			t.Fatal("a full sync that changed nothing restarted a core that revokes, after removals and a rotation")
		}
	})
}
