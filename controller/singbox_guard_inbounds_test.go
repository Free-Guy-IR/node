package controller

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	statscmd "github.com/pasarguard/node/backend/singbox/api/proto"
	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/pkg/netutil"
)

func socksConnect(proxyPort int, host string, port int) (net.Conn, error) {
	conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(proxyPort)), 3*time.Second)
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte{5, 1, 0}); err != nil {
		_ = conn.Close()
		return nil, err
	}
	var method [2]byte
	if _, err := io.ReadFull(conn, method[:]); err != nil || method[1] != 0 {
		_ = conn.Close()
		return nil, fmt.Errorf("socks method %v: %v", method, err)
	}
	request := []byte{5, 1, 0, 1}
	request = append(request, net.ParseIP(host).To4()...)
	request = binary.BigEndian.AppendUint16(request, uint16(port))
	if _, err := conn.Write(request); err != nil {
		_ = conn.Close()
		return nil, err
	}
	var head [10]byte
	if _, err := io.ReadFull(conn, head[:]); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if head[1] != 0 {
		_ = conn.Close()
		return nil, fmt.Errorf("socks connect refused with code %d", head[1])
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

func httpConnect(proxyPort int, host string, port int) (net.Conn, error) {
	conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(proxyPort)), 3*time.Second)
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	target := net.JoinHostPort(host, strconv.Itoa(port))
	if _, err := fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target); err != nil {
		_ = conn.Close()
		return nil, err
	}
	reader := bufio.NewReader(conn)
	resp, err := http.ReadResponse(reader, nil)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_ = conn.Close()
		return nil, fmt.Errorf("http connect refused with status %d", resp.StatusCode)
	}
	_ = conn.SetDeadline(time.Time{})
	return &bufferedConn{Conn: conn, reader: reader}, nil
}

type bufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) {
	return c.reader.Read(p)
}

func exchangeThrough(dial func() (net.Conn, error), payload string) string {
	conn, err := dial()
	if err != nil {
		return ""
	}
	defer conn.Close()
	if _, err := io.WriteString(conn, payload); err != nil {
		return ""
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	reply, _ := io.ReadAll(conn)
	return string(reply)
}

func queryStatsThrough(dial func() (net.Conn, error)) (int, error) {
	client, err := grpc.NewClient("passthrough:///stats-through-a-proxy",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return dial() }))
	if err != nil {
		return 0, err
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := statscmd.NewStatsServiceClient(client).QueryStats(ctx, &statscmd.QueryStatsRequest{Patterns: []string{"user>>>"}, Reset_: true})
	if err != nil {
		return 0, err
	}
	return len(resp.GetStat()), nil
}

type proxyInbounds struct {
	vless, mixed, http, direct int
}

func singBoxProxyInboundsRequest(ports proxyInbounds, forwardTo int, users ...*common.User) *common.Backend {
	raw, _ := json.Marshal(map[string]any{
		"log": map[string]any{"level": "warn"},
		"inbounds": []any{
			map[string]any{"type": "vless", "tag": "vless-in", "listen": "127.0.0.1", "listen_port": ports.vless, "users": []any{}},
			map[string]any{"type": "mixed", "tag": "mixed-in", "listen": "127.0.0.1", "listen_port": ports.mixed},
			map[string]any{"type": "http", "tag": "http-in", "listen": "127.0.0.1", "listen_port": ports.http},
			map[string]any{"type": "direct", "tag": "forward-in", "listen": "127.0.0.1", "listen_port": ports.direct, "override_address": "127.0.0.1", "override_port": forwardTo},
		},
		"outbounds": []any{map[string]any{"type": "direct", "tag": "direct"}},
		"route":     map[string]any{"rules": []any{map[string]any{"network": []any{"tcp", "udp"}, "action": "route", "outbound": "direct"}}},
	})
	return &common.Backend{Type: common.BackendType_SING_BOX, Config: string(raw), KeepAlive: 600, Users: users}
}

func startSingBoxWithProxyInbounds(t *testing.T, aliceID uuid.UUID, forwardTo int) (*Controller, proxyInbounds, int, int) {
	t.Helper()
	c := startSingBoxController(t)
	c.mu.RLock()
	statsPort, clashPort := c.apiPort, c.metricPort
	c.mu.RUnlock()
	ports := proxyInbounds{vless: netutil.FindFreePort(), mixed: netutil.FindFreePort(), http: netutil.FindFreePort(), direct: netutil.FindFreePort()}
	replaceBackend(t, c, singBoxProxyInboundsRequest(ports, forwardTo, singBoxReplacementUser("1.alice", aliceID)))
	return c, ports, statsPort, clashPort
}

func TestAnInboundTheNodeDoesNotManageCannotReachTheNodeAPIs(t *testing.T) {
	aliceID := uuid.New()
	v4 := serveReached(t, "tcp4", "127.0.0.1:0")
	c, ports, statsPort, clashPort := startSingBoxWithProxyInbounds(t, aliceID, v4)
	moved := downloadThroughNode(t, replacementTrafficHost(t), ports.vless, aliceID, 8<<20)
	waitForNodeDownlink(t, c, common.StatType_UsersStat, "1.alice", moved)

	get := clashRequest(http.MethodGet, "/", "", "")
	for what, dial := range map[string]func() (net.Conn, error){
		"the clash API through mixed":       func() (net.Conn, error) { return socksConnect(ports.mixed, "127.0.0.1", clashPort) },
		"a loopback listener through mixed": func() (net.Conn, error) { return socksConnect(ports.mixed, "127.0.0.1", v4) },
		"the clash API through http":        func() (net.Conn, error) { return httpConnect(ports.http, "127.0.0.1", clashPort) },
		"a loopback listener through http":  func() (net.Conn, error) { return httpConnect(ports.http, "127.0.0.1", v4) },
	} {
		if reply := exchangeThrough(dial, get); strings.Contains(reply, "HTTP/1.") {
			t.Errorf("a user reached %s: %q", what, reply)
		}
	}
	for what, dial := range map[string]func() (net.Conn, error){
		"mixed": func() (net.Conn, error) { return socksConnect(ports.mixed, "127.0.0.1", statsPort) },
		"http":  func() (net.Conn, error) { return httpConnect(ports.http, "127.0.0.1", statsPort) },
	} {
		if counters, err := queryStatsThrough(dial); err == nil {
			t.Errorf("a user reached the stats API through %s and reset %d user counters", what, counters)
		}
	}
	expectNodeCounters(t, "alice after the attempts", countersOf(mustNodeCounters(t, c, common.StatType_UsersStat, true), "1.alice"), map[string]int64{"1.alice|downlink": moved})
}

func TestADirectInboundStillForwardsToItsLoopbackService(t *testing.T) {
	v4 := serveReached(t, "tcp4", "127.0.0.1:0")
	_, ports, _, _ := startSingBoxWithProxyInbounds(t, uuid.New(), v4)
	reply := exchangeThrough(func() (net.Conn, error) {
		return net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(ports.direct)), 3*time.Second)
	}, clashRequest(http.MethodGet, "/", "", ""))
	if !strings.HasSuffix(reply, "reached") {
		t.Fatalf("the direct inbound that forwards to 127.0.0.1:%d did not reach it: %q", v4, reply)
	}
}
