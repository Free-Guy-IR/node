package api

import (
	"context"
	"errors"
	"strings"

	"github.com/xtls/xray-core/common/serial"
	"google.golang.org/protobuf/encoding/protowire"

	"github.com/pasarguard/node/pkg/speedcap"
)

const setUserSpeedsOperationType = "xray.app.proxyman.speedcap.SetUserSpeedsOperation"

var ErrSpeedCapUnsupported = errors.New("xray core does not support SetUserSpeedsOperation")

func appendVarintField(b []byte, number protowire.Number, value uint64) []byte {
	if value == 0 {
		return b
	}
	b = protowire.AppendTag(b, number, protowire.VarintType)
	return protowire.AppendVarint(b, value)
}

func SetUserSpeedsOperation(change speedcap.Change) *serial.TypedMessage {
	var value []byte
	for _, entry := range change.Entries {
		var item []byte
		if entry.Email != "" {
			item = protowire.AppendTag(item, 1, protowire.BytesType)
			item = protowire.AppendString(item, entry.Email)
		}
		item = appendVarintField(item, 2, entry.Down)
		item = appendVarintField(item, 3, entry.Up)
		item = appendVarintField(item, 4, entry.Revision)
		for _, tag := range entry.InboundTags {
			item = protowire.AppendTag(item, 5, protowire.BytesType)
			item = protowire.AppendString(item, tag)
		}
		value = protowire.AppendTag(value, 1, protowire.BytesType)
		value = protowire.AppendBytes(value, item)
	}
	if change.ReplaceAll {
		value = appendVarintField(value, 2, 1)
	}
	value = appendVarintField(value, 3, change.Snapshot)
	return &serial.TypedMessage{Type: setUserSpeedsOperationType, Value: value}
}

func (x *XrayHandler) SetUserSpeeds(ctx context.Context, tag string, change speedcap.Change) error {
	err := x.AlertInbound(ctx, tag, SetUserSpeedsOperation(change))
	if err != nil && strings.Contains(err.Error(), "unknown operation") {
		return ErrSpeedCapUnsupported
	}
	return err
}
