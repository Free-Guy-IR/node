package singbox

import (
	"encoding/json"
	"testing"
)

func TestTheClashAPIListensOnThePortItWasGiven(t *testing.T) {
	cfg, err := NewConfig(`{"inbounds": [{"type": "vless", "tag": "vless-in", "listen": "127.0.0.1", "listen_port": 1, "users": []}], "outbounds": [{"type": "direct"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.ApplyAPI(18090, 25000); err != nil {
		t.Fatal(err)
	}
	data, err := cfg.ToBytes()
	if err != nil {
		t.Fatal(err)
	}
	var root struct {
		Experimental struct {
			V2RayAPI struct {
				Listen string `json:"listen"`
			} `json:"v2ray_api"`
			ClashAPI struct {
				ExternalController string `json:"external_controller"`
			} `json:"clash_api"`
		} `json:"experimental"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	if got := root.Experimental.V2RayAPI.Listen; got != "127.0.0.1:18090" {
		t.Errorf("v2ray_api listens on %q, want 127.0.0.1:18090", got)
	}
	if got := root.Experimental.ClashAPI.ExternalController; got != "127.0.0.1:25000" {
		t.Errorf("clash_api listens on %q, want 127.0.0.1:25000", got)
	}
	if got := cfg.ClashPort(); got != 25000 {
		t.Errorf("ClashPort() = %d, want 25000", got)
	}
	clone, err := cfg.Clone()
	if err != nil {
		t.Fatal(err)
	}
	if got := clone.ClashPort(); got != 25000 {
		t.Errorf("the clone's ClashPort() = %d, want 25000", got)
	}
}

func TestTheClashPortNeverSharesTheStatsAPIPort(t *testing.T) {
	if got := clashPortBesides(18090, 25000); got != 25000 {
		t.Errorf("clashPortBesides(18090, 25000) = %d, want 25000", got)
	}
	for range 20 {
		if got := clashPortBesides(18090, 18090); got == 18090 || got <= 0 || got > 65535 {
			t.Fatalf("clashPortBesides(18090, 18090) = %d, want another valid port", got)
		}
	}
}
