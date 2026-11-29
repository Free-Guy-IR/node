package singbox

import (
	"math/rand/v2"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	lowestTestPort = 20000
	testPortSpan   = 12000
)

func loopbackPortsBelowTheEphemeralRange(t *testing.T, count int) int {
	t.Helper()
	for range 200 {
		first := lowestTestPort + rand.IntN(testPortSpan-count)
		if loopbackPortsFree(first, count) {
			return first
		}
	}
	t.Fatalf("no %d adjacent free loopback ports in [%d, %d)", count, lowestTestPort, lowestTestPort+testPortSpan)
	return 0
}

func loopbackPortsFree(first, count int) bool {
	listeners := make([]net.Listener, 0, count)
	defer func() {
		for _, listener := range listeners {
			_ = listener.Close()
		}
	}()
	for port := first; port < first+count; port++ {
		listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			return false
		}
		listeners = append(listeners, listener)
	}
	return true
}

func singBoxAPIPorts(t *testing.T) (int, int) {
	t.Helper()
	first := loopbackPortsBelowTheEphemeralRange(t, 2)
	return first, first + 1
}

func TestTestPortsStayBelowTheEphemeralRangeAndAreFree(t *testing.T) {
	if raw, err := os.ReadFile("/proc/sys/net/ipv4/ip_local_port_range"); err == nil {
		fields := strings.Fields(string(raw))
		if len(fields) != 2 {
			t.Fatalf("unreadable ephemeral port range %q", raw)
		}
		first, err := strconv.Atoi(fields[0])
		if err != nil {
			t.Fatalf("unreadable ephemeral port range %q: %v", raw, err)
		}
		if lowestTestPort+testPortSpan > first {
			t.Fatalf("the test port band [%d, %d) reaches into this host's ephemeral range %s", lowestTestPort, lowestTestPort+testPortSpan, strings.Join(fields, "-"))
		}
		t.Logf("ephemeral range %s, test port band [%d, %d)", strings.Join(fields, "-"), lowestTestPort, lowestTestPort+testPortSpan)
	}
	for range 50 {
		statsPort, clashPort := singBoxAPIPorts(t)
		for _, port := range []int{statsPort, clashPort} {
			if port < lowestTestPort || port >= lowestTestPort+testPortSpan {
				t.Fatalf("API port %d is outside [%d, %d)", port, lowestTestPort, lowestTestPort+testPortSpan)
			}
			if !loopbackPortsFree(port, 1) {
				t.Fatalf("API port %d is not free", port)
			}
		}
		if statsPort == clashPort {
			t.Fatalf("the stats and clash API ports are both %d", statsPort)
		}
	}
	held, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	if loopbackPortsFree(held.Addr().(*net.TCPAddr).Port, 1) {
		t.Fatal("a port held by a listener was reported free")
	}
}

var (
	trafficHostOnce sync.Once
	trafficHost     string
)

func userTrafficHost(t *testing.T) string {
	t.Helper()
	trafficHostOnce.Do(func() {
		addrs, err := net.InterfaceAddrs()
		if err != nil {
			return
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
		for _, candidate := range candidates {
			listener, err := net.Listen("tcp4", net.JoinHostPort(candidate, "0"))
			if err != nil {
				continue
			}
			conn, err := net.DialTimeout("tcp4", listener.Addr().String(), time.Second)
			_ = listener.Close()
			if err == nil {
				_ = conn.Close()
				trafficHost = candidate
				return
			}
		}
	})
	if trafficHost == "" {
		t.Skip("this host has no reachable non-loopback IPv4 address to place user traffic targets on")
	}
	return trafficHost
}
