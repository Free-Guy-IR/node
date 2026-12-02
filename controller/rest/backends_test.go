package rest

import (
	"net/http"
	"strings"
	"testing"

	"github.com/pasarguard/node/common"
)

func listBackends(t *testing.T) []common.BackendType {
	t.Helper()
	response := &common.BackendList{}
	if err := sharedTestCtx.createAuthenticatedRequest(http.MethodGet, "/backends", nil, response); err != nil {
		t.Fatalf("GET /backends: %v", err)
	}
	return response.GetTypes()
}

func TestREST_ListBackendsReportsThePrimaryAlone(t *testing.T) {
	types := listBackends(t)
	if len(types) != 1 || types[0] != common.BackendType_XRAY {
		t.Fatalf("a node with no extra cores must report exactly its primary, got %v", types)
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
