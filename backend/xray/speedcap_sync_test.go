package xray

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/pasarguard/node/backend/xray/api"
	"github.com/pasarguard/node/pkg/speedcap"
)

func TestTheSpeedCapSyncEndsWithItsCallersContext(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	var held []net.Conn
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			held = append(held, conn)
		}
	}()
	handler, err := api.NewXrayAPI(listener.Addr().(*net.TCPAddr).Port)
	if err != nil {
		t.Fatal(err)
	}
	defer handler.Close()
	x := &Xray{handler: handler, speedCaps: speedcap.NewMemoryStore()}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	begin := time.Now()
	x.syncSpeedCaps(ctx)
	if took := time.Since(begin); took > 2*time.Second {
		t.Fatalf("the sync against a core API that never answers ran %s past a 300 ms caller deadline", took)
	}
	if !x.speedCaps.Dirty() {
		t.Fatal("a sync that never reached the core left the store clean")
	}
}
