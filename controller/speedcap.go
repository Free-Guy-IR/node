package controller

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/pasarguard/node/backend/xray"
	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/pkg/speedcap"
)

const speedCapBackendName = "xray"

var (
	ErrSpeedCapNeedsXray       = status.Error(codes.Unimplemented, "per-user speed caps need the xray backend as this node's primary backend")
	ErrSpeedCapUnsupportedCore = status.Error(codes.Unimplemented, "the xray core on this node does not support per-user speed caps")
)

type speedCapBackend interface {
	PushSpeedCaps(context.Context, speedcap.Change) error
	SupportsSpeedCaps() bool
	RefusesSpeedCaps() bool
}

func speedRequest(request *common.SetUserSpeedsRequest) speedcap.Request {
	entries := make([]speedcap.Entry, 0, len(request.GetEntries()))
	for _, entry := range request.GetEntries() {
		entries = append(entries, speedcap.Entry{
			Email:    entry.GetEmail(),
			Down:     entry.GetDownBps(),
			Up:       entry.GetUpBps(),
			Revision: entry.GetRevision(),
		})
	}
	return speedcap.Request{Entries: entries, ReplaceAll: request.GetReplaceAll(), Snapshot: request.GetSnapshotRevision()}
}

func speedResponse(outcome speedcap.Outcome) *common.SetUserSpeedsResponse {
	response := &common.SetUserSpeedsResponse{HighWater: outcome.HighWater, Stale: outcome.Stale}
	for _, rejection := range outcome.Rejected {
		response.Rejected = append(response.Rejected, &common.SpeedRejection{
			Email:   rejection.Email,
			Backend: speedCapBackendName,
			Reason:  rejection.Reason,
		})
	}
	return response
}

func (c *Controller) ApplyUserSpeeds(ctx context.Context, request *common.SetUserSpeedsRequest) (*common.SetUserSpeedsResponse, error) {
	c.lifecycleMu.RLock()
	defer c.lifecycleMu.RUnlock()

	c.mu.RLock()
	primary, primaryType := c.backend, c.primaryType
	c.mu.RUnlock()
	if primary == nil {
		return nil, ErrBackendNotInitialized
	}
	capper, ok := primary.(speedCapBackend)
	if !ok || primaryType != common.BackendType_XRAY {
		return nil, ErrSpeedCapNeedsXray
	}
	if capper.RefusesSpeedCaps() {
		return nil, ErrSpeedCapUnsupportedCore
	}

	ctx, done := c.userSyncs.track(ctx)
	defer done()

	outcome, err := c.speedCaps.Apply(ctx, speedRequest(request), capper.PushSpeedCaps)
	switch {
	case err == nil:
		return speedResponse(outcome), nil
	case errors.Is(err, xray.ErrSpeedCapUnsupported):
		return nil, ErrSpeedCapUnsupportedCore
	case errors.Is(err, speedcap.ErrPersist):
		return nil, status.Error(codes.Internal, err.Error())
	default:
		return nil, status.Errorf(codes.Unavailable, "the speed caps are stored on the node but the xray core did not take them yet: %v", err)
	}
}
