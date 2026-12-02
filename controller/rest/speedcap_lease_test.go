package rest

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/config"
	"github.com/pasarguard/node/pkg/netutil"
	"github.com/pasarguard/node/pkg/speedcap"
)

func TestASpeedPutTheBackendGateRefusesStillEndsTheSpeedCapLease(t *testing.T) {
	dir := t.TempDir()
	key := uuid.New()
	cfg := config.NewTestConfig(dir, key)
	cfg.XrayAssetsPath = dir
	cfg.SpeedCapFile = filepath.Join(dir, "speed_caps.json")
	cfg.SpeedCapLeaseSeconds = 1
	s := New(cfg)
	t.Cleanup(s.Close)

	xrayConfig, err := json.Marshal(map[string]any{
		"log": map[string]any{"loglevel": "warning"},
		"inbounds": []any{map[string]any{
			"tag": "speed-in", "listen": "127.0.0.1", "port": netutil.FindFreePort(), "protocol": "vless",
			"settings": map[string]any{"clients": []any{}, "decryption": "none"},
		}},
		"outbounds": []any{map[string]any{"tag": "direct", "protocol": "freedom"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	serve := func(method, path string, message proto.Message) *httptest.ResponseRecorder {
		t.Helper()
		var body []byte
		if message != nil {
			if body, err = proto.Marshal(message); err != nil {
				t.Fatal(err)
			}
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.RemoteAddr = keepAliveOwnerIP + ":40000"
		req.Header.Set("x-api-key", key.String())
		rec := httptest.NewRecorder()
		s.Router.ServeHTTP(rec, req)
		return rec
	}
	start := func() {
		t.Helper()
		if rec := serve(http.MethodPost, "/start", &common.Backend{Type: common.BackendType_XRAY, Config: string(xrayConfig)}); rec.Code != http.StatusOK {
			t.Fatalf("the Start answered %d %q", rec.Code, rec.Body.String())
		}
	}
	snapshot := func(revision uint64) *httptest.ResponseRecorder {
		t.Helper()
		return serve(http.MethodPut, "/user/speeds", &common.SetUserSpeedsRequest{ReplaceAll: true, SnapshotRevision: revision, Entries: []*common.SpeedEntry{{Email: "21", DownBps: 8_000_000, Revision: revision}}})
	}

	start()
	if rec := snapshot(5); rec.Code != http.StatusOK {
		if rec.Code == http.StatusNotImplemented {
			t.Skipf("this xray core cannot cap speeds: %s", rec.Body.String())
		}
		t.Fatalf("the first snapshot answered %d %q", rec.Code, rec.Body.String())
	}
	start()
	if rec := serve(http.MethodPut, "/stop", nil); rec.Code != http.StatusOK {
		t.Fatalf("the Stop answered %d %q", rec.Code, rec.Body.String())
	}

	for refused := time.Now(); time.Since(refused) < 3*time.Second; time.Sleep(100 * time.Millisecond) {
		if rec := snapshot(6); rec.Code < 500 || !strings.Contains(rec.Body.String(), "backend not initialized") {
			t.Fatalf("a snapshot to a stopped node answered %d %q, want the backend gate's error", rec.Code, rec.Body.String())
		}
	}
	if state := speedcap.Open(cfg.SpeedCapFile).State(); len(state.Entries) != 1 || state.Entries[0].Down != 8_000_000 {
		t.Fatalf("the panel kept sending snapshots that the backend gate refused, yet the lease cleared the stored caps: %+v", state)
	}
}
