package controller

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/config"
	"github.com/pasarguard/node/pkg/netutil"
)

func xrayBinariesForReplacement(t *testing.T) map[string]string {
	t.Helper()
	binaries := map[string]string{}
	installed := os.Getenv("XRAY_EXECUTABLE_PATH")
	if installed == "" {
		installed = "/usr/local/bin/xray"
	}
	if _, err := os.Stat(installed); err == nil {
		binaries["installed"] = installed
	}
	if stock := os.Getenv("XRAY_STOCK_EXECUTABLE_PATH"); stock != "" {
		binaries["stock"] = stock
	}
	if len(binaries) == 0 {
		t.Skip("no xray binary found")
	}
	return binaries
}

func replacementTrafficHost(t *testing.T) string {
	t.Helper()
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	var candidates []string
	for _, addr := range addrs {
		if ipNet, ok := addr.(*net.IPNet); ok {
			if ip := ipNet.IP.To4(); ip != nil && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !ip.IsUnspecified() {
				candidates = append(candidates, ip.String())
			}
		}
	}
	sort.Strings(candidates)
	for _, host := range candidates {
		listener, err := net.Listen("tcp4", net.JoinHostPort(host, "0"))
		if err != nil {
			continue
		}
		conn, err := net.DialTimeout("tcp4", listener.Addr().String(), time.Second)
		_ = listener.Close()
		if err == nil {
			_ = conn.Close()
			return host
		}
	}
	t.Skip("this host has no reachable non-loopback IPv4 address for user traffic targets")
	return ""
}

func replacementRequest(t *testing.T, host string, inboundPort int, users ...*common.User) *common.Backend {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"log":    map[string]any{"loglevel": "warning"},
		"policy": map[string]any{"system": map[string]any{"statsInboundUplink": true, "statsInboundDownlink": true}},
		"inbounds": []any{map[string]any{
			"tag": "vless", "listen": "127.0.0.1", "port": inboundPort, "protocol": "vless",
			"settings": map[string]any{"clients": []any{}, "decryption": "none"},
		}},
		"outbounds": []any{map[string]any{
			"tag": "direct", "protocol": "freedom",
			"settings": map[string]any{"finalRules": []any{map[string]any{"action": "allow", "ip": []any{host + "/32"}}}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &common.Backend{Type: common.BackendType_XRAY, Config: string(raw), KeepAlive: 600, Users: users}
}

func replacementUser(email string, id uuid.UUID) *common.User {
	return &common.User{Email: email, Inbounds: []string{"vless"}, Proxies: &common.Proxy{Vless: &common.Vless{Id: id.String()}}}
}

func downloadThroughNode(t *testing.T, host string, inboundPort int, id uuid.UUID, size int) int64 {
	t.Helper()
	listener, err := net.Listen("tcp4", net.JoinHostPort(host, "0"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		chunk := make([]byte, 32*1024)
		for left := size; left > 0; {
			n, err := conn.Write(chunk[:min(left, len(chunk))])
			left -= n
			if err != nil {
				return
			}
		}
	}()
	target := listener.Addr().(*net.TCPAddr)
	conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(inboundPort)), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	request := []byte{0}
	request = append(request, id[:]...)
	request = append(request, 0, 1)
	request = binary.BigEndian.AppendUint16(request, uint16(target.Port))
	request = append(request, 1)
	request = append(request, target.IP.To4()...)
	if _, err := conn.Write(request); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	received, err := io.Copy(io.Discard, conn)
	if err != nil || received < int64(size) {
		t.Fatalf("a %d byte download through the node received %d bytes (err %v)", size, received, err)
	}
	return int64(size)
}

func nodeCounters(ctx context.Context, c *Controller, statType common.StatType, reset bool) (map[string]int64, error) {
	resp, err := c.StatsAll(ctx, &common.StatRequest{Type: statType, Reset_: reset})
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, stat := range resp.GetStats() {
		if stat.GetValue() != 0 {
			out[stat.GetName()+"|"+stat.GetType()] += stat.GetValue()
		}
	}
	return out, nil
}

func mustNodeCounters(t *testing.T, c *Controller, statType common.StatType, reset bool) map[string]int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := nodeCounters(ctx, c, statType, reset)
	if err != nil {
		t.Fatalf("StatsAll(%s, reset=%v): %v", statType, reset, err)
	}
	return out
}

func countersOf(counters map[string]int64, name string) map[string]int64 {
	out := map[string]int64{}
	for key, value := range counters {
		if strings.HasPrefix(key, name+"|") {
			out[key] = value
		}
	}
	return out
}

func describeNodeCounters(counters map[string]int64) string {
	keys := make([]string, 0, len(counters))
	for key := range counters {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", key, counters[key]))
	}
	return "{" + strings.Join(parts, " ") + "}"
}

func expectNodeCounters(t *testing.T, what string, got, want map[string]int64) {
	t.Helper()
	if describeNodeCounters(got) != describeNodeCounters(want) {
		t.Fatalf("%s: got %s, want %s", what, describeNodeCounters(got), describeNodeCounters(want))
	}
}

func waitForNodeDownlink(t *testing.T, c *Controller, statType common.StatType, name string, want int64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got := countersOf(mustNodeCounters(t, c, statType, false), name)[name+"|downlink"]
		if got >= want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the node never counted %d downlink bytes for %s, it holds %d", want, name, got)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func startReplacementController(t *testing.T, binary string) *Controller {
	t.Helper()
	dir := t.TempDir()
	cfg := config.NewTestConfig(dir, uuid.New())
	cfg.XrayExecutablePath = binary
	cfg.XrayAssetsPath = dir
	c := New(cfg)
	t.Cleanup(c.Close)
	return c
}

func replaceBackend(t *testing.T, c *Controller, request *common.Backend) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := c.ReplaceBackend(ctx, request); err != nil {
		t.Fatalf("ReplaceBackend: %v", err)
	}
}

func TestReplacingAnXrayBackendCarriesItsUnreadTrafficToTheNextOne(t *testing.T) {
	for name, binary := range xrayBinariesForReplacement(t) {
		t.Run(name, func(t *testing.T) {
			host := replacementTrafficHost(t)
			aliceID := uuid.New()
			inboundPort := netutil.FindFreePort()
			request := replacementRequest(t, host, inboundPort, replacementUser("1.alice", aliceID))
			c := startReplacementController(t, binary)
			replaceBackend(t, c, request)

			moved := downloadThroughNode(t, host, inboundPort, aliceID, 40<<20)
			waitForNodeDownlink(t, c, common.StatType_UsersStat, "1.alice", moved)
			waitForNodeDownlink(t, c, common.StatType_Outbounds, "direct", moved)
			inbound := countersOf(mustNodeCounters(t, c, common.StatType_Inbounds, false), "vless")
			if inbound["vless|downlink"] == 0 {
				t.Fatalf("the vless inbound counted no traffic: %s", describeNodeCounters(inbound))
			}

			replaceBackend(t, c, request)
			expectNodeCounters(t, "users after the replacement", countersOf(mustNodeCounters(t, c, common.StatType_UsersStat, true), "1.alice"), map[string]int64{"1.alice|downlink": moved})
			expectNodeCounters(t, "outbounds after the replacement", countersOf(mustNodeCounters(t, c, common.StatType_Outbounds, true), "direct"), map[string]int64{"direct|downlink": moved})
			expectNodeCounters(t, "inbounds after the replacement", countersOf(mustNodeCounters(t, c, common.StatType_Inbounds, true), "vless"), inbound)
			expectNodeCounters(t, "users read again", countersOf(mustNodeCounters(t, c, common.StatType_UsersStat, true), "1.alice"), map[string]int64{})

			after := downloadThroughNode(t, host, inboundPort, aliceID, 8<<20)
			waitForNodeDownlink(t, c, common.StatType_UsersStat, "1.alice", after)
			expectNodeCounters(t, "users after traffic on the new backend", countersOf(mustNodeCounters(t, c, common.StatType_UsersStat, true), "1.alice"), map[string]int64{"1.alice|downlink": after})
		})
	}
}

func waitUntilTrue(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting until %s", what)
		}
		time.Sleep(50 * time.Microsecond)
	}
}

type racingReplacements struct {
	request  *common.Backend
	user     string
	outbound string
	download func(t *testing.T, size int) int64
}

func billEveryByteOnceAcrossRacingReplacements(t *testing.T, c *Controller, race racingReplacements) int64 {
	t.Helper()
	orders := []string{"reads drain the core first", "reads and replacement start together", "replacement unpublishes the old backend first"}
	userKey, outboundKey := race.user+"|downlink", race.outbound+"|downlink"
	var moved int64
	for round, order := range append(orders, orders...) {
		size := race.download(t, (4+round*2)<<20)
		moved += size

		var mu sync.Mutex
		billed := map[string]int64{}
		reads := 0
		bill := func(values map[string]int64) {
			mu.Lock()
			defer mu.Unlock()
			for key, value := range values {
				billed[key] += value
			}
			reads++
		}
		billedSoFar := func(key string) int64 {
			mu.Lock()
			defer mu.Unlock()
			return billed[key]
		}

		stop := make(chan struct{})
		var readers sync.WaitGroup
		startReaders := func() {
			for _, statType := range []common.StatType{common.StatType_UsersStat, common.StatType_UsersStat, common.StatType_UsersStat, common.StatType_Outbounds, common.StatType_Outbounds} {
				readers.Add(1)
				go func() {
					defer readers.Done()
					for {
						select {
						case <-stop:
							return
						default:
						}
						ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
						values, err := nodeCounters(ctx, c, statType, true)
						cancel()
						if err == nil {
							bill(values)
						}
						time.Sleep(300 * time.Microsecond)
					}
				}()
			}
		}
		replaced := make(chan error, 1)
		startReplacement := func() {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
				defer cancel()
				replaced <- c.ReplaceBackend(ctx, race.request)
			}()
		}

		var billedBeforeReplacement int64
		switch round % len(orders) {
		case 0:
			startReaders()
			waitUntilTrue(t, "the racing reads drained the old core", func() bool {
				return billedSoFar(userKey) == size && billedSoFar(outboundKey) == size
			})
			billedBeforeReplacement = billedSoFar(userKey)
			startReplacement()
		case 1:
			startReplacement()
			startReaders()
		case 2:
			startReplacement()
			waitUntilTrue(t, "the replacement unpublished the old backend", func() bool { return c.Backend() == nil })
			startReaders()
		}
		if err := <-replaced; err != nil {
			t.Fatalf("ReplaceBackend in round %d: %v", round, err)
		}
		time.Sleep(100 * time.Millisecond)
		close(stop)
		readers.Wait()
		bill(mustNodeCounters(t, c, common.StatType_UsersStat, true))
		bill(mustNodeCounters(t, c, common.StatType_Outbounds, true))

		mu.Lock()
		thisRound := map[string]int64{}
		for key, value := range billed {
			thisRound[key] = value
		}
		total := reads
		mu.Unlock()
		t.Logf("%s: %d reset reads billed %d user bytes, %d of them before the replacement began", order, total, thisRound[userKey], billedBeforeReplacement)
		expectNodeCounters(t, order+": users billed", countersOf(thisRound, race.user), map[string]int64{userKey: size})
		expectNodeCounters(t, order+": outbounds billed", countersOf(thisRound, race.outbound), map[string]int64{outboundKey: size})
	}
	return moved
}

func TestResetReadsRacingBackendReplacementsBillEveryByteOnce(t *testing.T) {
	for name, binary := range xrayBinariesForReplacement(t) {
		t.Run(name, func(t *testing.T) {
			host := replacementTrafficHost(t)
			aliceID := uuid.New()
			inboundPort := netutil.FindFreePort()
			request := replacementRequest(t, host, inboundPort, replacementUser("1.alice", aliceID))
			c := startReplacementController(t, binary)
			replaceBackend(t, c, request)

			billEveryByteOnceAcrossRacingReplacements(t, c, racingReplacements{
				request:  request,
				user:     "1.alice",
				outbound: "direct",
				download: func(t *testing.T, size int) int64 {
					return downloadThroughNode(t, host, inboundPort, aliceID, size)
				},
			})
		})
	}
}
