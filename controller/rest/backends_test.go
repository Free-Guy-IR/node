package rest

import (
	"encoding/json"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/config"
)

const (
	firstTestPort = 20000
	testPortSpan  = 10000
)

func restFreeTCPPort(t *testing.T) int {
	t.Helper()
	for range 1000 {
		port := firstTestPort + rand.IntN(testPortSpan)
		if listenPortIsFree(port) {
			return port
		}
	}
	t.Fatalf("no port between %d and %d is free on both 127.0.0.1 and the wildcard", firstTestPort, firstTestPort+testPortSpan-1)
	return 0
}

func listenPortIsFree(port int) bool {
	for _, addr := range []*net.TCPAddr{{IP: net.IPv4(127, 0, 0, 1), Port: port}, {Port: port}} {
		l, err := net.ListenTCP("tcp", addr)
		if err != nil {
			return false
		}
		_ = l.Close()
	}
	return true
}

func singBoxTestConfig(t *testing.T, port int) string {
	t.Helper()
	cfg := map[string]any{
		"log": map[string]any{"level": "error"},
		"inbounds": []any{map[string]any{
			"type":        "shadowsocks",
			"tag":         "ss-extra",
			"listen":      "127.0.0.1",
			"listen_port": port,
			"method":      "chacha20-ietf-poly1305",
			"password":    "TFpVSnpFOEJqSEJEY0kyQQ==",
			"users":       []any{},
		}},
		"outbounds": []any{map[string]any{"type": "direct"}},
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal sing-box config: %v", err)
	}
	return string(raw)
}

func requireSingBoxBinary(t *testing.T) {
	t.Helper()
	path := config.GetEnv("SINGBOX_EXECUTABLE_PATH", "/usr/local/bin/sing-box")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("no sing-box binary at %s; set SINGBOX_EXECUTABLE_PATH=/path/to/sing-box to run it", path)
	}
}

func listBackends(t *testing.T) []common.BackendType {
	t.Helper()
	response := &common.BackendList{}
	if err := sharedTestCtx.createAuthenticatedRequest(http.MethodGet, "/backends", nil, response); err != nil {
		t.Fatalf("GET /backends: %v", err)
	}
	return response.GetTypes()
}

func addExtraBackend(t *testing.T, backendType common.BackendType, config string) {
	t.Helper()
	add := &common.Backend{Type: backendType, Config: config, Users: []*common.User{}}
	if err := sharedTestCtx.createAuthenticatedRequest(http.MethodPost, "/backend", add, &common.Empty{}); err != nil {
		t.Fatalf("POST /backend (%v): %v", backendType, err)
	}
	t.Cleanup(func() {
		_ = sharedTestCtx.createAuthenticatedRequest(
			http.MethodDelete, "/backend",
			&common.RemoveBackendRequest{Type: backendType}, &common.Empty{},
		)
	})
}

func TestREST_ListBackendsReportsThePrimaryAlone(t *testing.T) {
	types := listBackends(t)
	if len(types) != 1 || types[0] != common.BackendType_XRAY {
		t.Fatalf("a node with no extra cores must report exactly its primary, got %v", types)
	}
}

func TestREST_StatsStillWorkWithTwoBackends(t *testing.T) {
	requireSingBoxBinary(t)

	addExtraBackend(t, common.BackendType_SING_BOX, singBoxTestConfig(t, restFreeTCPPort(t)))

	stats := &common.StatResponse{}
	if err := sharedTestCtx.createAuthenticatedRequest(http.MethodGet, "/stats?type=Outbounds&reset=false", nil, stats); err != nil {
		t.Fatalf("GET /stats with two backends: %v", err)
	}
}

func TestREST_AddRemoveSingBoxBackend(t *testing.T) {
	requireSingBoxBinary(t)

	addExtraBackend(t, common.BackendType_SING_BOX, singBoxTestConfig(t, restFreeTCPPort(t)))

	types := listBackends(t)
	if len(types) != 2 || types[0] != common.BackendType_XRAY || types[1] != common.BackendType_SING_BOX {
		t.Fatalf("expected [XRAY SING_BOX] with the primary first, got %v", types)
	}

	remove := &common.RemoveBackendRequest{Type: common.BackendType_SING_BOX}
	if err := sharedTestCtx.createAuthenticatedRequest(http.MethodDelete, "/backend", remove, &common.Empty{}); err != nil {
		t.Fatalf("DELETE /backend: %v", err)
	}

	types = listBackends(t)
	if len(types) != 1 || types[0] != common.BackendType_XRAY {
		t.Fatalf("removing the extra backend must leave the primary alone, got %v", types)
	}
}

func TestREST_TheRemovedBackendType2IsRefusedAndThePrimaryKeepsRunning(t *testing.T) {
	removed := &common.Backend{
		Type:   common.BackendType(2),
		Config: `{"log":{"level":"error"},"inbounds":[],"outbounds":[{"type":"direct"}]}`,
		Users:  []*common.User{},
	}
	err := sharedTestCtx.createAuthenticatedRequest(http.MethodPost, "/backend", removed, &common.Empty{})
	if err == nil || !strings.Contains(err.Error(), "400 Bad Request") {
		t.Fatalf("POST /backend of backend type 2 must be refused with 400 Bad Request, got %v", err)
	}
	err = sharedTestCtx.createAuthenticatedRequest(http.MethodDelete, "/backend", &common.RemoveBackendRequest{Type: common.BackendType(2)}, &common.Empty{})
	if err == nil || !strings.Contains(err.Error(), "404 Not Found") {
		t.Fatalf("DELETE /backend of backend type 2 must report 404 Not Found, got %v", err)
	}
	if types := listBackends(t); len(types) != 1 || types[0] != common.BackendType_XRAY {
		t.Fatalf("the refusals must leave the Xray primary as the only backend, got %v", types)
	}
	stats := &common.StatResponse{}
	if err := sharedTestCtx.createAuthenticatedRequest(http.MethodGet, "/stats?type=Outbounds&reset=false", nil, stats); err != nil {
		t.Fatalf("GET /stats after the refusals: %v", err)
	}
}
