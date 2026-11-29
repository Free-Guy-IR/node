package controller

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/config"
	"github.com/pasarguard/node/pkg/netutil"
)

func singBoxForReplacement(t *testing.T) string {
	t.Helper()
	for _, candidate := range []string{os.Getenv("SINGBOX_EXECUTABLE_PATH"), os.Getenv("SINGBOX_SMOKE_BINARY"), "/usr/local/bin/sing-box"} {
		if candidate == "" {
			continue
		}
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	t.Skip("no sing-box binary: set SINGBOX_EXECUTABLE_PATH")
	return ""
}

func singBoxReplacementRequest(inboundPort int, users ...*common.User) *common.Backend {
	return &common.Backend{
		Type: common.BackendType_SING_BOX,
		Config: fmt.Sprintf(`{"log": {"level": "warn"}, "inbounds": [{"type": "vless", "tag": "vless-in", "listen": "127.0.0.1", "listen_port": %d, "users": []}], "outbounds": [{"type": "direct"}]}`,
			inboundPort),
		KeepAlive: 600,
		Users:     users,
	}
}

func singBoxReplacementUser(email string, id uuid.UUID) *common.User {
	return &common.User{Email: email, Inbounds: []string{"vless-in"}, Proxies: &common.Proxy{Vless: &common.Vless{Id: id.String()}}}
}

func startSingBoxController(t *testing.T) *Controller {
	t.Helper()
	binary := singBoxForReplacement(t)
	cfg := config.NewTestConfig(t.TempDir(), uuid.New())
	cfg.SingBoxExecutablePath = binary
	c := New(cfg)
	t.Cleanup(c.Close)
	return c
}

func singBoxUptime(t *testing.T, c *Controller) uint32 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stats, err := c.Backend().GetSysStats(ctx)
	if err != nil {
		t.Fatalf("GetSysStats: %v", err)
	}
	return stats.GetUptime()
}

func TestReplacingASingBoxBackendCarriesItsUnreadTrafficToTheNextOne(t *testing.T) {
	c := startSingBoxController(t)
	aliceID := uuid.New()
	inboundPort := netutil.FindFreePort()
	request := singBoxReplacementRequest(inboundPort, singBoxReplacementUser("1.alice", aliceID))
	replaceBackend(t, c, request)

	moved := downloadThroughNode(t, replacementTrafficHost(t), inboundPort, aliceID, 24<<20)
	waitForNodeDownlink(t, c, common.StatType_UsersStat, "1.alice", moved)

	replaceBackend(t, c, request)
	expectNodeCounters(t, "users after the replacement", countersOf(mustNodeCounters(t, c, common.StatType_UsersStat, true), "1.alice"), map[string]int64{"1.alice|downlink": moved})
	expectNodeCounters(t, "outbounds after the replacement", countersOf(mustNodeCounters(t, c, common.StatType_Outbounds, true), "vless-in"), map[string]int64{"vless-in|downlink": moved})
	expectNodeCounters(t, "inbounds after the replacement", countersOf(mustNodeCounters(t, c, common.StatType_Inbounds, true), "vless-in"), map[string]int64{"vless-in|downlink": moved})
	expectNodeCounters(t, "users read again", countersOf(mustNodeCounters(t, c, common.StatType_UsersStat, true), "1.alice"), map[string]int64{})
	expectNodeCounters(t, "inbounds read again", countersOf(mustNodeCounters(t, c, common.StatType_Inbounds, true), "vless-in"), map[string]int64{})

	after := downloadThroughNode(t, replacementTrafficHost(t), inboundPort, aliceID, 8<<20)
	waitForNodeDownlink(t, c, common.StatType_UsersStat, "1.alice", after)
	expectNodeCounters(t, "users after traffic on the new backend", countersOf(mustNodeCounters(t, c, common.StatType_UsersStat, true), "1.alice"), map[string]int64{"1.alice|downlink": after})
}

func TestResetReadsRacingSingBoxReplacementsBillEveryByteOnce(t *testing.T) {
	c := startSingBoxController(t)
	aliceID := uuid.New()
	inboundPort := netutil.FindFreePort()
	request := singBoxReplacementRequest(inboundPort, singBoxReplacementUser("1.alice", aliceID))
	replaceBackend(t, c, request)

	moved := billEveryByteOnceAcrossRacingReplacements(t, c, racingReplacements{
		request:  request,
		user:     "1.alice",
		outbound: "vless-in",
		download: func(t *testing.T, size int) int64 {
			return downloadThroughNode(t, replacementTrafficHost(t), inboundPort, aliceID, size)
		},
	})
	expectNodeCounters(t, "inbounds, never read while the replacements raced", countersOf(mustNodeCounters(t, c, common.StatType_Inbounds, true), "vless-in"), map[string]int64{"vless-in|downlink": moved})
}

func TestASingBoxBackendWhoseNextPortIsTakenStartsAndHotReloadsUsers(t *testing.T) {
	c := startSingBoxController(t)
	c.mu.RLock()
	next := c.apiPort + 1
	c.mu.RUnlock()
	held, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(next)))
	switch {
	case err == nil:
		defer held.Close()
	case errors.Is(err, syscall.EADDRINUSE):
		t.Logf("port %d next to the stats API port is already taken", next)
	default:
		t.Fatalf("taking port %d next to the stats API port: %v", next, err)
	}

	aliceID, carolID := uuid.New(), uuid.New()
	alice := singBoxReplacementUser("1.alice", aliceID)
	inboundPort := netutil.FindFreePort()
	replaceBackend(t, c, singBoxReplacementRequest(inboundPort, alice))

	waitUntilTrue(t, "the sing-box core has been up for two seconds", func() bool { return singBoxUptime(t, c) >= 2 })
	before := singBoxUptime(t, c)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := c.SyncUsersAll(ctx, []*common.User{alice, singBoxReplacementUser("3.carol", carolID)}); err != nil {
		t.Fatalf("a full sync that adds carol: %v", err)
	}
	if after := singBoxUptime(t, c); after < before {
		t.Fatalf("the full sync that adds carol restarted sing-box (uptime %d s, then %d s) instead of reloading its users", before, after)
	}
	moved := downloadThroughNode(t, replacementTrafficHost(t), inboundPort, carolID, 4<<20)
	waitForNodeDownlink(t, c, common.StatType_UsersStat, "3.carol", moved)
}

func TestASingBoxExtraKeepsItsUnreadTrafficAcrossADetachAndAPrimaryReplacement(t *testing.T) {
	singBox := singBoxForReplacement(t)
	var xray string
	for _, binary := range xrayBinariesForReplacement(t) {
		xray = binary
		break
	}
	dir := t.TempDir()
	cfg := config.NewTestConfig(dir, uuid.New())
	cfg.XrayExecutablePath = xray
	cfg.XrayAssetsPath = dir
	cfg.SingBoxExecutablePath = singBox
	c := New(cfg)
	t.Cleanup(c.Close)

	primary := replacementRequest(t, "127.0.0.1", netutil.FindFreePort())
	replaceBackend(t, c, primary)
	aliceID := uuid.New()
	extraPort := netutil.FindFreePort()
	extra := singBoxReplacementRequest(extraPort, singBoxReplacementUser("1.alice", aliceID))
	attach := func(when string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if err := c.AttachBackend(ctx, extra); err != nil {
			t.Fatalf("AttachBackend %s: %v", when, err)
		}
	}
	attach("at the start")

	first := downloadThroughNode(t, replacementTrafficHost(t), extraPort, aliceID, 16<<20)
	waitForNodeDownlink(t, c, common.StatType_UsersStat, "1.alice", first)
	if err := c.DetachBackend(common.BackendType_SING_BOX); err != nil {
		t.Fatalf("DetachBackend: %v", err)
	}
	attach("after the detach")
	expectNodeCounters(t, "users after the extra was detached and attached again", countersOf(mustNodeCounters(t, c, common.StatType_UsersStat, true), "1.alice"), map[string]int64{"1.alice|downlink": first})

	second := downloadThroughNode(t, replacementTrafficHost(t), extraPort, aliceID, 8<<20)
	waitForNodeDownlink(t, c, common.StatType_UsersStat, "1.alice", second)
	replaceBackend(t, c, primary)
	attach("after the primary was replaced")
	expectNodeCounters(t, "users after the primary was replaced and the extra attached again", countersOf(mustNodeCounters(t, c, common.StatType_UsersStat, true), "1.alice"), map[string]int64{"1.alice|downlink": second})
	expectNodeCounters(t, "inbounds of the extra, never read before", countersOf(mustNodeCounters(t, c, common.StatType_Inbounds, true), "vless-in"), map[string]int64{"vless-in|downlink": first + second})
}
