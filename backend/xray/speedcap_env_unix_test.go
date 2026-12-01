//go:build unix

package xray

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTheCoreIsStartedWithTheSpeedCapFile(t *testing.T) {
	dir := t.TempDir()
	dump := filepath.Join(dir, "env")
	fake := filepath.Join(dir, "xray")
	script := "#!/bin/sh\nif [ \"$1\" = version ]; then echo 'Xray 26.3.27 (fake)'; exit 0; fi\nenv > \"" + dump + "\"\nexec sleep 30\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	core, err := NewXRayCore(fake, dir, dir, 100, 10)
	if err != nil {
		t.Fatal(err)
	}
	store := filepath.Join(dir, "speedcaps.json")
	core.speedCapFile = store
	xrayConfig, err := NewConfig(`{"inbounds": [], "outbounds": [{"protocol": "freedom"}]}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := core.Start(xrayConfig, false); err != nil {
		t.Fatal(err)
	}
	defer core.Stop()

	deadline := time.Now().Add(5 * time.Second)
	for {
		raw, err := os.ReadFile(dump)
		if err == nil && len(raw) > 0 {
			if !strings.Contains("\n"+string(raw), "\n"+speedCapFileEnv+"="+store+"\n") {
				t.Fatalf("the core process environment does not name the speed cap file:\n%s", raw)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the fake core never wrote its environment")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
