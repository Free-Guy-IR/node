package controller

import (
	"context"
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/config"
	"github.com/pasarguard/node/pkg/netutil"
)

func liveSpeedCapController(t *testing.T, lease time.Duration) *Controller {
	t.Helper()
	binary := os.Getenv("XRAY_EXECUTABLE_PATH")
	if binary == "" {
		binary = "/usr/local/bin/xray"
	}
	if _, err := os.Stat(binary); err != nil {
		t.Skipf("no xray binary at %s", binary)
	}
	dir := t.TempDir()
	cfg := config.NewTestConfig(dir, uuid.New())
	cfg.XrayExecutablePath = binary
	cfg.XrayAssetsPath = dir
	cfg.SpeedCapFile = filepath.Join(dir, "speed_caps.json")
	c := New(cfg)
	c.speedCapLease = lease
	t.Cleanup(c.Close)
	return c
}

func endlessTarget(t *testing.T, host string) *net.TCPAddr {
	t.Helper()
	listener, err := net.Listen("tcp4", net.JoinHostPort(host, "0"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		chunk := make([]byte, 32*1024)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				for {
					if _, err := conn.Write(chunk); err != nil {
						return
					}
				}
			}()
		}
	}()
	return listener.Addr().(*net.TCPAddr)
}

func vlessDownloadMbps(t *testing.T, inboundPort int, id uuid.UUID, target *net.TCPAddr) float64 {
	t.Helper()
	conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(inboundPort)), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	request := []byte{0}
	request = append(request, id[:]...)
	request = append(request, 0, 1)
	request = binary.BigEndian.AppendUint16(request, uint16(target.Port))
	request = append(request, 1)
	request = append(request, target.IP.To4()...)
	if _, err := conn.Write(request); err != nil {
		t.Fatal(err)
	}
	var received atomic.Int64
	go func() {
		buf := make([]byte, 64*1024)
		for {
			n, err := conn.Read(buf)
			received.Add(int64(n))
			if err != nil {
				return
			}
		}
	}()
	time.Sleep(1500 * time.Millisecond)
	before, begin := received.Load(), time.Now()
	time.Sleep(2 * time.Second)
	return float64(received.Load()-before) * 8 / time.Since(begin).Seconds() / 1e6
}

func TestASpeedCapHoldsOnTheRealCoreWhileThePanelIsSilentAfterAStart(t *testing.T) {
	c := liveSpeedCapController(t, 2*time.Second)
	host := replacementTrafficHost(t)
	target := endlessTarget(t, host)
	aliceID := uuid.New()
	inboundPort := netutil.FindFreePort()
	request := replacementRequest(t, host, inboundPort, replacementUser("21", aliceID))
	startLikeThePanel := func() {
		c.NewRequest()
		replaceBackend(t, c, request)
		c.Connect("127.0.0.1", request.GetKeepAlive())
	}

	startLikeThePanel()
	if _, err := c.ApplyUserSpeeds(context.Background(), speedSnapshot(5, &common.SpeedEntry{Email: "21", DownBps: 8_000_000, Revision: 5})); err != nil {
		if status.Code(err) == codes.Unimplemented {
			t.Skipf("this xray core cannot cap speeds: %v", err)
		}
		t.Fatal(err)
	}
	if rate := vlessDownloadMbps(t, inboundPort, aliceID, target); rate > 8*1.15 {
		t.Fatalf("alice downloads at %.2f Mbit/s right after the panel's snapshot capped her at 8", rate)
	}

	startLikeThePanel()
	silentSince := time.Now()
	time.Sleep(time.Until(silentSince.Add(3 * c.speedCapLease)))
	rate := vlessDownloadMbps(t, inboundPort, aliceID, target)
	t.Logf("alice %s after a Start the panel never followed: %.2f Mbit/s against a cap of 8, node store %+v", time.Since(silentSince).Round(time.Second), rate, c.speedCaps.State())
	if rate > 8*1.15 {
		t.Fatalf("alice lost her cap while the panel was silent after its Start: %.2f Mbit/s against a cap of 8", rate)
	}
}
