package xray

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/config"
	"github.com/pasarguard/node/pkg/netutil"
)

func startSessionBackendOnPort(t *testing.T, binary string, inboundPort int, users ...*common.User) *Xray {
	t.Helper()
	xrayConfig, err := NewConfig(fmt.Sprintf(sessionTestConfig, inboundPort, directOutboundJSON(t)), nil)
	if err != nil {
		t.Fatal(err)
	}
	back, err := New(context.Background(), xrayConfig, users, netutil.FindFreePort(), netutil.FindFreePort(), &config.Config{
		XrayExecutablePath:  binary,
		XrayAssetsPath:      assetsPath,
		GeneratedConfigPath: t.TempDir(),
		LogBufferSize:       1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(back.Shutdown)
	return back
}

func TestANewBackendThatReplacesTheOldOneKeepsItsUnreadTraffic(t *testing.T) {
	forEachXrayBinary(t, func(t *testing.T, binary string) {
		aliceID := uuid.New()
		alice := sessionUser("1.alice", aliceID, sessionTestInbound)
		inboundPort := netutil.FindFreePort()
		old := startSessionBackendOnPort(t, binary, inboundPort, alice)

		moved := downloadToEnd(t, inboundPort, aliceID, 40<<20)
		waitForCounters(t, old, common.StatType_UsersStat, []string{"1.alice"}, downlink("1.alice", moved))
		waitForCounters(t, old, common.StatType_Outbounds, []string{"direct"}, downlink("direct", moved))

		started := time.Now()
		old.Shutdown()
		carried := old.TakeUnreadCounters()
		if again := old.TakeUnreadCounters(); len(again) != 0 {
			t.Fatalf("the old backend still holds %v after it handed its counters over", again)
		}
		replacement := startSessionBackendOnPort(t, binary, inboundPort, alice)
		replacement.AdoptUnreadCounters(carried)
		t.Logf("the old backend shut down and the new one answered in %s", time.Since(started).Round(time.Millisecond))

		users := onlyNames(mustReadCounters(t, replacement, common.StatType_UsersStat, true), "1.alice")
		outbounds := onlyNames(mustReadCounters(t, replacement, common.StatType_Outbounds, true), "direct")
		t.Logf("unread before the replacement: 1.alice %d bytes, direct %d bytes; read from the new backend: users %s, outbounds %s",
			moved, moved, describeCounters(users), describeCounters(outbounds))
		expectCounters(t, "the users read from the backend that replaced the old one", users, downlink("1.alice", moved))
		expectCounters(t, "the outbounds read from the backend that replaced the old one", outbounds, downlink("direct", moved))
		expectCounters(t, "the users read again", onlyNames(mustReadCounters(t, replacement, common.StatType_UsersStat, true), "1.alice"), map[string]int64{})
	})
}
