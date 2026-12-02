package preauth_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/pasarguard/node/common"
)

const removedBackendType = common.BackendType(2)

func removedBackendRequest(t *testing.T) *common.Backend {
	t.Helper()
	return &common.Backend{
		Type:      removedBackendType,
		Config:    fmt.Sprintf(`{"log":{"level":"error"},"inbounds":[{"type":"shadowsocks","tag":"ss-extra","listen":"127.0.0.1","listen_port":%d,"method":"chacha20-ietf-poly1305","password":"TFpVSnpFOEJqSEJEY0kyQQ==","users":[]}],"outbounds":[{"type":"direct"}]}`, unusedListenPort(t)),
		Users:     []*common.User{panelUser(1, []string{"ss-extra"})},
		KeepAlive: 60,
	}
}

func TestTheRemovedBackendType2IsRefusedAndTheNodeKeepsServing(t *testing.T) {
	client, key := authenticatedClient(t)

	ctx, cancel := context.WithTimeout(withKey(key.String()), 60*time.Second)
	defer cancel()

	if _, err := client.Start(ctx, removedBackendRequest(t)); err == nil || !strings.Contains(status.Convert(err).Message(), "invalid backend type") {
		t.Fatalf("a Start of backend type 2 must be refused as an invalid backend type, got %v", err)
	}
	if _, err := client.AddBackend(ctx, removedBackendRequest(t)); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("an AddBackend of backend type 2 on a node without a backend must be refused with InvalidArgument, got %v", err)
	}

	info, err := client.Start(ctx, &common.Backend{
		Type:      common.BackendType_XRAY,
		Config:    fmt.Sprintf(`{"log":{"loglevel":"warning"},"inbounds":[{"tag":"removed-type","listen":"127.0.0.1","port":%d,"protocol":"trojan","settings":{"clients":[]},"streamSettings":{"network":"tcp","security":"none"}}],"outbounds":[{"protocol":"freedom","tag":"direct"}]}`, unusedListenPort(t)),
		KeepAlive: 60,
	})
	if err != nil {
		t.Fatalf("the node must still start an Xray backend after refusing backend type 2, got %v", err)
	}
	if !info.GetStarted() {
		t.Fatal("the Xray backend started after the refusals reports started = false")
	}
	if slices.Contains(info.GetSupportedBackends(), "sing_box") {
		t.Fatalf("the node still advertises sing_box among its backends: %v", info.GetSupportedBackends())
	}

	if _, err := client.AddBackend(ctx, removedBackendRequest(t)); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("an AddBackend of backend type 2 next to a running Xray must be refused with InvalidArgument, got %v", err)
	}
	if _, err := client.RemoveBackend(ctx, &common.RemoveBackendRequest{Type: removedBackendType}); status.Code(err) != codes.NotFound {
		t.Fatalf("a RemoveBackend of backend type 2 must report NotFound, got %v", err)
	}
	list, err := client.ListBackends(ctx, &common.Empty{})
	if err != nil {
		t.Fatalf("ListBackends after the refusals: %v", err)
	}
	if types := list.GetTypes(); len(types) != 1 || types[0] != common.BackendType_XRAY {
		t.Fatalf("the refusals must leave the running Xray as the only backend, got %v", types)
	}
}
