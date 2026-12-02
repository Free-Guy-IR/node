package rpc

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/config"
	"github.com/pasarguard/node/pkg/netutil"
	"github.com/pasarguard/node/pkg/speedcap"
)

func TestASnapshotTheBackendGateRefusesStillEndsTheSpeedCapLease(t *testing.T) {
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
	call := func(method string, request any, handler grpc.UnaryHandler) error {
		ctx := fromClient(metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-api-key", key.String())), ownerPanel)
		_, err := ConditionalMiddleware(s)(ctx, request, &grpc.UnaryServerInfo{FullMethod: method}, handler)
		return err
	}
	start := func() {
		t.Helper()
		err := call(common.NodeService_Start_FullMethodName, &common.Backend{Type: common.BackendType_XRAY, Config: string(xrayConfig)}, func(ctx context.Context, request any) (any, error) {
			return s.Start(ctx, request.(*common.Backend))
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	snapshot := func(revision uint64) error {
		request := &common.SetUserSpeedsRequest{ReplaceAll: true, SnapshotRevision: revision, Entries: []*common.SpeedEntry{{Email: "21", DownBps: 8_000_000, Revision: revision}}}
		return call(common.NodeService_SetUserSpeeds_FullMethodName, request, func(ctx context.Context, request any) (any, error) {
			return s.SetUserSpeeds(ctx, request.(*common.SetUserSpeedsRequest))
		})
	}

	start()
	if err := snapshot(5); err != nil {
		if status.Code(err) == codes.Unimplemented {
			t.Skipf("this xray core cannot cap speeds: %v", err)
		}
		t.Fatal(err)
	}
	start()
	if err := call(common.NodeService_Stop_FullMethodName, &common.Empty{}, func(ctx context.Context, request any) (any, error) {
		return s.Stop(ctx, request.(*common.Empty))
	}); err != nil {
		t.Fatal(err)
	}

	for refused := time.Now(); time.Since(refused) < 3*time.Second; time.Sleep(100 * time.Millisecond) {
		if err := snapshot(6); status.Code(err) != codes.Unavailable {
			t.Fatalf("a snapshot to a stopped node answered %v, want the backend gate's Unavailable", err)
		}
	}
	if state := speedcap.Open(cfg.SpeedCapFile).State(); len(state.Entries) != 1 || state.Entries[0].Down != 8_000_000 {
		t.Fatalf("the panel kept sending snapshots that the backend gate refused, yet the lease cleared the stored caps: %+v", state)
	}
}
