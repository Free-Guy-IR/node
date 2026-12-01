package xray

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/pasarguard/node/backend/xray/api"
	"github.com/pasarguard/node/pkg/speedcap"
)

const (
	speedCapFileEnv     = "XRAY_SPEED_CAP_FILE"
	apiInboundTag       = "API_INBOUND"
	speedCapPushTimeout = 10 * time.Second
)

const (
	speedCapUnknown int32 = iota
	speedCapSupported
	speedCapUnsupported
)

var ErrSpeedCapUnsupported = api.ErrSpeedCapUnsupported

var errSpeedCapCoreNotReady = errors.New("the xray API is not connected")

func (x *Xray) PushSpeedCaps(ctx context.Context, change speedcap.Change) error {
	if x.handler == nil {
		return errSpeedCapCoreNotReady
	}
	ctx, cancel := context.WithTimeout(ctx, speedCapPushTimeout)
	defer cancel()
	err := x.handler.SetUserSpeeds(ctx, apiInboundTag, change)
	switch {
	case err == nil:
		x.speedCapSupport.Store(speedCapSupported)
	case errors.Is(err, api.ErrSpeedCapUnsupported):
		if x.speedCapSupport.Swap(speedCapUnsupported) != speedCapUnsupported {
			log.Println("this xray core does not support per-user speed caps; the node keeps the caps stored but this core does not enforce them")
		}
	}
	return err
}

func (x *Xray) SupportsSpeedCaps() bool {
	return x.speedCapSupport.Load() == speedCapSupported
}

func (x *Xray) RefusesSpeedCaps() bool {
	return x.speedCapSupport.Load() == speedCapUnsupported
}

func (x *Xray) syncSpeedCaps(ctx context.Context) {
	if x.speedCaps == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, speedCapPushTimeout)
	defer cancel()
	if err := x.speedCaps.Sync(ctx, x.PushSpeedCaps); err != nil && !errors.Is(err, api.ErrSpeedCapUnsupported) {
		log.Printf("speed caps were not pushed to the started xray core, the next speed change pushes them again: %v", err)
	}
}
