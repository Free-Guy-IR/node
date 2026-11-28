package openvpn

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"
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

func TestARemovedUsersSessionParkedByAReconnectIsKilledAndBilledOnce(t *testing.T) {
	h := newBillingEvHarness(t)
	read, billed := userBilling(t, h.b)
	h.login(t, evTagA, "7", evAlice, evAlicePW)
	evByteCount(t, h, evTagA, "7", 50*evMB, 5*evMB)
	read()
	evReconnect(t, h, evTagA)
	evByteCount(t, h, evTagA, "7", 53*evMB, 6*evMB)

	server := h.servers[evTagA]
	from := server.mark()
	if err := h.b.SyncUser(context.Background(), ovpnUser(evAlice, evAlice, evAlicePW)); err != nil {
		t.Fatalf("removing alice: %v", err)
	}
	if _, killed := server.await(from, evWait, evIs("client-kill 7")); !killed {
		t.Fatalf("removing alice sent no client-kill for her parked session 7 (commands %v)", server.texts(from))
	}
	evEventually(t, "the killed session ended", func() bool {
		_, open := evSessionBytes(h.mgmt(evTagA), "7")
		return !open
	})
	read()
	expectOpenVPN(t, "billed for the parked session the removal killed", billed, ovTraffic(evAlice, evTagA, 53*evMB, 6*evMB))
}

func parkedCID(m *ManagementClient, cid string) bool {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	_, parked := m.parked[cid]
	return parked
}

func TestAParkedSessionWhoseKillIsRefusedIsSettledAndForgotten(t *testing.T) {
	h := newBillingEvHarness(t)
	read, billed := userBilling(t, h.b)
	h.login(t, evTagA, "7", evAlice, evAlicePW)
	evByteCount(t, h, evTagA, "7", 50*evMB, 5*evMB)
	read()
	evReconnect(t, h, evTagA)
	evByteCount(t, h, evTagA, "7", 53*evMB, 6*evMB)

	server := h.servers[evTagA]
	server.failNextKill("error")
	from := server.mark()
	if err := h.b.SyncUser(context.Background(), ovpnUser(evAlice, evAlice, evAlicePW)); err != nil {
		t.Fatalf("removing alice: %v", err)
	}
	if _, asked := server.await(from, evWait, evIs("client-kill 7")); !asked {
		t.Fatalf("removing alice sent no client-kill for her parked session 7 (commands %v)", server.texts(from))
	}
	mgmt := h.mgmt(evTagA)
	evEventually(t, "the refused parked session was forgotten", func() bool { return !parkedCID(mgmt, "7") })
	read()
	expectOpenVPN(t, "billed for the parked session the server no longer knows", billed, ovTraffic(evAlice, evTagA, 53*evMB, 6*evMB))

	again := server.mark()
	h.b.instances[evTagA].enforceAuthorized()
	time.Sleep(evQuiet)
	if n := server.count(again, evIs("client-kill 7")); n != 0 {
		t.Fatalf("a parked session the server refused to kill was asked to be killed %d more times", n)
	}
}

func TestRemovalsRacingManagementReconnectsAlwaysKillTheRemovedSession(t *testing.T) {
	h := newBillingEvHarness(t)
	server := h.servers[evTagA]
	ctx := context.Background()
	for round := range 12 {
		cid := strconv.Itoa(100 + round)
		h.login(t, evTagA, cid, evAlice, evAlicePW)
		evByteCount(t, h, evTagA, cid, uint64(round+1)*evMB, evMB)
		from := server.mark()
		handshakes := server.handshakeCount()

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			if round%2 == 0 {
				time.Sleep(time.Duration(round) * time.Millisecond)
			}
			server.drop()
		}()
		go func() {
			defer wg.Done()
			if round%2 == 1 {
				time.Sleep(time.Duration(round) * time.Millisecond)
			}
			if err := h.b.SyncUser(ctx, ovpnUser(evAlice, evAlice, evAlicePW)); err != nil {
				t.Errorf("round %d: removing alice: %v", round, err)
			}
		}()
		wg.Wait()

		if _, killed := server.await(from, evWait, evIs("client-kill "+cid)); !killed {
			t.Fatalf("round %d: the removal raced a management reconnect and session %s was never killed (commands %v)", round, cid, server.texts(from))
		}
		evEventually(t, "the management client reconnected", func() bool {
			return server.handshakeCount() > handshakes && evConnected(h.mgmt(evTagA))
		})
		if err := h.b.SyncUser(ctx, ovpnUser(evAlice, evAlice, evAlicePW, evTagA)); err != nil {
			t.Fatalf("round %d: re-adding alice: %v", round, err)
		}
	}
}
