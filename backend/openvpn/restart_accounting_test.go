package openvpn

import (
	"context"
	"fmt"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/pasarguard/node/common"
)

func instanceOf(b *Backend, tag string) *instanceProcess {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.instances[tag]
}

func processOf(instance *instanceProcess) int {
	instance.mu.Lock()
	defer instance.mu.Unlock()
	return instance.processPID
}

func waitForReplacedProcess(t *testing.T, b *Backend, tag string, oldPID int) {
	t.Helper()
	instance := instanceOf(b, tag)
	deadline := time.Now().Add(30 * time.Second)
	for {
		if pid := processOf(instance); pid != 0 && pid != oldPID && instance.Started() && instance.managementClient() != nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("instance %s never came back after process %d ended", tag, oldPID)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func killInstanceProcess(t *testing.T, b *Backend, tag string) int {
	t.Helper()
	pid := processOf(instanceOf(b, tag))
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatalf("kill the openvpn process %d: %v", pid, err)
	}
	return pid
}

func TestAnInstanceThatCrashesKeepsBillingItsUsersAndItsNodeTraffic(t *testing.T) {
	clearOpenVPNHandOver(t)
	b := startFakeOpenVPN(t, handoverDir(t), []*common.User{handoverUser(ovAlice, ovPassword, ovTagA)}, ovTagA)

	ctl := dialFakeControl(t, b, ovTagA)
	ctl.connect(t, "1", ovAlice, ovPassword)
	waitForOnline(t, b, ovTagA, ovAlice, 1)
	ctl.byteCount(t, "1", 30000, 70000)
	waitForUserTotals(t, b, ovTagA, ovAlice, 30000, 70000)
	expectOpenVPNRead(t, "before the crash", b, ovTraffic(ovAlice, ovTagA, 30000, 70000), ovTraffic(ovTagA, ovTagA, 30000, 70000))

	ctl.byteCount(t, "1", 34000, 79000)
	waitForUserTotals(t, b, ovTagA, ovAlice, 34000, 79000)
	waitForReplacedProcess(t, b, ovTagA, killInstanceProcess(t, b, ovTagA))

	ctl = dialFakeControl(t, b, ovTagA)
	ctl.connect(t, "1", ovAlice, ovPassword)
	waitForOnline(t, b, ovTagA, ovAlice, 1)
	ctl.byteCount(t, "1", 1000, 2000)
	waitForUserTotals(t, b, ovTagA, ovAlice, 1000, 2000)
	expectOpenVPNRead(t, "after the crash", b, ovTraffic(ovAlice, ovTagA, 5000, 11000), ovTraffic(ovTagA, ovTagA, 5000, 11000))

	ctl.byteCount(t, "1", 5000, 9000)
	waitForUserTotals(t, b, ovTagA, ovAlice, 5000, 9000)
	expectOpenVPNRead(t, "after the new session grew", b, ovTraffic(ovAlice, ovTagA, 4000, 7000), ovTraffic(ovTagA, ovTagA, 4000, 7000))
	expectOpenVPNEmpty(t, "after everything was read", b)
}

func TestARestartedInstanceBillsTheFinalCountersOfItsOpenSessions(t *testing.T) {
	clearOpenVPNHandOver(t)
	users := []*common.User{handoverUser(ovAlice, ovPassword, ovTagA), handoverUser(ovBob, ovPassword, ovTagA)}
	b := startFakeOpenVPN(t, handoverDir(t), users, ovTagA)

	ctl := dialFakeControl(t, b, ovTagA)
	ctl.connect(t, "1", ovAlice, ovPassword)
	ctl.byteCount(t, "1", 300, 1200)
	ctl.disconnectOnTerm(t, "1", 350, 1500)
	ctl.connect(t, "2", ovBob, ovPassword)
	ctl.byteCount(t, "2", 40, 60)
	waitForUserTotals(t, b, ovTagA, ovAlice, 300, 1200)
	waitForUserTotals(t, b, ovTagA, ovBob, 40, 60)
	expectOpenVPNRead(t, "before the restart", b,
		ovMerge(ovTraffic(ovAlice, ovTagA, 300, 1200), ovTraffic(ovBob, ovTagA, 40, 60)),
		ovTraffic(ovTagA, ovTagA, 340, 1260))

	ctl.byteCount(t, "2", 45, 70)
	waitForUserTotals(t, b, ovTagA, ovBob, 45, 70)
	oldPID := processOf(instanceOf(b, ovTagA))
	if err := b.Restart(); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	if pid := processOf(instanceOf(b, ovTagA)); pid == oldPID || pid == 0 {
		t.Fatalf("the instance was not restarted (pid %d, then %d)", oldPID, pid)
	}

	expectOpenVPNRead(t, "after the restart", b,
		ovMerge(ovTraffic(ovAlice, ovTagA, 50, 300), ovTraffic(ovBob, ovTagA, 5, 10)),
		ovTraffic(ovTagA, ovTagA, 55, 310))

	ctl = dialFakeControl(t, b, ovTagA)
	ctl.connect(t, "1", ovAlice, ovPassword)
	ctl.byteCount(t, "1", 7, 11)
	waitForUserTotals(t, b, ovTagA, ovAlice, 7, 11)
	expectOpenVPNRead(t, "after new traffic on the restarted instance", b, ovTraffic(ovAlice, ovTagA, 7, 11), ovTraffic(ovTagA, ovTagA, 7, 11))
	expectOpenVPNEmpty(t, "after everything was read", b)
}

type billedOpenVPN struct {
	mu    sync.Mutex
	bytes map[string]int64
	reads int
}

func (b *billedOpenVPN) add(values map[string]int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for key, value := range values {
		b.bytes[key] += value
	}
	b.reads++
}

func (b *billedOpenVPN) snapshot() (map[string]int64, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make(map[string]int64, len(b.bytes))
	for key, value := range b.bytes {
		out[key] = value
	}
	return out, b.reads
}

func readOpenVPNQuietly(b *Backend, statType common.StatType) (map[string]int64, error) {
	resp, err := b.GetStats(context.Background(), &common.StatRequest{Type: statType, Reset_: true})
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, s := range resp.GetStats() {
		out[s.GetName()+"|"+s.GetLink()+"|"+s.GetType()] += s.GetValue()
	}
	return out, nil
}

func TestInstanceRestartsRacingStatsReadsAndSamplingBillEveryByteOnce(t *testing.T) {
	clearOpenVPNHandOver(t)
	b := startFakeOpenVPN(t, handoverDir(t), []*common.User{handoverUser(ovAlice, ovPassword, ovTagA)}, ovTagA)

	users := &billedOpenVPN{bytes: map[string]int64{}}
	inbounds := &billedOpenVPN{bytes: map[string]int64{}}
	outbounds := &billedOpenVPN{bytes: map[string]int64{}}
	stop := make(chan struct{})
	var readers sync.WaitGroup
	for _, read := range []struct {
		statType common.StatType
		into     *billedOpenVPN
	}{{common.StatType_UsersStat, users}, {common.StatType_Inbounds, inbounds}, {common.StatType_Outbounds, outbounds}} {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				values, err := readOpenVPNQuietly(b, read.statType)
				if err != nil {
					t.Errorf("GetStats(%s): %v", read.statType, err)
					return
				}
				read.into.add(values)
				select {
				case <-stop:
					return
				case <-time.After(time.Millisecond):
				}
			}
		}()
	}
	readers.Add(1)
	go func() {
		defer readers.Done()
		for {
			b.sampleUserStats()
			select {
			case <-stop:
				return
			case <-time.After(3 * time.Millisecond):
			}
		}
	}()

	var fromClient, toClient int64
	const generations = 6
	for generation := range generations {
		ctl := dialFakeControl(t, b, ovTagA)
		ctl.connect(t, "1", ovAlice, ovPassword)
		waitForOnline(t, b, ovTagA, ovAlice, 1)
		var in, out uint64
		for step := 1; step <= 40; step++ {
			in, out = uint64(step*1000+generation), uint64(step*3000+generation)
			ctl.byteCount(t, "1", in, out)
		}
		waitForUserTotals(t, b, ovTagA, ovAlice, in, out)

		oldPID := processOf(instanceOf(b, ovTagA))
		if generation%2 == 0 {
			in, out = in+123, out+456
			ctl.disconnectOnTerm(t, "1", in, out)
			if err := b.Restart(); err != nil {
				t.Fatalf("generation %d: Restart: %v", generation, err)
			}
		} else {
			waitForReplacedProcess(t, b, ovTagA, killInstanceProcess(t, b, ovTagA))
		}
		if pid := processOf(instanceOf(b, ovTagA)); pid == oldPID {
			t.Fatalf("generation %d: the instance kept process %d", generation, pid)
		}
		fromClient += int64(in)
		toClient += int64(out)
	}

	close(stop)
	readers.Wait()
	for _, read := range []struct {
		statType common.StatType
		into     *billedOpenVPN
	}{{common.StatType_UsersStat, users}, {common.StatType_Inbounds, inbounds}, {common.StatType_Outbounds, outbounds}} {
		values, err := readOpenVPNQuietly(b, read.statType)
		if err != nil {
			t.Fatal(err)
		}
		read.into.add(values)
	}

	billedUsers, userReads := users.snapshot()
	billedInbounds, _ := inbounds.snapshot()
	billedOutbounds, _ := outbounds.snapshot()
	expectOpenVPN(t, fmt.Sprintf("users billed by %d racing reads across %d restarts", userReads, generations), billedUsers, ovTraffic(ovAlice, ovTagA, fromClient, toClient))
	expectOpenVPN(t, "inbounds billed across the restarts", billedInbounds, ovTraffic(ovTagA, ovTagA, fromClient, toClient))
	expectOpenVPN(t, "outbounds billed across the restarts", billedOutbounds, ovTraffic(ovTagA, ovTagA, fromClient, toClient))
}

func evSessionBytes(m *ManagementClient, cid string) (ClientStats, bool) {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	stats, ok := m.sessionStats[cid]
	return stats, ok
}

func evByteCount(t *testing.T, h *evHarness, tag, cid string, fromClient, toClient uint64) {
	t.Helper()
	h.servers[tag].send(t, fmt.Sprintf(">BYTECOUNT_CLI:%s,%d,%d", cid, fromClient, toClient))
	want := ClientStats{Uplink: toClient, Downlink: fromClient}
	evEventually(t, fmt.Sprintf("byte count %d/%d of cid %s", fromClient, toClient, cid), func() bool {
		got, ok := evSessionBytes(h.mgmt(tag), cid)
		return ok && got == want
	})
}

func evDisconnect(t *testing.T, h *evHarness, tag, cid string, fromClient, toClient uint64) {
	t.Helper()
	h.servers[tag].send(t, ">CLIENT:DISCONNECT,"+cid,
		fmt.Sprintf(">CLIENT:ENV,bytes_received=%d", fromClient),
		fmt.Sprintf(">CLIENT:ENV,bytes_sent=%d", toClient),
		">CLIENT:ENV,END")
	evEventually(t, "the disconnect of cid "+cid, func() bool {
		_, open := evSessionBytes(h.mgmt(tag), cid)
		return !open && !evSessionKnown(h.mgmt(tag), cid)
	})
}

func evReconnect(t *testing.T, h *evHarness, tag string) {
	t.Helper()
	server := h.servers[tag]
	before := server.handshakeCount()
	server.drop()
	evEventually(t, "the management client reconnected", func() bool {
		return server.handshakeCount() == before+1 && evConnected(h.mgmt(tag))
	})
}

func newBillingEvHarness(t *testing.T) *evHarness {
	t.Helper()
	h := newEvHarness(t, nil, evTagA)
	if err := h.b.SyncUsers(context.Background(), []*common.User{ovpnUser(evAlice, evAlice, evAlicePW, evTagA)}); err != nil {
		t.Fatal(err)
	}
	return h
}

const evMB = 1 << 20

func userBilling(t *testing.T, b *Backend) (func(), map[string]int64) {
	t.Helper()
	billed := map[string]int64{}
	return func() {
		for key, value := range readOpenVPN(t, b, common.StatType_UsersStat, "", true) {
			billed[key] += value
		}
	}, billed
}

func TestAManagementReconnectBillsAnOpenSessionOnce(t *testing.T) {
	h := newBillingEvHarness(t)
	read, billed := userBilling(t, h.b)

	h.login(t, evTagA, "6", evAlice, evAlicePW)
	evByteCount(t, h, evTagA, "6", 100*evMB, 10*evMB)
	evDisconnect(t, h, evTagA, "6", 100*evMB, 10*evMB)
	read()

	h.login(t, evTagA, "7", evAlice, evAlicePW)
	evByteCount(t, h, evTagA, "7", 50*evMB, 5*evMB)
	read()

	evReconnect(t, h, evTagA)
	read()
	evByteCount(t, h, evTagA, "7", 53*evMB, 6*evMB)
	read()
	if got := h.reauth(t, evTagA, "7", "1", evAlice, evAlicePW); got != "auth" {
		t.Fatalf("the REAUTH of the open session got %s", got)
	}
	evByteCount(t, h, evTagA, "7", 56*evMB, 7*evMB)
	read()
	evDisconnect(t, h, evTagA, "7", 60*evMB, 8*evMB)
	read()

	expectOpenVPN(t, "billed across a closed session and a session that outlived a management reconnect and re-authenticated",
		billed, ovTraffic(evAlice, evTagA, 160*evMB, 18*evMB))
	expectOpenVPN(t, "after everything was read", readOpenVPN(t, h.b, common.StatType_UsersStat, "", true), map[string]int64{})
}

func TestASessionThatEndsAfterAManagementReconnectIsBilled(t *testing.T) {
	h := newBillingEvHarness(t)

	h.login(t, evTagA, "7", evAlice, evAlicePW)
	evByteCount(t, h, evTagA, "7", 50*evMB, 5*evMB)
	expectOpenVPN(t, "while the session is open", readOpenVPN(t, h.b, common.StatType_UsersStat, "", true), ovTraffic(evAlice, evTagA, 50*evMB, 5*evMB))

	evReconnect(t, h, evTagA)
	evByteCount(t, h, evTagA, "7", 57*evMB, 6*evMB)
	evDisconnect(t, h, evTagA, "7", 60*evMB, 8*evMB)
	expectOpenVPN(t, "after the session ended without re-authenticating", readOpenVPN(t, h.b, common.StatType_UsersStat, "", true), ovTraffic(evAlice, evTagA, 10*evMB, 3*evMB))
	expectOpenVPN(t, "after everything was read", readOpenVPN(t, h.b, common.StatType_UsersStat, "", true), map[string]int64{})
}

func TestAConnectThatReusesAParkedClientIDIsANewSession(t *testing.T) {
	h := newBillingEvHarness(t)

	h.login(t, evTagA, "7", evAlice, evAlicePW)
	evByteCount(t, h, evTagA, "7", 90000, 9000)
	expectOpenVPN(t, "the first session", readOpenVPN(t, h.b, common.StatType_UsersStat, "", true), ovTraffic(evAlice, evTagA, 90000, 9000))

	evReconnect(t, h, evTagA)
	h.login(t, evTagA, "7", evAlice, evAlicePW)
	evByteCount(t, h, evTagA, "7", 2000, 300)
	expectOpenVPN(t, "the new session on the reused client id", readOpenVPN(t, h.b, common.StatType_UsersStat, "", true), ovTraffic(evAlice, evTagA, 2000, 300))
}

func TestAHandOverAfterAnInstanceRestartCarriesEveryByteOnce(t *testing.T) {
	clearOpenVPNHandOver(t)
	dir := handoverDir(t)
	users := []*common.User{handoverUser(ovAlice, ovPassword, ovTagA)}

	first := startFakeOpenVPN(t, dir, users, ovTagA)
	ctl := dialFakeControl(t, first, ovTagA)
	ctl.connect(t, "1", ovAlice, ovPassword)
	ctl.byteCount(t, "1", 300, 1200)
	ctl.disconnectOnTerm(t, "1", 350, 1500)
	waitForUserTotals(t, first, ovTagA, ovAlice, 300, 1200)
	if err := first.Restart(); err != nil {
		t.Fatalf("Restart: %v", err)
	}

	ctl = dialFakeControl(t, first, ovTagA)
	ctl.connect(t, "1", ovAlice, ovPassword)
	ctl.byteCount(t, "1", 7, 11)
	waitForUserTotals(t, first, ovTagA, ovAlice, 7, 11)
	first.Shutdown()

	second := startFakeOpenVPN(t, dir, users, ovTagA)
	expectOpenVPNRead(t, "first read after the hand-over", second, ovTraffic(ovAlice, ovTagA, 357, 1511), ovTraffic(ovTagA, ovTagA, 357, 1511))
	expectOpenVPNEmpty(t, "second read after the hand-over", second)
}

func TestADrainAfterAManagementReconnectSettlesTheParkedSessionOnce(t *testing.T) {
	h := newBillingEvHarness(t)
	read, billed := userBilling(t, h.b)

	h.login(t, evTagA, "6", evAlice, evAlicePW)
	evByteCount(t, h, evTagA, "6", 100*evMB, 10*evMB)
	evDisconnect(t, h, evTagA, "6", 100*evMB, 10*evMB)
	h.login(t, evTagA, "7", evAlice, evAlicePW)
	evByteCount(t, h, evTagA, "7", 50*evMB, 5*evMB)
	read()

	evReconnect(t, h, evTagA)
	read()
	evByteCount(t, h, evTagA, "7", 53*evMB, 6*evMB)
	mgmt := h.mgmt(evTagA)
	mgmt.beginDrain()
	mgmt.finishDrain(0)
	read()

	expectOpenVPN(t, "billed after the drain settled a session parked by a reconnect", billed, ovTraffic(evAlice, evTagA, 153*evMB, 16*evMB))
	expectOpenVPN(t, "after everything was read", readOpenVPN(t, h.b, common.StatType_UsersStat, "", true), map[string]int64{})
}

func TestTwoManagementReconnectsWithoutAByteCountBetweenThemBillTheSessionOnce(t *testing.T) {
	h := newBillingEvHarness(t)
	read, billed := userBilling(t, h.b)

	h.login(t, evTagA, "7", evAlice, evAlicePW)
	evByteCount(t, h, evTagA, "7", 50*evMB, 5*evMB)
	read()
	evReconnect(t, h, evTagA)
	read()
	evReconnect(t, h, evTagA)
	read()
	evByteCount(t, h, evTagA, "7", 53*evMB, 6*evMB)
	read()
	evDisconnect(t, h, evTagA, "7", 60*evMB, 8*evMB)
	read()

	expectOpenVPN(t, "billed across two back-to-back management reconnects", billed, ovTraffic(evAlice, evTagA, 60*evMB, 8*evMB))
}

func TestTwoManagementReconnectsAroundAReauthBillTheSessionOnce(t *testing.T) {
	h := newBillingEvHarness(t)
	read, billed := userBilling(t, h.b)

	h.login(t, evTagA, "7", evAlice, evAlicePW)
	evByteCount(t, h, evTagA, "7", 50*evMB, 5*evMB)
	read()
	evReconnect(t, h, evTagA)
	read()
	evByteCount(t, h, evTagA, "7", 53*evMB, 6*evMB)
	read()
	if got := h.reauth(t, evTagA, "7", "1", evAlice, evAlicePW); got != "auth" {
		t.Fatalf("the REAUTH of the open session got %s", got)
	}
	evByteCount(t, h, evTagA, "7", 55*evMB, 6*evMB)
	read()
	evReconnect(t, h, evTagA)
	read()
	evByteCount(t, h, evTagA, "7", 58*evMB, 7*evMB)
	read()
	evDisconnect(t, h, evTagA, "7", 60*evMB, 8*evMB)
	read()

	expectOpenVPN(t, "billed across two management reconnects around a REAUTH", billed, ovTraffic(evAlice, evTagA, 60*evMB, 8*evMB))
}

func TestTwoInstanceRestartsWithoutANodeReadBetweenThemCarryEachByteOnce(t *testing.T) {
	clearOpenVPNHandOver(t)
	b := startFakeOpenVPN(t, handoverDir(t), []*common.User{handoverUser(ovAlice, ovPassword, ovTagA)}, ovTagA)

	for generation := range 2 {
		ctl := dialFakeControl(t, b, ovTagA)
		ctl.connect(t, "1", ovAlice, ovPassword)
		ctl.byteCount(t, "1", 100, 1000)
		ctl.disconnectOnTerm(t, "1", 150, 1500)
		waitForUserTotals(t, b, ovTagA, ovAlice, 100, 1000)
		if err := b.Restart(); err != nil {
			t.Fatalf("generation %d: Restart: %v", generation, err)
		}
		b.sampleUserStats()
	}

	expectOpenVPNRead(t, "after two restarts with no node read between them", b, ovTraffic(ovAlice, ovTagA, 300, 3000), ovTraffic(ovTagA, ovTagA, 300, 3000))
	expectOpenVPNEmpty(t, "after everything was read", b)
}
