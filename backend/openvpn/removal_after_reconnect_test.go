package openvpn

import (
	"context"
	"testing"

	"github.com/pasarguard/node/common"
)

func removeAliceAndAwaitKill(t *testing.T, h *evHarness, reconnect bool) {
	t.Helper()
	h.login(t, evTagA, "7", evAlice, evAlicePW)
	evByteCount(t, h, evTagA, "7", 50*evMB, 5*evMB)
	if reconnect {
		evReconnect(t, h, evTagA)
	}

	server := h.servers[evTagA]
	from := server.mark()
	if err := h.b.SyncUser(context.Background(), ovpnUser(evAlice, evAlice, evAlicePW)); err != nil {
		t.Fatalf("removing alice: %v", err)
	}
	if _, killed := server.await(from, evQuiet, evIs("client-kill 7")); !killed {
		t.Fatalf("removing alice sent no client-kill for her open session 7 within %s (commands %v)", evQuiet, server.texts(from))
	}
}

func TestARemovalDisconnectsTheRemovedUsersOpenSession(t *testing.T) {
	removeAliceAndAwaitKill(t, newBillingEvHarness(t), false)
}

func TestARemovalAfterAManagementReconnectDisconnectsTheRemovedUsersOpenSession(t *testing.T) {
	removeAliceAndAwaitKill(t, newBillingEvHarness(t), true)
}

func TestARemovedUsersSessionParkedByAReconnectEndsOnlyAtItsNextReauth(t *testing.T) {
	h := newBillingEvHarness(t)
	h.login(t, evTagA, "7", evAlice, evAlicePW)
	evByteCount(t, h, evTagA, "7", 50*evMB, 5*evMB)
	expectOpenVPN(t, "before the reconnect", readOpenVPN(t, h.b, common.StatType_UsersStat, "", true), ovTraffic(evAlice, evTagA, 50*evMB, 5*evMB))
	evReconnect(t, h, evTagA)
	if err := h.b.SyncUser(context.Background(), ovpnUser(evAlice, evAlice, evAlicePW)); err != nil {
		t.Fatalf("removing alice: %v", err)
	}

	evByteCount(t, h, evTagA, "7", 70*evMB, 9*evMB)
	expectOpenVPN(t, "the removed user's traffic after her removal", readOpenVPN(t, h.b, common.StatType_UsersStat, "", true), ovTraffic(evAlice, evTagA, 20*evMB, 4*evMB))
	if got := h.reauth(t, evTagA, "7", "1", evAlice, evAlicePW); got != "deny" {
		t.Fatalf("the removed user's REAUTH was answered %s", got)
	}
	t.Logf("after the reconnect the removed user's session moved 20 MiB from the client and 4 MiB to it before its REAUTH was denied")
}
