package xray

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/pasarguard/node/backend"
	"github.com/pasarguard/node/backend/xray/api"
	"github.com/pasarguard/node/common"
)

func setupUserAccount(user *common.User) (settings api.ProxySettings, wireguardErr error) {
	if user.GetProxies().GetVmess() != nil {
		if vmessAccount, err := api.NewVmessAccount(user); err == nil {
			settings.Vmess = vmessAccount
		}
	}

	if user.GetProxies().GetVless() != nil {
		if vlessAccount, err := api.NewVlessAccount(user); err == nil {
			settings.Vless = vlessAccount
		}
	}

	if user.GetProxies().GetTrojan() != nil {
		settings.Trojan = api.NewTrojanAccount(user)
	}

	if user.GetProxies().GetShadowsocks() != nil {
		settings.Shadowsocks = api.NewShadowsocksTcpAccount(user)
		settings.Shadowsocks2022 = api.NewShadowsocksAccount(user)
	}

	if hasHysteriaAuth(user) {
		settings.Hysteria = api.NewHysteriaAccount(user)
	}

	settings.Masque = api.NewMasqueAccount(user)

	if user.GetProxies().GetWireguard().GetPublicKey() != "" {
		if wgAccount, err := api.NewWireguardAccount(user); err == nil {
			settings.Wireguard = wgAccount
		} else {
			wireguardErr = err
		}
	}

	return settings, wireguardErr
}

func wireguardInboundNetwork(address string) *net.IPNet {
	address = strings.TrimSpace(address)
	if _, network, err := net.ParseCIDR(address); err == nil {
		return network
	}
	ip := net.ParseIP(address)
	if ip == nil {
		return nil
	}
	if ipv4 := ip.To4(); ipv4 != nil {
		return &net.IPNet{IP: ipv4, Mask: net.CIDRMask(32, 32)}
	}
	return &net.IPNet{IP: ip, Mask: net.CIDRMask(128, 128)}
}

func (i *Inbound) wireguardAccountForInbound(account *api.WireguardAccount) (*api.WireguardAccount, bool) {
	addresses, hasAddress := i.Settings["address"]
	var interfaceNets []*net.IPNet
	switch values := addresses.(type) {
	case []any:
		for _, address := range values {
			if value, ok := address.(string); ok {
				if network := wireguardInboundNetwork(value); network != nil {
					interfaceNets = append(interfaceNets, network)
				}
			}
		}
	case []string:
		for _, address := range values {
			if network := wireguardInboundNetwork(address); network != nil {
				interfaceNets = append(interfaceNets, network)
			}
		}
	}

	allowed := make([]string, 0, len(account.AllowedIPs))
	for _, cidr := range account.AllowedIPs {
		_, peerNet, err := net.ParseCIDR(cidr)
		if err != nil {
			log.Printf("skipping wireguard user %s with invalid peer IP %s: %v", account.GetEmail(), cidr, err)
			return nil, false
		}
		if !hasAddress {
			allowed = append(allowed, cidr)
			continue
		}
		for _, pool := range interfaceNets {
			peerBits, _ := peerNet.Mask.Size()
			poolBits, _ := pool.Mask.Size()
			if len(peerNet.IP) == len(pool.IP) && pool.Contains(peerNet.IP) && peerBits >= poolBits {
				allowed = append(allowed, cidr)
				break
			}
		}
	}
	if len(allowed) == 0 {
		return nil, false
	}
	filtered := *account
	filtered.AllowedIPs = allowed
	return &filtered, true
}

func hasHysteriaAuth(user *common.User) bool {
	return user.GetProxies().GetHysteria().GetAuth() != ""
}

func inboundFlow(inbound *Inbound) string {
	if inbound == nil || inbound.Settings == nil {
		return ""
	}
	flow, _ := inbound.Settings["flow"].(string)
	return flow
}

func accountForAPI(inbound *Inbound, account api.Account) api.Account {
	vlessAccount, ok := account.(*api.VlessAccount)
	if !ok {
		return account
	}

	overrideFlow := inboundFlow(inbound)
	if overrideFlow == "" {
		return account
	}

	copy := *vlessAccount
	copy.Flow = overrideFlow
	return &copy
}

func checkShadowsocks2022(method string, account api.ShadowsocksAccount) api.ShadowsocksAccount {
	account.Password = common.EnsureBase64Password(account.Password, method)

	return account
}

func isActiveInbound(inbound *Inbound, inbounds []string, settings api.ProxySettings) (api.Account, bool) {
	if slices.Contains(inbounds, inbound.Tag) {
		switch inbound.Protocol {
		case Vless:
			if settings.Vless == nil {
				return nil, false
			}
			return settings.Vless, true

		case Vmess:
			if settings.Vmess == nil {
				return nil, false
			}
			return settings.Vmess, true

		case Trojan:
			if settings.Trojan == nil {
				return nil, false
			}
			return settings.Trojan, true

		case Shadowsocks:
			method, ok := inbound.Settings["method"].(string)
			if ok && strings.HasPrefix(method, "2022-blake3") {
				if settings.Shadowsocks2022 == nil {
					return nil, false
				}
				account := checkShadowsocks2022(method, *settings.Shadowsocks2022)

				return &account, true
			}
			if settings.Shadowsocks == nil {
				return nil, false
			}
			return settings.Shadowsocks, true

		case Hysteria:
			if settings.Hysteria == nil {
				return nil, false
			}
			return settings.Hysteria, true

		case Masque:
			if settings.Masque == nil {
				return nil, false
			}
			return settings.Masque, true

		case Wireguard:
			if settings.Wireguard == nil {
				return nil, false
			}
			account, ok := inbound.wireguardAccountForInbound(settings.Wireguard)
			if !ok {
				return nil, false
			}
			return account, true
		}
	}
	return nil, false
}

func revokeInboundUser(ctx context.Context, handler *api.XrayHandler, inbound *Inbound, email string) error {
	tag := inbound.Tag
	err := handler.RevokeInboundUser(ctx, tag, email)
	if errors.Is(err, api.ErrRevokeUnsupported) {
		err = handler.RemoveInboundUser(ctx, tag, email)
		if err == nil {
			inbound.markUnrevoked()
			return nil
		}
		if api.IsAbsentUser(err, email) {
			return nil
		}
		return fmt.Errorf("remove %s from %s: %w", email, tag, err)
	}
	if err == nil || api.IsAbsentUser(err, email) {
		return nil
	}
	_ = handler.RemoveInboundUser(ctx, tag, email)
	return fmt.Errorf("revoke %s on %s: %w", email, tag, err)
}

func (x *Xray) lockSync(ctx context.Context) (func(), error) {
	locked := make(chan struct{})
	go func() {
		x.syncMu.Lock()
		close(locked)
	}()

	select {
	case <-locked:
	case <-ctx.Done():
		go func() {
			<-locked
			x.syncMu.Unlock()
		}()
		return nil, ctx.Err()
	}

	if x.syncEntered != nil {
		x.syncEntered(ctx)
	}
	return x.syncMu.Unlock, nil
}

type userSync struct {
	cancel   context.CancelCauseFunc
	progress atomic.Int64
	aborted  bool
}

type syncHolderKey struct{}

var errSyncAbortedForRestart = errors.New("user sync cancelled so a health restart can recover the core")

func noteCoreProgress(ctx context.Context) {
	if holder, ok := ctx.Value(syncHolderKey{}).(*userSync); ok {
		holder.progress.Store(time.Now().UnixNano())
	}
}

func abortedForRestart(ctx context.Context) bool {
	return errors.Is(context.Cause(ctx), errSyncAbortedForRestart)
}

func (x *Xray) lockUserSync(ctx context.Context) (context.Context, func(), error) {
	unlock, err := x.lockSync(ctx)
	if err != nil {
		return nil, nil, err
	}
	if err := ctx.Err(); err != nil {
		unlock()
		return nil, nil, err
	}

	abortParent := backend.SyncAbort(ctx)
	if abortParent == nil {
		abortParent = context.Background()
	}
	abort, cancelAbort := context.WithCancelCause(abortParent)
	syncCtx, cancelSync := context.WithCancelCause(backend.WithSyncAbort(ctx, abort))

	holder := &userSync{}
	holder.progress.Store(time.Now().UnixNano())
	holder.cancel = func(cause error) {
		cancelSync(cause)
		cancelAbort(cause)
	}
	syncCtx = context.WithValue(syncCtx, syncHolderKey{}, holder)

	x.holderMu.Lock()
	x.syncHolder = holder
	x.holderMu.Unlock()

	return syncCtx, func() {
		x.holderMu.Lock()
		if x.syncHolder == holder {
			x.syncHolder = nil
		}
		x.holderMu.Unlock()
		cancelSync(nil)
		cancelAbort(nil)
		unlock()
	}, nil
}

func (x *Xray) stuckSyncLimit() time.Duration {
	if x.stuckGrace > 0 {
		return x.stuckGrace
	}
	return defaultStuckGrace
}

func (x *Xray) abortStuckUserSync() bool {
	x.holderMu.Lock()
	defer x.holderMu.Unlock()

	holder := x.syncHolder
	if holder == nil || holder.aborted {
		return false
	}
	idle := time.Since(time.Unix(0, holder.progress.Load()))
	if idle < x.stuckSyncLimit() {
		return false
	}
	holder.aborted = true
	log.Printf("a user sync made no core progress for %s while the core waits for a health restart, cancelling it", idle.Round(time.Second))
	holder.cancel(errSyncAbortedForRestart)
	return true
}

func (x *Xray) lockSyncForRestart() (func(), bool) {
	locked := make(chan func(), 1)
	go func() {
		unlock, _ := x.lockSync(context.Background())
		locked <- unlock
	}()

	ticker := time.NewTicker(stuckSyncPoll)
	defer ticker.Stop()
	aborted := false
	for {
		select {
		case unlock := <-locked:
			return unlock, aborted
		case <-ticker.C:
			if x.abortStuckUserSync() {
				aborted = true
			}
		}
	}
}

func pushAccount(ctx context.Context, handler *api.XrayHandler, inbound *Inbound, account api.Account, step coreStep) error {
	if step == coreUnchanged {
		return nil
	}

	var revokeErr error
	if step == coreReplace {
		revokeErr = releaseAccount(ctx, handler, inbound, account)
		if addLeavesStaleWireguardPeer(inbound, revokeErr) {
			inbound.markUnsettled(account.GetEmail())
			return revokeErr
		}
	}
	return addAccount(ctx, handler, inbound, account, revokeErr)
}

func addLeavesStaleWireguardPeer(inbound *Inbound, revokeErr error) bool {
	return revokeErr != nil && inbound.Protocol == Wireguard
}

func releaseAccount(ctx context.Context, handler *api.XrayHandler, inbound *Inbound, account api.Account) error {
	err := revokeInboundUser(ctx, handler, inbound, account.GetEmail())
	noteCoreProgress(ctx)
	return err
}

func pushAccounts(ctx context.Context, handler *api.XrayHandler, inbound *Inbound, accounts []api.Account, steps []coreStep) []error {
	revokeErrs := make([]error, len(accounts))
	for index, account := range accounts {
		if steps[index] == coreReplace {
			revokeErrs[index] = releaseAccount(ctx, handler, inbound, account)
		}
	}
	var failures []error
	for index, account := range accounts {
		if steps[index] == coreUnchanged {
			continue
		}
		if addLeavesStaleWireguardPeer(inbound, revokeErrs[index]) {
			inbound.markUnsettled(account.GetEmail())
			failures = append(failures, revokeErrs[index])
			continue
		}
		if err := addAccount(ctx, handler, inbound, account, revokeErrs[index]); err != nil {
			failures = append(failures, err)
		}
	}
	return failures
}

func addAccount(ctx context.Context, handler *api.XrayHandler, inbound *Inbound, account api.Account, revokeErr error) error {
	email := account.GetEmail()
	err := handler.AddInboundUser(ctx, inbound.Tag, accountForAPI(inbound, account))
	noteCoreProgress(ctx)
	if err != nil {
		if abortedForRestart(ctx) {
			inbound.markUnsettled(email)
		} else {
			inbound.dropAccount(email)
		}
		return errors.Join(revokeErr, err)
	}
	if revokeErr != nil {
		inbound.markUnsettled(email)
		return revokeErr
	}
	inbound.settle(email)
	return nil
}

func revokeLeavingUser(ctx context.Context, handler *api.XrayHandler, inbound *Inbound, email string) error {
	err := revokeInboundUser(ctx, handler, inbound, email)
	noteCoreProgress(ctx)
	if err != nil {
		inbound.markUnsettled(email)
		return err
	}
	inbound.settle(email)
	return nil
}

func (x *Xray) SyncUser(ctx context.Context, user *common.User) error {
	ctx, unlock, err := x.lockUserSync(ctx)
	if err != nil {
		return err
	}
	defer unlock()

	return x.reportRejections(x.syncUserLocked(ctx, user))
}

func (x *Xray) syncUserLocked(ctx context.Context, user *common.User) error {
	proxySetting, wireguardErr := setupUserAccount(user)

	handler := x.handler
	inbounds := x.config.InboundConfigs
	rejections := &backend.Rejections{}

	var errMessage strings.Builder

	userInbounds := user.GetInbounds()

	for _, inbound := range inbounds {
		if inbound.exclude {
			continue
		}

		if wireguardErr != nil && inbound.Protocol == Wireguard && slices.Contains(userInbounds, inbound.Tag) {
			invalid := fmt.Errorf("wireguard user %s on inbound %s: %w", user.GetEmail(), inbound.Tag, wireguardErr)
			log.Println(invalid)
			errMessage.WriteString("\n" + invalid.Error())
			continue
		}

		var err error
		account, isActive := isActiveInbound(inbound, userInbounds, proxySetting)
		account, isActive = inbound.admitUser(user.GetEmail(), account, isActive, rejections)
		switch {
		case isActive:
			err = pushAccount(ctx, handler, inbound, account, inbound.stageAccount(account))
		case inbound.stageRemoval(user.GetEmail()):
			err = revokeLeavingUser(ctx, handler, inbound, user.GetEmail())
		}
		if err != nil {
			log.Println(err)
			errMessage.WriteString("\n" + err.Error())
		}
	}

	if err := promoteWaiting(ctx, handler, inbounds); err != nil {
		log.Println(err)
		errMessage.WriteString("\n" + err.Error())
	}

	if errMessage.String() != "" {
		return rejections.Join(errors.New("failed to add user:" + errMessage.String()))
	}
	return rejections.Join(nil)
}

func (x *Xray) SyncUsers(ctx context.Context, users []*common.User) error {
	ctx, unlock, err := x.lockUserSync(ctx)
	if err != nil {
		return err
	}
	defer unlock()

	candidate, err := x.config.Clone()
	if err != nil {
		return err
	}

	rejections := candidate.syncUsers(users)
	if x.config.servesSameUsers(candidate) && x.coreAnswers(ctx) {
		x.setConfig(candidate)
		return x.reportRejections(rejections.Join(nil))
	}
	return x.reportRejections(rejections.Join(x.applyConfigWithRestart(ctx, candidate)))
}

func (x *Xray) applyConfigWithRestart(ctx context.Context, candidate *Config) error {
	previous := x.config

	if err := x.restartCoreWithConfig(candidate); err != nil {
		if restoreErr := x.restorePreviousConfig(previous); restoreErr != nil {
			return fmt.Errorf("%w; failed to restore previous xray config: %v", err, restoreErr)
		}
		return err
	}
	noteCoreProgress(ctx)

	readyCtx, cancel := backend.DetachFromCaller(ctx, x.fullSyncReadyLimit())
	defer cancel()
	if err := x.checkXrayStatus(readyCtx); err != nil {
		if restoreErr := x.restorePreviousConfig(previous); restoreErr != nil {
			return fmt.Errorf("%w; failed to restore previous xray config: %v", err, restoreErr)
		}
		return err
	}

	x.setConfig(candidate)
	return nil
}

func (x *Xray) restorePreviousConfig(previous *Config) error {
	if previous == nil {
		return errors.New("previous xray config is nil")
	}

	log.Println("restoring previous xray config after failed restart")
	if err := x.restartCoreWithConfig(previous); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), x.restoreReadyLimit())
	defer cancel()
	if err := x.checkXrayStatus(ctx); err != nil {
		return err
	}

	x.setConfig(previous)
	return nil
}

func (x *Xray) UpdateUsers(ctx context.Context, users []*common.User) error {
	ctx, unlock, err := x.lockUserSync(ctx)
	if err != nil {
		return err
	}
	defer unlock()

	return x.reportRejections(x.updateUsersLocked(ctx, users))
}

func (x *Xray) updateUsersLocked(ctx context.Context, users []*common.User) error {
	handler := x.handler
	inboundByTag, updates := x.config.buildInboundUpdates(users)
	rejections := &backend.Rejections{}
	var errMessage strings.Builder

	for tag, update := range updates {
		removeEmails := make([]string, 0, len(update.removeEmailSet))
		for email := range update.removeEmailSet {
			removeEmails = append(removeEmails, email)
		}

		inbound := inboundByTag[tag]
		update.accounts, removeEmails = inbound.admit(update.accounts, removeEmails, rejections)
		steps, leaving := inbound.stageUpdate(update.accounts, removeEmails)

		for _, email := range leaving {
			if err := revokeLeavingUser(ctx, handler, inbound, email); err != nil {
				log.Println(err)
				errMessage.WriteString("\n" + err.Error())
			}
		}

		for _, err := range pushAccounts(ctx, handler, inbound, update.accounts, steps) {
			log.Println(err)
			errMessage.WriteString("\n" + err.Error())
		}
	}

	if err := promoteWaiting(ctx, handler, x.config.InboundConfigs); err != nil {
		log.Println(err)
		errMessage.WriteString("\n" + err.Error())
	}

	if errMessage.String() != "" {
		return rejections.Join(errors.New("failed to update users:" + errMessage.String()))
	}

	return rejections.Join(nil)
}

func (x *Xray) UpdateUsersAndRestart(ctx context.Context, users []*common.User) error {
	ctx, unlock, err := x.lockUserSync(ctx)
	if err != nil {
		return err
	}
	defer unlock()

	candidate, err := x.config.Clone()
	if err != nil {
		return err
	}

	rejections := candidate.updateUsers(users)
	return x.reportRejections(rejections.Join(x.applyConfigWithRestart(ctx, candidate)))
}
