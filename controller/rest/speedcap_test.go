package rest

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/controller"
)

func TestSpeedCapFailuresMapToTheStatusThePanelReads(t *testing.T) {
	for _, c := range []struct {
		err  error
		want int
	}{
		{controller.ErrSpeedCapNeedsXray, http.StatusNotImplemented},
		{controller.ErrSpeedCapUnsupportedCore, http.StatusNotImplemented},
		{controller.ErrBackendNotInitialized, http.StatusServiceUnavailable},
		{errors.New("disk full"), http.StatusInternalServerError},
	} {
		if got := speedCapFailureStatus(c.err); got != c.want {
			t.Fatalf("%v maps to %d, want %d", c.err, got, c.want)
		}
	}
}

func TestSetUserSpeedsIsGatedLikeEveryOtherPrivateRoute(t *testing.T) {
	body, err := proto.Marshal(&common.SetUserSpeedsRequest{Entries: []*common.SpeedEntry{{Email: "12", DownBps: 10_000_000, Revision: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	put := func(s *Service, key string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/user/speeds", bytes.NewReader(body))
		req.RemoteAddr = "127.0.0.1:40000"
		req.Header.Set("x-api-key", key)
		rec := httptest.NewRecorder()
		s.Router.ServeHTTP(rec, req)
		return rec
	}

	s, key := newKeepAliveTestService(t)
	s.Connect("10.9.9.9", 0)
	if rec := put(s, key.String()); rec.Code != http.StatusForbidden {
		t.Fatalf("another client got %d %q, want 403", rec.Code, rec.Body.String())
	}

	s, key = newKeepAliveTestService(t)
	s.Connect("127.0.0.1", 0)
	rec := put(s, key.String())
	if rec.Code == http.StatusNotImplemented || rec.Code < 500 || !strings.Contains(rec.Body.String(), "backend not initialized") {
		t.Fatalf("without a backend the route answered %d %q, want the backend gate's retryable error", rec.Code, rec.Body.String())
	}
}
