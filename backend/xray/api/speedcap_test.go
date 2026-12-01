package api

import (
	"bytes"
	"encoding/hex"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/pkg/speedcap"
)

func TestSetUserSpeedsOperationHasTheNodeRequestWireLayout(t *testing.T) {
	for _, c := range []struct {
		name   string
		change speedcap.Change
	}{
		{"empty scoped diff", speedcap.Change{}},
		{"scoped diff", speedcap.Change{Entries: []speedcap.Entry{
			{Email: "12", Down: 10_000_000, Revision: 7},
			{Email: "13", Down: 20_000_000, Up: 5_000_000, Revision: 1_733_000_000_000_001},
			{Email: "14", Revision: 9},
		}}},
		{"snapshot", speedcap.Change{ReplaceAll: true, Snapshot: 1_733_000_000_000_009, Entries: []speedcap.Entry{
			{Email: "12", Down: 1, Up: 1, Revision: 1},
		}}},
		{"empty snapshot at zero", speedcap.Change{ReplaceAll: true}},
		{"scoped entries", speedcap.Change{Entries: []speedcap.Entry{
			{Email: "12", Down: 10_000_000, Revision: 7, InboundTags: []string{"vmess-in", "vless-in"}},
			{Email: "13", Up: 5_000_000, Revision: 8},
		}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			request := &common.SetUserSpeedsRequest{ReplaceAll: c.change.ReplaceAll, SnapshotRevision: c.change.Snapshot}
			for _, entry := range c.change.Entries {
				request.Entries = append(request.Entries, &common.SpeedEntry{Email: entry.Email, DownBps: entry.Down, UpBps: entry.Up, Revision: entry.Revision, InboundTags: entry.InboundTags})
			}
			want, err := proto.MarshalOptions{Deterministic: true}.Marshal(request)
			if err != nil {
				t.Fatal(err)
			}
			operation := SetUserSpeedsOperation(c.change)
			if operation.Type != "xray.app.proxyman.speedcap.SetUserSpeedsOperation" {
				t.Fatalf("operation type %q", operation.Type)
			}
			if !bytes.Equal(operation.Value, want) {
				t.Fatalf("the core operation bytes %x differ from the node request bytes %x", operation.Value, want)
			}

			var decoded common.SetUserSpeedsRequest
			if err := proto.Unmarshal(operation.Value, &decoded); err != nil {
				t.Fatal(err)
			}
			if !proto.Equal(&decoded, request) {
				t.Fatalf("decoded %v, want %v", &decoded, request)
			}
		})
	}
}

const sharedSpeedCapVector = "0a0b0a0231321080ade20420070a170a0231331080dac40918c096b1022081a0958bf8848a030a060a023134200910011889a0958bf8848a03"

func TestSetUserSpeedsOperationMatchesTheVectorTheCoreDecodes(t *testing.T) {
	operation := SetUserSpeedsOperation(speedcap.Change{ReplaceAll: true, Snapshot: 1_733_000_000_000_009, Entries: []speedcap.Entry{
		{Email: "12", Down: 10_000_000, Revision: 7},
		{Email: "13", Down: 20_000_000, Up: 5_000_000, Revision: 1_733_000_000_000_001},
		{Email: "14", Revision: 9},
	}})
	if got := hex.EncodeToString(operation.Value); got != sharedSpeedCapVector {
		t.Fatalf("operation bytes %s, the core test decodes %s", got, sharedSpeedCapVector)
	}
}

const sharedScopedSpeedCapVector = "0a1f0a0231321080ade20420072a08766c6573732d696e2a08766d6573732d696e0a0b0a02313318c096b1022008"

func TestTheScopedOperationMatchesTheVectorTheCoreDecodes(t *testing.T) {
	operation := SetUserSpeedsOperation(speedcap.Change{Entries: []speedcap.Entry{
		{Email: "12", Down: 10_000_000, Revision: 7, InboundTags: []string{"vless-in", "vmess-in"}},
		{Email: "13", Up: 5_000_000, Revision: 8},
	}})
	if got := hex.EncodeToString(operation.Value); got != sharedScopedSpeedCapVector {
		t.Fatalf("operation bytes %s, the core test decodes %s", got, sharedScopedSpeedCapVector)
	}
}
