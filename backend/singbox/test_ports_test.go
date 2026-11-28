package singbox

import (
	"math/rand/v2"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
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

func singBoxAPIPort(t *testing.T) int {
	t.Helper()
	return loopbackPortsBelowTheEphemeralRange(t, 2)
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
		port := singBoxAPIPort(t)
		if port < lowestTestPort || port+1 >= lowestTestPort+testPortSpan {
			t.Fatalf("API port pair %d,%d is outside [%d, %d)", port, port+1, lowestTestPort, lowestTestPort+testPortSpan)
		}
		if !loopbackPortsFree(port, 2) {
			t.Fatalf("API port pair %d,%d is not free", port, port+1)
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
