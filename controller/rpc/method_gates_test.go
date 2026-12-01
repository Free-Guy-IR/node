package rpc

import (
	"context"
	"sort"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/pasarguard/node/common"
)

var publicMethods = map[string]bool{
	"/service.NodeService/Start":       true,
	"/service.NodeService/GetBaseInfo": true,
}

var knownUnclassifiedRPCs = map[string]bool{
	"/service.NodeService/GetOutboundsLatency": true,
}

func nodeServiceMethods(t *testing.T) []string {
	t.Helper()
	service := common.File_common_service_proto.Services().ByName("NodeService")
	if service == nil {
		t.Fatal("NodeService is missing from the proto")
	}
	methods := make([]string, 0, service.Methods().Len())
	for i := 0; i < service.Methods().Len(); i++ {
		methods = append(methods, "/service.NodeService/"+string(service.Methods().Get(i).Name()))
	}
	sort.Strings(methods)
	return methods
}

func TestEveryNodeServiceRPCHasExactlyOneGate(t *testing.T) {
	sets := map[string]map[string]bool{
		"backendMethods":        backendMethods,
		"currentClientMethods":  currentClientMethods,
		"publicMethods":         publicMethods,
		"knownUnclassifiedRPCs": knownUnclassifiedRPCs,
	}
	known := make(map[string]bool)
	for _, method := range nodeServiceMethods(t) {
		known[method] = true
		var in []string
		for name, set := range sets {
			if set[method] {
				in = append(in, name)
			}
		}
		if len(in) != 1 {
			t.Errorf("%s is in %v; every RPC must be in exactly one of backendMethods, currentClientMethods, publicMethods or knownUnclassifiedRPCs", method, in)
		}
	}
	for name, set := range sets {
		for method := range set {
			if !known[method] {
				t.Errorf("%s names %s, which NodeService does not have", name, method)
			}
		}
	}
}

func TestSetUserSpeedsIsGatedLikeEveryOtherBackendCall(t *testing.T) {
	info := &grpc.UnaryServerInfo{FullMethod: "/service.NodeService/SetUserSpeeds"}
	request := &common.SetUserSpeedsRequest{Entries: []*common.SpeedEntry{{Email: "12", DownBps: 10_000_000, Revision: 1}}}

	t.Run("another client", func(t *testing.T) {
		s, key := newKeepAliveTestService(t)
		s.Connect("10.9.9.9", 0)
		_, err := ConditionalMiddleware(s)(withAPIKey(key.String()), request, info, func(ctx context.Context, req any) (any, error) {
			t.Error("SetUserSpeeds ran for a client that does not control the node")
			return s.SetUserSpeeds(ctx, req.(*common.SetUserSpeedsRequest))
		})
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("err = %v, want PermissionDenied", err)
		}
	})

	t.Run("no backend", func(t *testing.T) {
		s, key := newKeepAliveTestService(t)
		s.Connect("127.0.0.1", 0)
		_, err := ConditionalMiddleware(s)(withAPIKey(key.String()), request, info, func(ctx context.Context, req any) (any, error) {
			t.Error("SetUserSpeeds ran without a backend")
			return s.SetUserSpeeds(ctx, req.(*common.SetUserSpeedsRequest))
		})
		if status.Code(err) != codes.Unavailable {
			t.Fatalf("err = %v, want Unavailable", err)
		}
	})
}
