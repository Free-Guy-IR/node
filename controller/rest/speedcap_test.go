package rest

import (
	"errors"
	"net/http"
	"testing"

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
