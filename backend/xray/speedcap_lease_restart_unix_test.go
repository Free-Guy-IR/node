//go:build !windows

package xray

import (
	"context"
	"testing"

	"github.com/pasarguard/node/pkg/speedcap"
)

func TestACoreRestartLeavesTheSpeedCapLeaseAsItFoundIt(t *testing.T) {
	stats := &fakeStatsService{}
	stats.healthy.Store(true)
	x := newFakeCoreXray(t, stats)
	store := speedcap.NewMemoryStore()
	x.speedCaps = store
	if err := x.restartCoreWithConfig(x.config); err != nil {
		t.Fatal(err)
	}
	keep := func(context.Context, speedcap.Change) error { return nil }

	armed := store.ArmLease()
	if err := x.Restart(); err != nil {
		t.Fatal(err)
	}
	if expired, _, err := store.ExpireLease(context.Background(), armed, keep); !expired || err != nil {
		t.Fatalf("a core restart moved or ended the lease it found armed: expired %v, err %v", expired, err)
	}

	ended := store.ArmLease()
	if _, err := store.Apply(context.Background(), speedcap.Request{ReplaceAll: true, Snapshot: 1}, keep); err != nil {
		t.Fatal(err)
	}
	if err := x.Restart(); err != nil {
		t.Fatal(err)
	}
	if expired, _, _ := store.ExpireLease(context.Background(), ended, keep); expired {
		t.Fatal("a core restart armed again a lease the panel's snapshot had ended")
	}
}
