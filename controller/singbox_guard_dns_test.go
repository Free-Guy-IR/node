package controller

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/pkg/netutil"
)

type testResolver struct {
	conn    net.PacketConn
	answers map[string]net.IP
	mu      sync.Mutex
	asked   map[string]int
}

func startTestResolver(t *testing.T, answers map[string]net.IP) *testResolver {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	resolver := &testResolver{conn: conn, answers: answers, asked: map[string]int{}}
	go resolver.serve()
	return resolver
}

func dnsQuestion(packet []byte) (string, uint16, int, bool) {
	if len(packet) < 12 {
		return "", 0, 0, false
	}
	var labels []string
	offset := 12
	for {
		if offset >= len(packet) {
			return "", 0, 0, false
		}
		size := int(packet[offset])
		offset++
		if size == 0 {
			break
		}
		if offset+size > len(packet) {
			return "", 0, 0, false
		}
		labels = append(labels, strings.ToLower(string(packet[offset:offset+size])))
		offset += size
	}
	if offset+4 > len(packet) {
		return "", 0, 0, false
	}
	return strings.Join(labels, "."), binary.BigEndian.Uint16(packet[offset:]), offset + 4, true
}

func (r *testResolver) serve() {
	buf := make([]byte, 1500)
	for {
		n, from, err := r.conn.ReadFrom(buf)
		if err != nil {
			return
		}
		name, kind, end, ok := dnsQuestion(buf[:n])
		if !ok {
			continue
		}
		key := fmt.Sprintf("%s/%d", name, kind)
		r.mu.Lock()
		r.asked[key]++
		r.mu.Unlock()
		reply := append([]byte{buf[0], buf[1], 0x81, 0x80, 0, 1, 0, 0, 0, 0, 0, 0}, buf[12:end]...)
		if answer := r.answers[key]; answer != nil {
			binary.BigEndian.PutUint16(reply[6:], 1)
			reply = append(reply, 0xc0, 0x0c)
			reply = binary.BigEndian.AppendUint16(reply, kind)
			reply = append(reply, 0, 1, 0, 0, 0, 0)
			reply = binary.BigEndian.AppendUint16(reply, uint16(len(answer)))
			reply = append(reply, answer...)
		}
		_, _ = r.conn.WriteTo(reply, from)
	}
}

func (r *testResolver) port() int {
	return r.conn.LocalAddr().(*net.UDPAddr).Port
}

func (r *testResolver) times(key string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.asked[key]
}

type countedListener struct {
	port int
	hits atomic.Int64
}

func serveCounted(t *testing.T, address string) *countedListener {
	t.Helper()
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	counted := &countedListener{port: listener.Addr().(*net.TCPAddr).Port}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		counted.hits.Add(1)
		_, _ = w.Write([]byte("reached"))
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	return counted
}

type coreLog struct {
	mu    sync.Mutex
	lines []string
}

var (
	logColor     = regexp.MustCompile("\x1b\\[[0-9;]*m")
	logConnLine  = regexp.MustCompile(`\[(\d+) [^\]]*\] (.*)$`)
	logResolved  = "router: resolved ["
	logRejected  = "=> reject"
	logRoutedOut = "=> route("
)

func collectCoreLog(t *testing.T, c *Controller) *coreLog {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	logs := c.Backend().SubscribeLogs(ctx)
	collected := &coreLog{}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case line, ok := <-logs:
				if !ok {
					return
				}
				collected.mu.Lock()
				collected.lines = append(collected.lines, logColor.ReplaceAllString(line, ""))
				collected.mu.Unlock()
			}
		}
	}()
	return collected
}

func (l *coreLog) verdict(address string) (rejected, routed bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	connections := map[string]bool{}
	for _, line := range l.lines {
		if match := logConnLine.FindStringSubmatch(line); match != nil && strings.HasPrefix(match[2], logResolved) && strings.Contains(match[2], address) {
			connections[match[1]] = true
		}
	}
	for _, line := range l.lines {
		match := logConnLine.FindStringSubmatch(line)
		if match == nil || !connections[match[1]] {
			continue
		}
		rejected = rejected || strings.Contains(match[2], logRejected)
		routed = routed || strings.Contains(match[2], logRoutedOut)
	}
	return rejected, routed
}

func TestNamesThatResolveToMappedLoopbackOrLinkLocalAddressesAreRejected(t *testing.T) {
	host := replacementTrafficHost(t)
	resolver := startTestResolver(t, map[string]net.IP{
		"mapped-loop.guard.test/28": net.ParseIP("::ffff:127.0.0.1").To16(),
		"mapped-any.guard.test/28":  net.ParseIP("::ffff:0.0.0.0").To16(),
		"link-local.guard.test/1":   net.ParseIP("169.254.1.2").To4(),
		"allowed.guard.test/1":      net.ParseIP(host).To4(),
	})
	loopback := serveCounted(t, "127.0.0.1:0")
	allowed := serveCounted(t, net.JoinHostPort(host, "0"))

	c := startSingBoxController(t)
	aliceID := uuid.New()
	inboundPort := netutil.FindFreePort()
	raw, _ := json.Marshal(map[string]any{
		"log":       map[string]any{"level": "debug"},
		"dns":       map[string]any{"servers": []any{map[string]any{"type": "udp", "tag": "test-dns", "server": "127.0.0.1", "server_port": resolver.port()}}, "final": "test-dns", "disable_cache": true},
		"inbounds":  []any{map[string]any{"type": "vless", "tag": "vless-in", "listen": "127.0.0.1", "listen_port": inboundPort, "users": []any{}}},
		"outbounds": []any{map[string]any{"type": "direct", "tag": "direct"}},
		"route":     map[string]any{"default_domain_resolver": "test-dns", "rules": []any{map[string]any{"network": []any{"tcp", "udp"}, "action": "route", "outbound": "direct"}}},
	})
	replaceBackend(t, c, &common.Backend{Type: common.BackendType_SING_BOX, Config: string(raw), KeepAlive: 600, Users: []*common.User{singBoxReplacementUser("1.alice", aliceID)}})
	coreLogs := collectCoreLog(t, c)
	get := clashRequest(http.MethodGet, "/", "", "")

	for name, question := range map[string]string{"mapped-loop.guard.test": "mapped-loop.guard.test/28", "mapped-any.guard.test": "mapped-any.guard.test/28"} {
		_ = throughVLESS(t, inboundPort, aliceID, domainTarget(name, loopback.port), get)
		if resolver.times(question) == 0 {
			t.Errorf("%s never reached the test resolver as %s", name, question)
		}
	}
	if hits := loopback.hits.Load(); hits != 0 {
		t.Errorf("names that resolve to an IPv4-mapped loopback or unspecified address reached the loopback listener %d times", hits)
	}

	started := time.Now()
	_ = throughVLESS(t, inboundPort, aliceID, domainTarget("link-local.guard.test", 9), get)
	closedAfter := time.Since(started)
	if resolver.times("link-local.guard.test/1") == 0 {
		t.Error("link-local.guard.test never reached the test resolver")
	}
	var rejected, routed bool
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if rejected, routed = coreLogs.verdict("169.254.1.2"); rejected || routed {
			break
		}
	}
	if !rejected || routed || closedAfter > time.Second {
		t.Errorf("a name that resolves to 169.254.1.2 was not rejected before a dial: rejected %v, routed to an outbound %v, closed after %s", rejected, routed, closedAfter.Round(time.Millisecond))
	}

	if reply := throughVLESS(t, inboundPort, aliceID, domainTarget("allowed.guard.test", allowed.port), get); !strings.HasSuffix(reply, "reached") || allowed.hits.Load() != 1 {
		t.Errorf("a name that resolves to the host address %s did not reach its listener: %q", host, reply)
	}
}
