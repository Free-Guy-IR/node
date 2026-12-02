package controller

import (
	"context"
	"errors"
	"log"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/pasarguard/node/backend/xray"
	"github.com/pasarguard/node/common"
	"github.com/pasarguard/node/pkg/speedcap"
)

const speedCapBackendName = "xray"

const speedCapLeaseExpireTimeout = 15 * time.Second

var (
	ErrSpeedCapNeedsXray       = status.Error(codes.Unimplemented, "per-user speed caps need the xray backend as this node's primary backend")
	ErrSpeedCapUnsupportedCore = status.Error(codes.Unimplemented, "the xray core on this node does not support per-user speed caps")
	errSpeedCapNoCore          = errors.New("no xray core is running on this node")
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
			Email:       entry.GetEmail(),
			Down:        entry.GetDownBps(),
			Up:          entry.GetUpBps(),
			Revision:    entry.GetRevision(),
			InboundTags: entry.GetInboundTags(),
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

func (c *Controller) armSpeedCapLease() {
	if c.speedCaps == nil || c.speedCapLease <= 0 {
		return
	}
	lease := c.speedCaps.ArmLease()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.leaseTimer != nil {
		c.leaseTimer.Stop()
	}
	c.armedLease = lease
	c.leaseTimer = time.AfterFunc(c.speedCapLease, func() { c.checkSpeedCapLease(lease, true) })
}

func (c *Controller) EndSpeedCapLease() {
	if c.speedCaps != nil {
		c.speedCaps.EndLease()
	}
}

func (c *Controller) renewSpeedCapLease(lease uint64, quiet bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.leaseTimer == nil || c.armedLease != lease {
		return
	}
	c.leaseTimer = time.AfterFunc(c.speedCapLease, func() { c.checkSpeedCapLease(lease, quiet) })
}

func (c *Controller) stopSpeedCapLease() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.leaseTimer != nil {
		c.leaseTimer.Stop()
		c.leaseTimer = nil
	}
}

func (c *Controller) checkSpeedCapLease(lease uint64, quietBefore bool) {
	quiet := time.Since(c.LastRequest()) >= c.speedCapLease/2
	if quiet || quietBefore {
		c.renewSpeedCapLease(lease, quiet)
		return
	}
	c.expireSpeedCapLease(lease)
}

func (c *Controller) expireSpeedCapLease(lease uint64) {
	c.lifecycleMu.RLock()
	defer c.lifecycleMu.RUnlock()

	push := func(context.Context, speedcap.Change) error { return errSpeedCapNoCore }
	c.mu.RLock()
	primary, primaryType := c.backend, c.primaryType
	c.mu.RUnlock()
	if capper, ok := primary.(speedCapBackend); ok && primaryType == common.BackendType_XRAY {
		push = capper.PushSpeedCaps
	}

	ctx, cancel := context.WithTimeout(context.Background(), speedCapLeaseExpireTimeout)
	defer cancel()
	ctx, done := c.userSyncs.track(ctx)
	defer done()
	expired, cleared, err := c.speedCaps.ExpireLease(ctx, lease, push)
	switch {
	case errors.Is(err, speedcap.ErrPersist):
		log.Printf("speed caps: the panel that holds the node was heard within half a lease before two lease checks in a row (every %s) and has sent no speed caps since its Start, but the node could not save the cleared set, so it keeps its stored caps and checks the lease again in %s: %v", c.speedCapLease, c.speedCapLease, err)
		c.renewSpeedCapLease(lease, false)
	case !expired:
	case err != nil:
		log.Printf("speed caps: the panel that holds the node was heard within half a lease before two lease checks in a row (every %s) and has sent no speed caps since its Start; cleared %d stored caps and tombstones, the core takes the empty set on its next push or start: %v", c.speedCapLease, cleared, err)
	default:
		log.Printf("speed caps: the panel that holds the node was heard within half a lease before two lease checks in a row (every %s) and has sent no speed caps since its Start; cleared %d stored caps and tombstones and the core holds none", c.speedCapLease, cleared)
	}
}
