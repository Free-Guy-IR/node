package controller

import (
	"bufio"
	"context"
	"encoding/binary"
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

type vlessTarget struct {
	kind    byte
	address []byte
	port    int
}

func ipTarget(ip string, port int) vlessTarget {
	parsed := net.ParseIP(ip)
	if v4 := parsed.To4(); v4 != nil && !strings.Contains(ip, ":") {
		return vlessTarget{kind: 1, address: v4, port: port}
	}
	return vlessTarget{kind: 3, address: parsed.To16(), port: port}
}

func domainTarget(name string, port int) vlessTarget {
	return vlessTarget{kind: 2, address: append([]byte{byte(len(name))}, name...), port: port}
}

type vlessConn struct {
	net.Conn
	reader *bufio.Reader
	header bool
}

func (c *vlessConn) Read(p []byte) (int, error) {
	if !c.header {
		var head [2]byte
		if _, err := io.ReadFull(c.reader, head[:]); err != nil {
			return 0, err
		}
		if _, err := c.reader.Discard(int(head[1])); err != nil {
			return 0, err
		}
		c.header = true
	}
	return c.reader.Read(p)
}

func dialThroughVLESS(inboundPort int, id uuid.UUID, target vlessTarget) (net.Conn, error) {
	conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(inboundPort)), 3*time.Second)
	if err != nil {
		return nil, err
	}
	request := []byte{0}
	request = append(request, id[:]...)
	request = append(request, 0, 1)
	request = binary.BigEndian.AppendUint16(request, uint16(target.port))
	request = append(request, target.kind)
	request = append(request, target.address...)
	if _, err := conn.Write(request); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &vlessConn{Conn: conn, reader: bufio.NewReader(conn)}, nil
}

func throughVLESS(t *testing.T, inboundPort int, id uuid.UUID, target vlessTarget, payload string) string {
	t.Helper()
	conn, err := dialThroughVLESS(inboundPort, id, target)
	if err != nil {
		t.Fatalf("dialing the VLESS inbound: %v", err)
	}
	defer conn.Close()
	if _, err := io.WriteString(conn, payload); err != nil {
		return ""
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	reply, _ := io.ReadAll(conn)
	return string(reply)
}

func queryStatsThroughVLESS(inboundPort int, id uuid.UUID, statsPort int) (int, error) {
	client, err := grpc.NewClient("passthrough:///stats-through-vless",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return dialThroughVLESS(inboundPort, id, ipTarget("127.0.0.1", statsPort))
		}))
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

func serveReached(t *testing.T, network, address string) int {
	t.Helper()
	listener, err := net.Listen(network, address)
	if err != nil {
		t.Logf("no %s listener on %s: %v", network, address, err)
		return 0
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "reached") })}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	return listener.Addr().(*net.TCPAddr).Port
}

func singBoxGuardRequest(inboundPort int, users ...*common.User) *common.Backend {
	return &common.Backend{
		Type: common.BackendType_SING_BOX,
		Config: fmt.Sprintf(`{"log": {"level": "warn"}, "inbounds": [{"type": "vless", "tag": "vless-in", "listen": "127.0.0.1", "listen_port": %d, "users": []}], "outbounds": [{"type": "direct", "tag": "direct"}], "route": {"rules": [{"network": ["tcp", "udp"], "action": "route", "outbound": "direct"}]}}`,
			inboundPort),
		KeepAlive: 600,
		Users:     users,
	}
}

func startGuardedSingBox(t *testing.T, aliceID uuid.UUID) (*Controller, int, int, int) {
	t.Helper()
	c := startSingBoxController(t)
	c.mu.RLock()
	statsPort, clashPort := c.apiPort, c.metricPort
	c.mu.RUnlock()
	inboundPort := netutil.FindFreePort()
	replaceBackend(t, c, singBoxGuardRequest(inboundPort, singBoxReplacementUser("1.alice", aliceID)))
	return c, inboundPort, statsPort, clashPort
}

func clashRequest(method, path, body, authorization string) string {
	return fmt.Sprintf("%s %s HTTP/1.0\r\nHost: 127.0.0.1\r\nContent-Type: application/json\r\n%sContent-Length: %d\r\n\r\n%s",
		method, path, authorization, len(body), body)
}

func TestASingBoxUserCannotReachTheNodeAPIsThroughTheProxy(t *testing.T) {
	aliceID := uuid.New()
	c, inboundPort, statsPort, clashPort := startGuardedSingBox(t, aliceID)
	moved := downloadThroughNode(t, replacementTrafficHost(t), inboundPort, aliceID, 8<<20)
	waitForNodeDownlink(t, c, common.StatType_UsersStat, "1.alice", moved)

	v4 := serveReached(t, "tcp4", "127.0.0.1:0")
	v6 := serveReached(t, "tcp6", "[::1]:0")
	get := clashRequest(http.MethodGet, "/", "", "")
	attempts := []struct {
		what   string
		target vlessTarget
	}{
		{"the clash API at 127.0.0.1", ipTarget("127.0.0.1", clashPort)},
		{"the clash API at localhost", domainTarget("localhost", clashPort)},
		{"a loopback listener at 127.0.0.1", ipTarget("127.0.0.1", v4)},
		{"a loopback listener at 0.0.0.0", ipTarget("0.0.0.0", v4)},
		{"a loopback listener at ::ffff:127.0.0.1", ipTarget("::ffff:127.0.0.1", v4)},
	}
	if v6 != 0 {
		attempts = append(attempts, struct {
			what   string
			target vlessTarget
		}{"a loopback listener at ::1", ipTarget("::1", v6)})
	}
	for _, attempt := range attempts {
		if reply := throughVLESS(t, inboundPort, aliceID, attempt.target, get); reply != "" {
			t.Errorf("a user reached %s through the proxy: %q", attempt.what, reply)
		}
	}
	if counters, err := queryStatsThroughVLESS(inboundPort, aliceID, statsPort); err == nil {
		t.Errorf("a user reached the stats API through the proxy and reset %d user counters", counters)
	}
	put := clashRequest(http.MethodPut, "/inbounds/vless-in/users", `{"type":"vless","users":[]}`, "")
	if reply := throughVLESS(t, inboundPort, aliceID, ipTarget("127.0.0.1", clashPort), put); reply != "" {
		t.Errorf("a user replaced the users of vless-in through the proxy: %q", reply)
	}

	expectNodeCounters(t, "alice after the attempts", countersOf(mustNodeCounters(t, c, common.StatType_UsersStat, true), "1.alice"), map[string]int64{"1.alice|downlink": moved})
	after := downloadThroughNode(t, replacementTrafficHost(t), inboundPort, aliceID, 4<<20)
	waitForNodeDownlink(t, c, common.StatType_UsersStat, "1.alice", after)
}

func TestTheSingBoxClashAPIRefusesARequestWithoutItsSecret(t *testing.T) {
	aliceID := uuid.New()
	c, inboundPort, _, clashPort := startGuardedSingBox(t, aliceID)
	for _, request := range []struct {
		what    string
		payload string
	}{
		{"a GET without a secret", clashRequest(http.MethodGet, "/", "", "")},
		{"a user replacement without a secret", clashRequest(http.MethodPut, "/inbounds/vless-in/users", `{"type":"vless","users":[]}`, "")},
		{"a user replacement with a wrong secret", clashRequest(http.MethodPut, "/inbounds/vless-in/users", `{"type":"vless","users":[]}`, "Authorization: Bearer wrong\r\n")},
	} {
		conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(clashPort)), 3*time.Second)
		if err != nil {
			t.Fatalf("dialing the clash API: %v", err)
		}
		_, _ = io.WriteString(conn, request.payload)
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			_ = conn.Close()
			t.Fatalf("%s: %v", request.what, err)
		}
		_ = resp.Body.Close()
		_ = conn.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s got status %d, want %d", request.what, resp.StatusCode, http.StatusUnauthorized)
		}
	}
	moved := downloadThroughNode(t, replacementTrafficHost(t), inboundPort, aliceID, 4<<20)
	waitForNodeDownlink(t, c, common.StatType_UsersStat, "1.alice", moved)
}
