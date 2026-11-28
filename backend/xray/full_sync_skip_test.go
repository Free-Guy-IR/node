package xray

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pasarguard/node/common"
)

func fullSyncRestarted(t *testing.T, x *Xray, what string, users ...*common.User) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	before := liveCorePID(x)
	if err := x.SyncUsers(ctx, users); err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	after := liveCorePID(x)
	if after == 0 {
		t.Fatalf("%s left no core running", what)
	}
	return after != before
}

func withVlessID(user *common.User, id string) *common.User {
	copied := syncTestUser(user.GetEmail(), user.GetInbounds()...)
	copied.Proxies.Vless.Id = id
	return copied
}

func TestAFullSyncRestartsTheCoreOnlyWhenItWouldServeOtherUsers(t *testing.T) {
	h := newRestartHarness(t, syncTestInbounds)
	alice := syncTestUser("1.alice", "vless", "trojan")
	bob := syncTestUser("2.bob", "vmess", "ss")

	if !fullSyncRestarted(t, h.x, "the first full sync", alice, bob) {
		t.Fatal("the first full sync did not start the core")
	}
	if fullSyncRestarted(t, h.x, "the same users in another order", bob, alice, alice) {
		t.Fatal("a full sync with the same users restarted the core")
	}

	changes := []struct {
		name  string
		users []*common.User
	}{
		{"a changed vless id", []*common.User{withVlessID(alice, uuid.NewString()), bob}},
		{"a user moved to another inbound", []*common.User{syncTestUser("1.alice", "vless", "hysteria"), bob}},
		{"a removed user", []*common.User{syncTestUser("1.alice", "vless", "hysteria")}},
		{"an added user", []*common.User{syncTestUser("1.alice", "vless", "hysteria"), bob}},
	}
	for _, change := range changes {
		if !fullSyncRestarted(t, h.x, change.name, change.users...) {
			t.Fatalf("a full sync with %s kept the core", change.name)
		}
		if fullSyncRestarted(t, h.x, change.name+" sent again", change.users...) {
			t.Fatalf("a full sync that repeated %s restarted the core", change.name)
		}
	}

	last := changes[len(changes)-1].users
	for _, inbound := range h.x.activeConfig().InboundConfigs {
		if inbound.Tag == "vless" {
			inbound.markUnsettled("1.alice")
		}
	}
	if !fullSyncRestarted(t, h.x, "the same users while a core call is unsettled", last...) {
		t.Fatal("a full sync kept a core that may not hold what the node thinks it holds")
	}
	if fullSyncRestarted(t, h.x, "the same users after the restart settled them", last...) {
		t.Fatal("a full sync restarted the core again after the restart settled every user")
	}
}

func TestAFullSyncThatKeepsTheCoreStillReplacesTheWaitingUsers(t *testing.T) {
	h := newRestartHarness(t, syncTestInbounds)
	alice := syncTestUser("1.alice", "vless")
	carol := withVlessID(syncTestUser("3.carol", "vless"), alice.GetProxies().GetVless().GetId())

	fullSyncRestarted(t, h.x, "a full sync where carol waits for alice's vless id", alice, carol)
	if _, held := localState(h.x)["vless"]["3.carol"]; held {
		t.Fatal("carol took alice's vless id")
	}
	if fullSyncRestarted(t, h.x, "a full sync without carol", alice) {
		t.Fatal("a full sync that only dropped a waiting user restarted the core")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := h.x.SyncUser(ctx, syncTestUser("1.alice")); err != nil {
		t.Fatal(err)
	}
	if _, held := localState(h.x)["vless"]["3.carol"]; held {
		t.Fatal("carol, whom the last full sync dropped, took the vless id alice released")
	}
}

func TestAFullSyncAfterARemovalTheCoreCouldNotRevokeCutsTheRemovedUsersStream(t *testing.T) {
	forEachXrayBinary(t, fullSyncAfterAnUnrevokedRemoval)
}

func fullSyncAfterAnUnrevokedRemoval(t *testing.T, binary string) {
	aliceID, bobID := uuid.New(), uuid.New()
	alice := sessionUser("1.alice", aliceID, sessionTestInbound)
	bob := sessionUser("2.bob", bobID, sessionTestInbound)
	back, inboundPort := startSessionBackend(t, binary, alice, bob)

	stream := openVlessStream(t, inboundPort, bobID, startByteSource(t))
	requireFlowing(t, stream, "before bob is removed")

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := back.SyncUser(ctx, sessionUser("2.bob", bobID)); err != nil {
		t.Fatalf("removing bob: %v", err)
	}
	_, closedByRemoval := receive(stream, time.Second)
	revoked := closedByRemoval != nil

	pid := liveCorePID(back)
	if err := back.SyncUsers(ctx, []*common.User{alice}); err != nil {
		t.Fatalf("a full sync with the users left: %v", err)
	}
	restarted := liveCorePID(back) != pid
	t.Logf("the removal closed bob's stream: %v; the full sync restarted the core: %v", revoked, restarted)
	if revoked && restarted {
		t.Fatal("a full sync that changed no user restarted a core that had already revoked the removed user")
	}
	if !revoked && !restarted {
		t.Fatal("a full sync kept a core that could not revoke the removed user")
	}
	if _, err := receive(stream, 2*time.Second); err == nil {
		t.Fatal("the removed user's stream is still open after the full sync")
	}
}
