package singbox

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pasarguard/node/common"
)

const guardTestConfig = `{"inbounds": [` +
	`{"type": "vless", "tag": "b-in", "listen": "127.0.0.1", "listen_port": 1, "users": []},` +
	`{"type": "hysteria2", "tag": "a-in", "listen": "127.0.0.1", "listen_port": 2, "users": []},` +
	`{"type": "direct", "tag": "plain-in", "listen": "127.0.0.1", "listen_port": 3}],` +
	`"outbounds": [{"type": "direct", "tag": "direct"}],` +
	`"route": {"rules": [{"network": ["tcp", "udp"], "action": "route", "outbound": "direct"}], "final": "direct"}}`

func appliedConfig(t *testing.T, raw string) *Config {
	t.Helper()
	cfg, err := NewConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.ApplyAPI(18090, 25000); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestEachStartGetsAStrongClashSecretThatOnlyTheCoreConfigShows(t *testing.T) {
	cfg := appliedConfig(t, guardTestConfig)
	secret := cfg.clashAPISecret()
	if raw, err := hex.DecodeString(secret); err != nil || len(raw) != 32 {
		t.Fatalf("the clash secret %d characters long is not 32 random bytes in hex", len(secret))
	}
	if other := appliedConfig(t, guardTestConfig).clashAPISecret(); other == secret {
		t.Fatal("two starts got the same clash secret")
	}

	shown, err := cfg.ToBytes()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(shown, []byte(secret)) {
		t.Fatal("ToBytes shows the clash secret")
	}
	if !bytes.Contains(shown, []byte(`"secret": "`+maskedClashSecret+`"`)) {
		t.Fatal("ToBytes does not show the clash secret as masked")
	}
	core, err := cfg.coreBytes()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(core, []byte(`"secret": "`+secret+`"`)) {
		t.Fatal("the config handed to the core does not carry the clash secret")
	}
	tree, err := json.Marshal(cfg.root)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(tree, []byte(secret)) {
		t.Fatal("the config tree keeps the clash secret after the core config was rendered")
	}

	clone, err := cfg.Clone()
	if err != nil {
		t.Fatal(err)
	}
	if clone.clashAPISecret() != secret {
		t.Fatal("the clone lost the clash secret")
	}
	cloneShown, err := clone.ToBytes()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(cloneShown, []byte(secret)) {
		t.Fatal("the clone's ToBytes shows the clash secret")
	}
	cloneCore, err := clone.coreBytes()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(cloneCore, []byte(`"secret": "`+secret+`"`)) {
		t.Fatal("the clone's core config does not carry the clash secret")
	}
}

func renderedRoute(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var root struct {
		Route map[string]any `json:"route"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	return root.Route
}

func guardRulesFor(exempt ...any) []any {
	if len(exempt) == 0 {
		return []any{
			map[string]any{"action": "resolve"},
			map[string]any{"ip_cidr": loopbackGuardCIDRs, "action": "reject"},
		}
	}
	return []any{
		map[string]any{"inbound": exempt, "invert": true, "action": "resolve"},
		map[string]any{"type": "logical", "mode": "and", "rules": []any{
			map[string]any{"inbound": exempt, "invert": true},
			map[string]any{"ip_cidr": loopbackGuardCIDRs},
		}, "action": "reject"},
	}
}

func TestTheLoopbackGuardComesFirstForEveryUserInbound(t *testing.T) {
	cfg := appliedConfig(t, guardTestConfig)
	want := append(guardRulesFor("plain-in"), map[string]any{"network": []any{"tcp", "udp"}, "action": "route", "outbound": "direct"})
	for _, cidr := range []string{"127.0.0.0/8", "::1/128", "0.0.0.0/8", "::/128"} {
		found := false
		for _, guarded := range loopbackGuardCIDRs {
			found = found || guarded == cidr
		}
		if !found {
			t.Fatalf("the loopback guard does not reject %s", cidr)
		}
	}

	shown, err := cfg.ToBytes()
	if err != nil {
		t.Fatal(err)
	}
	core, err := cfg.coreBytes()
	if err != nil {
		t.Fatal(err)
	}
	clone, err := cfg.Clone()
	if err != nil {
		t.Fatal(err)
	}
	cloneCore, err := clone.coreBytes()
	if err != nil {
		t.Fatal(err)
	}
	for what, data := range map[string][]byte{"ToBytes": shown, "the core config": core, "the clone's core config": cloneCore} {
		route := renderedRoute(t, data)
		if got := route["rules"]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s routes with %v, want %v", what, got, want)
		}
		if route["final"] != "direct" {
			t.Errorf("%s lost the panel's final outbound: %v", what, route["final"])
		}
	}
}

func TestTheLoopbackGuardSparesOnlyFixedAndTransparentInbounds(t *testing.T) {
	for _, tc := range []struct {
		what     string
		inbounds string
		want     []any
	}{
		{
			what: "proxy inbounds the node does not manage and an unknown type",
			inbounds: `{"type": "mixed", "tag": "mixed-in", "listen_port": 1}, {"type": "socks", "tag": "socks-in", "listen_port": 2},` +
				`{"type": "http", "tag": "http-in", "listen_port": 3}, {"type": "naive", "tag": "naive-in", "listen_port": 4},` +
				`{"type": "future-proxy", "tag": "future-in", "listen_port": 5}, {"type": "vless", "tag": "vless-in", "listen_port": 6, "users": []}`,
			want: guardRulesFor(),
		},
		{
			what: "fixed and transparent inbounds next to a proxy",
			inbounds: `{"type": "tun", "tag": "tun-in"}, {"type": "redirect", "tag": "redirect-in", "listen_port": 1},` +
				`{"type": "tproxy", "tag": "tproxy-in", "listen_port": 2}, {"type": "direct", "tag": "direct-in", "listen_port": 3},` +
				`{"type": "mixed", "tag": "mixed-in", "listen_port": 4}`,
			want: guardRulesFor("direct-in", "redirect-in", "tproxy-in", "tun-in"),
		},
		{
			what:     "a direct inbound without a tag next to a proxy",
			inbounds: `{"type": "direct", "listen_port": 1}, {"type": "mixed", "tag": "mixed-in", "listen_port": 2}`,
			want:     guardRulesFor(),
		},
		{
			what:     "only fixed and transparent inbounds",
			inbounds: `{"type": "direct", "tag": "direct-in", "listen_port": 1}, {"type": "tun", "tag": "tun-in"}`,
			want:     nil,
		},
	} {
		cfg, err := NewConfig(`{"inbounds": [` + tc.inbounds + `], "outbounds": [{"type": "direct"}]}`)
		if err != nil {
			t.Fatalf("%s: %v", tc.what, err)
		}
		shown, err := cfg.ToBytes()
		if err != nil {
			t.Fatalf("%s: %v", tc.what, err)
		}
		route := renderedRoute(t, shown)
		var got any
		if route != nil {
			got = route["rules"]
		}
		if tc.want == nil {
			if route != nil {
				t.Errorf("%s got a route %v, want none", tc.what, route)
			}
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s routes with %v, want %v", tc.what, got, tc.want)
		}
	}
}

func TestTheHotReloadSendsTheSecretAndKeepsItOutOfErrors(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	status := http.StatusUnauthorized
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Get("Authorization"))
		code := status
		mu.Unlock()
		w.WriteHeader(code)
		_, _ = fmt.Fprintf(w, "echo %s", r.Header.Get("Authorization"))
	}))
	t.Cleanup(server.Close)

	cfg := appliedConfig(t, guardTestConfig)
	cfg.mu.Lock()
	cfg.clashPort = server.Listener.Addr().(*net.TCPAddr).Port
	cfg.mu.Unlock()
	cfg.syncUsers([]*common.User{vlessSingBoxUser("1.alice", uuid.New())})
	secret := cfg.clashAPISecret()
	sb := &SingBox{config: cfg}

	err := sb.hotReloadUsers(cfg)
	if err == nil {
		t.Fatal("a hot-reload refused with 401 returned no error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatal("the hot-reload error shows the clash secret")
	}
	mu.Lock()
	status = http.StatusOK
	mu.Unlock()
	if err := sb.hotReloadUsers(cfg); err != nil {
		t.Fatalf("a hot-reload the clash API accepts: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) == 0 {
		t.Fatal("the hot-reload never reached the clash API")
	}
	for _, header := range seen {
		if header != "Bearer "+secret {
			t.Fatalf("the hot-reload sent the Authorization header %d characters long, want the Bearer secret", len(header))
		}
	}
}

func clashStatus(t *testing.T, port int, authorization string) int {
	t.Helper()
	conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = fmt.Fprintf(conn, "GET / HTTP/1.0\r\nHost: 127.0.0.1\r\n%s\r\n", authorization)
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	return resp.StatusCode
}

func TestTheRunningCoreHoldsItsClashSecretPrivately(t *testing.T) {
	sb, _ := startVlessSingBox(t, vlessSingBoxUser("1.alice", uuid.New()))
	secret := sb.config.clashAPISecret()

	path := sb.core.configFilePath()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		t.Errorf("the core config holding the clash secret is readable beyond its owner: %v", perm)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(secret)) {
		t.Error("the core config does not carry the clash secret")
	}
	if logs := strings.Join(sb.core.StartupLogTail(200), "\n"); strings.Contains(logs, secret) {
		t.Error("the core logs show the clash secret")
	}

	port := sb.config.ClashPort()
	if got := clashStatus(t, port, ""); got != http.StatusUnauthorized {
		t.Errorf("the clash API answered a request without the secret with %d, want 401", got)
	}
	if got := clashStatus(t, port, "Authorization: Bearer "+strings.Repeat("0", len(secret))+"\r\n"); got != http.StatusUnauthorized {
		t.Errorf("the clash API answered a wrong secret with %d, want 401", got)
	}
	if got := clashStatus(t, port, "Authorization: Bearer "+secret+"\r\n"); got != http.StatusOK {
		t.Errorf("the clash API answered the node's own secret with %d, want 200", got)
	}
}
