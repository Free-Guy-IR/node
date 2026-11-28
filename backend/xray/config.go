package xray

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"net"
	"net/netip"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/pasarguard/node/backend"
	"github.com/pasarguard/node/backend/xray/api"
	"github.com/pasarguard/node/common"

	"github.com/xtls/xray-core/infra/conf"
)

type Protocol string

const (
	Vmess       = "vmess"
	Vless       = "vless"
	Trojan      = "trojan"
	Shadowsocks = "shadowsocks"
	Hysteria    = "hysteria"
	Masque      = "masque"
	Wireguard   = "wireguard"
)

var userProtocols = []string{Vmess, Vless, Trojan, Shadowsocks, Hysteria, Masque, Wireguard}

type Config struct {
	LogConfig        *conf.LogConfig    `json:"log"`
	RouterConfig     *conf.RouterConfig `json:"routing"`
	DNSConfig        map[string]any     `json:"dns"`
	InboundConfigs   []*Inbound         `json:"inbounds"`
	OutboundConfigs  any                `json:"outbounds"`
	Policy           *conf.PolicyConfig `json:"policy"`
	API              *conf.APIConfig    `json:"api"`
	Metrics          map[string]any     `json:"metrics,omitempty"`
	Stats            Stats              `json:"stats"`
	Reverse          map[string]any     `json:"reverse,omitempty"`
	FakeDNS          map[string]any     `json:"fakeDns,omitempty"`
	Observatory      map[string]any     `json:"observatory,omitempty"`
	BurstObservatory map[string]any     `json:"burstObservatory,omitempty"`
}

type Inbound struct {
	Tag            string         `json:"tag"`
	Listen         string         `json:"listen,omitempty"`
	Port           any            `json:"port,omitempty"`
	Protocol       string         `json:"protocol"`
	Settings       map[string]any `json:"settings"`
	StreamSettings map[string]any `json:"streamSettings,omitempty"`
	Sniffing       any            `json:"sniffing,omitempty"`
	Allocation     map[string]any `json:"allocate,omitempty"`
	mu             sync.RWMutex
	exclude        bool
	clients        map[string]api.Account // Runtime-only map: email -> account (never serialized)
	unsettled      map[string]struct{}
	waiting        map[string]api.Account
	unrevoked      bool
}

func lastEntryPerEmail(users []*common.User) []*common.User {
	index := make(map[string]int, len(users))
	unique := make([]*common.User, 0, len(users))
	for _, user := range users {
		if i, seen := index[user.GetEmail()]; seen {
			unique[i] = user
			continue
		}
		index[user.GetEmail()] = len(unique)
		unique = append(unique, user)
	}
	return unique
}

func (c *Config) syncUsers(users []*common.User) *backend.Rejections {
	users = lastEntryPerEmail(users)
	rejections := &backend.Rejections{}
	for _, i := range c.InboundConfigs {
		if i.exclude {
			continue
		}
		incumbents := i.credentialHolders()
		i.syncUsers(users)
		i.settleCredentials(incumbents, nil, false, rejections)
	}
	return rejections
}

type inboundUpdate struct {
	accounts       []api.Account
	removeEmailSet map[string]struct{}
}

func (c *Config) buildInboundUpdates(users []*common.User) (map[string]*Inbound, map[string]*inboundUpdate) {
	inboundByTag := make(map[string]*Inbound)
	for _, inbound := range c.InboundConfigs {
		if inbound.exclude {
			continue
		}
		inboundByTag[inbound.Tag] = inbound
	}

	updates := make(map[string]*inboundUpdate, len(inboundByTag))
	for tag := range inboundByTag {
		updates[tag] = &inboundUpdate{
			removeEmailSet: make(map[string]struct{}),
		}
	}

	for _, user := range lastEntryPerEmail(users) {
		settings, _ := setupUserAccount(user)
		userInbounds := user.GetInbounds()
		userEmail := user.GetEmail()

		for tag, inbound := range inboundByTag {
			account, isActive := isActiveInbound(inbound, userInbounds, settings)
			update := updates[tag]
			if isActive {
				update.accounts = append(update.accounts, account)
			} else {
				update.removeEmailSet[userEmail] = struct{}{}
			}
		}
	}

	for _, update := range updates {
		slices.SortFunc(update.accounts, func(a, b api.Account) int {
			return strings.Compare(a.GetEmail(), b.GetEmail())
		})
	}

	return inboundByTag, updates
}

func (c *Config) updateUsers(users []*common.User) *backend.Rejections {
	rejections := &backend.Rejections{}
	inboundByTag, updates := c.buildInboundUpdates(users)
	for tag, inbound := range inboundByTag {
		update := updates[tag]
		removeEmails := make([]string, 0, len(update.removeEmailSet))
		for email := range update.removeEmailSet {
			removeEmails = append(removeEmails, email)
		}
		incumbents := inbound.credentialHolders()
		inbound.updateUsers(update.accounts, removeEmails)
		inbound.settleCredentials(incumbents, removeEmails, true, rejections)
	}
	return rejections
}

func (i *Inbound) syncUsers(users []*common.User) {
	i.mu.Lock()
	defer i.mu.Unlock()

	// Clear existing clients map
	i.clients = make(map[string]api.Account)

	switch i.Protocol {
	case Vmess:
		for _, user := range users {
			if user.GetProxies().GetVmess() == nil {
				continue
			}
			if slices.Contains(user.Inbounds, i.Tag) {
				account, err := api.NewVmessAccount(user)
				if err != nil {
					log.Println("error for user", user.GetEmail(), ":", err)
					continue
				}
				i.clients[user.GetEmail()] = account
			}
		}

	case Vless:
		for _, user := range users {
			if user.GetProxies().GetVless() == nil {
				continue
			}
			if slices.Contains(user.Inbounds, i.Tag) {
				account, err := api.NewVlessAccount(user)
				if err != nil {
					log.Println("error for user", user.GetEmail(), ":", err)
					continue
				}
				i.clients[user.GetEmail()] = account
			}
		}

	case Trojan:
		for _, user := range users {
			if user.GetProxies().GetTrojan() == nil {
				continue
			}
			if slices.Contains(user.Inbounds, i.Tag) {
				i.clients[user.GetEmail()] = api.NewTrojanAccount(user)
			}
		}

	case Shadowsocks:
		method, methodOk := i.Settings["method"].(string)
		if methodOk && strings.HasPrefix(method, "2022-blake3") {
			for _, user := range users {
				if user.GetProxies().GetShadowsocks() == nil {
					continue
				}
				if slices.Contains(user.Inbounds, i.Tag) {
					account := api.NewShadowsocksAccount(user)
					newAccount := checkShadowsocks2022(method, *account)
					i.clients[user.GetEmail()] = &newAccount
				}
			}
		} else {
			for _, user := range users {
				if user.GetProxies().GetShadowsocks() == nil {
					continue
				}
				if slices.Contains(user.Inbounds, i.Tag) {
					i.clients[user.GetEmail()] = api.NewShadowsocksTcpAccount(user)
				}
			}
		}

	case Hysteria:
		for _, user := range users {
			if !hasHysteriaAuth(user) {
				continue
			}
			if slices.Contains(user.Inbounds, i.Tag) {
				i.clients[user.GetEmail()] = api.NewHysteriaAccount(user)
			}
		}

	case Masque:
		for _, user := range users {
			if !slices.Contains(user.Inbounds, i.Tag) {
				continue
			}
			if account := api.NewMasqueAccount(user); account != nil {
				i.clients[user.GetEmail()] = account
			}
		}

	case Wireguard:
		for _, user := range users {
			if user.GetProxies().GetWireguard().GetPublicKey() == "" {
				continue
			}
			if slices.Contains(user.Inbounds, i.Tag) {
				account, err := api.NewWireguardAccount(user)
				if err != nil {
					log.Println("error for user", user.GetEmail(), ":", err)
					continue
				}
				if filtered, ok := i.wireguardAccountForInbound(account); ok {
					i.clients[filtered.GetEmail()] = filtered
				}
			}
		}
	}
}

func (i *Inbound) updateUser(account api.Account) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.storeLocked(account)
}

func (i *Inbound) storeLocked(account api.Account) {
	if i.clients == nil {
		i.clients = make(map[string]api.Account)
	}

	email := account.GetEmail()
	switch a := account.(type) {
	case *api.VmessAccount:
		i.clients[email] = a

	case *api.VlessAccount:
		i.clients[email] = a

	case *api.TrojanAccount:
		i.clients[email] = a

	case *api.ShadowsocksTcpAccount:
		i.clients[email] = a

	case *api.ShadowsocksAccount:
		method, ok := i.Settings["method"].(string)
		if ok {
			na := checkShadowsocks2022(method, *a)
			i.clients[email] = &na
		} else {
			i.clients[email] = a
		}

	case *api.HysteriaAccount:
		i.clients[email] = a

	case *api.MasqueAccount:
		i.clients[email] = a

	case *api.WireguardAccount:
		i.clients[email] = a
	}
}

func (i *Inbound) updateUsers(accounts []api.Account, removeEmails []string) {
	i.mu.Lock()
	defer i.mu.Unlock()

	if i.clients == nil {
		i.clients = make(map[string]api.Account)
	}

	switch i.Protocol {
	case Vmess:
		for _, account := range accounts {
			if a, ok := account.(*api.VmessAccount); ok {
				i.clients[account.GetEmail()] = a
			}
		}

	case Vless:
		for _, account := range accounts {
			if a, ok := account.(*api.VlessAccount); ok {
				i.clients[account.GetEmail()] = a
			}
		}

	case Trojan:
		for _, account := range accounts {
			if a, ok := account.(*api.TrojanAccount); ok {
				i.clients[account.GetEmail()] = a
			}
		}

	case Shadowsocks:
		method, methodOk := i.Settings["method"].(string)
		if methodOk && strings.HasPrefix(method, "2022-blake3") {
			for _, account := range accounts {
				if a, ok := account.(*api.ShadowsocksAccount); ok {
					newAccount := checkShadowsocks2022(method, *a)
					i.clients[account.GetEmail()] = &newAccount
				}
			}
		} else {
			for _, account := range accounts {
				if a, ok := account.(*api.ShadowsocksTcpAccount); ok {
					i.clients[account.GetEmail()] = a
				}
			}
		}

	case Hysteria:
		for _, account := range accounts {
			if a, ok := account.(*api.HysteriaAccount); ok {
				i.clients[account.GetEmail()] = a
			}
		}

	case Masque:
		for _, account := range accounts {
			if a, ok := account.(*api.MasqueAccount); ok {
				i.clients[account.GetEmail()] = a
			}
		}

	case Wireguard:
		for _, account := range accounts {
			if a, ok := account.(*api.WireguardAccount); ok {
				i.clients[account.GetEmail()] = a
			}
		}
	}

	for _, email := range removeEmails {
		delete(i.clients, email)
	}
}

type coreStep int

const (
	coreUnchanged coreStep = iota
	coreAdd
	coreReplace
)

func (i *Inbound) stageAccount(account api.Account) coreStep {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.stageAccountLocked(account)
}

func (i *Inbound) stageAccountLocked(account api.Account) coreStep {
	email := account.GetEmail()
	current, held := i.clients[email]
	_, unsettled := i.unsettled[email]
	i.storeLocked(account)

	switch {
	case unsettled:
		return coreReplace
	case !held:
		return coreAdd
	case reflect.DeepEqual(accountForAPI(i, current), accountForAPI(i, i.clients[email])):
		return coreUnchanged
	}
	return coreReplace
}

func (i *Inbound) stageRemoval(email string) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.stageRemovalLocked(email)
}

func (i *Inbound) stageRemovalLocked(email string) bool {
	_, held := i.clients[email]
	_, unsettled := i.unsettled[email]
	delete(i.clients, email)
	return held || unsettled
}

func (i *Inbound) stageUpdate(accounts []api.Account, removeEmails []string) ([]coreStep, []string) {
	i.mu.Lock()
	defer i.mu.Unlock()

	leaving := make([]string, 0, len(removeEmails))
	for _, email := range removeEmails {
		if i.stageRemovalLocked(email) {
			leaving = append(leaving, email)
		}
	}

	steps := make([]coreStep, len(accounts))
	for index, account := range accounts {
		steps[index] = i.stageAccountLocked(account)
	}
	return steps, leaving
}

func (i *Inbound) dropAccount(email string) {
	i.mu.Lock()
	defer i.mu.Unlock()

	delete(i.clients, email)
	i.markUnsettledLocked(email)
}

func (i *Inbound) markUnsettled(email string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.markUnsettledLocked(email)
}

func (i *Inbound) markUnsettledLocked(email string) {
	if i.unsettled == nil {
		i.unsettled = make(map[string]struct{})
	}
	i.unsettled[email] = struct{}{}
}

func (i *Inbound) markUnrevoked() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.unrevoked = true
}

func (i *Inbound) settle(email string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	delete(i.unsettled, email)
}

func (i *Inbound) removeUser(email string) {
	i.mu.Lock()
	defer i.mu.Unlock()

	if i.clients != nil {
		delete(i.clients, email)
	}
}

func (c *Config) servesSameUsers(next *Config) bool {
	if len(c.InboundConfigs) != len(next.InboundConfigs) {
		return false
	}
	for index, inbound := range c.InboundConfigs {
		if !inbound.servesSameUsers(next.InboundConfigs[index]) {
			return false
		}
	}
	return true
}

func (i *Inbound) servesSameUsers(next *Inbound) bool {
	i.mu.RLock()
	defer i.mu.RUnlock()
	next.mu.RLock()
	defer next.mu.RUnlock()

	if i.Tag != next.Tag || i.exclude != next.exclude || i.unrevoked || len(i.unsettled) != 0 || len(i.clients) != len(next.clients) {
		return false
	}
	for email, account := range i.clients {
		held, ok := next.clients[email]
		if !ok || !reflect.DeepEqual(account, held) {
			return false
		}
	}
	return true
}

func (i *Inbound) accountsByEmailLocked() []api.Account {
	emails := slices.Sorted(maps.Keys(i.clients))
	accounts := make([]api.Account, 0, len(emails))
	for _, email := range emails {
		accounts = append(accounts, i.clients[email])
	}
	return accounts
}

type Stats struct{}

var shadowsocks2022PlaceholderKey = func() string {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return base64.StdEncoding.EncodeToString(key)
}()

func shadowsocks2022Placeholder(inbound *Inbound) *api.ShadowsocksAccount {
	method, _ := inbound.Settings["method"].(string)
	if inbound.Protocol != Shadowsocks || !strings.HasPrefix(method, "2022-blake3-aes") {
		return nil
	}
	return &api.ShadowsocksAccount{
		BaseAccount: api.BaseAccount{Email: "pasarguard-placeholder"},
		Password:    common.EnsureBase64Password(shadowsocks2022PlaceholderKey, method),
	}
}

func typedAccounts[T api.Account](accounts []api.Account) []T {
	typed := make([]T, 0, len(accounts))
	for _, account := range accounts {
		if match, ok := account.(T); ok {
			typed = append(typed, cloneAccount(match).(T))
		}
	}
	return typed
}

func (i *Inbound) wireClientsLocked() (any, bool) {
	if len(i.clients) == 0 {
		if placeholder := shadowsocks2022Placeholder(i); placeholder != nil {
			return []*api.ShadowsocksAccount{placeholder}, true
		}
		return []any{}, true
	}

	accounts := i.accountsByEmailLocked()
	switch i.Protocol {
	case Vmess:
		return typedAccounts[*api.VmessAccount](accounts), true
	case Vless:
		return typedAccounts[*api.VlessAccount](accounts), true
	case Trojan:
		return typedAccounts[*api.TrojanAccount](accounts), true
	case Shadowsocks:
		if method, _ := i.Settings["method"].(string); strings.HasPrefix(method, "2022-blake3") {
			return typedAccounts[*api.ShadowsocksAccount](accounts), true
		}
		return typedAccounts[*api.ShadowsocksTcpAccount](accounts), true
	case Hysteria:
		return typedAccounts[*api.HysteriaAccount](accounts), true
	case Masque:
		return typedAccounts[*api.MasqueAccount](accounts), true
	case Wireguard:
		return typedAccounts[*api.WireguardAccount](accounts), true
	}
	return nil, false
}

func (i *Inbound) wireClientsKey() string {
	if i.Protocol == Wireguard {
		return "peers"
	}
	return "clients"
}

func (i *Inbound) snapshotLocked() *Inbound {
	snapshot := &Inbound{
		Tag:            i.Tag,
		Listen:         i.Listen,
		Port:           i.Port,
		Protocol:       i.Protocol,
		Settings:       i.Settings,
		StreamSettings: i.StreamSettings,
		Sniffing:       i.Sniffing,
		Allocation:     i.Allocation,
	}
	if i.exclude {
		return snapshot
	}

	settings := maps.Clone(i.Settings)
	if settings == nil {
		settings = make(map[string]any)
	}
	if clients, ok := i.wireClientsLocked(); ok {
		settings[i.wireClientsKey()] = clients
	}
	snapshot.Settings = settings
	return snapshot
}

func wireLogConfig(logConfig *conf.LogConfig) *conf.LogConfig {
	wire := conf.LogConfig{LogLevel: "info"}
	if logConfig != nil {
		wire = *logConfig
	}
	wire.AccessLog = ""
	wire.ErrorLog = ""
	return &wire
}

func (c *Config) snapshot() *Config {
	snapshot := *c
	snapshot.LogConfig = wireLogConfig(c.LogConfig)
	snapshot.InboundConfigs = make([]*Inbound, 0, len(c.InboundConfigs))

	for _, i := range c.InboundConfigs {
		i.mu.RLock()
	}
	for _, i := range c.InboundConfigs {
		snapshot.InboundConfigs = append(snapshot.InboundConfigs, i.snapshotLocked())
	}
	for _, i := range c.InboundConfigs {
		i.mu.RUnlock()
	}

	return &snapshot
}

func (c *Config) ToBytes() ([]byte, error) {
	snapshot := c.snapshot()
	snapshot.RouterConfig, snapshot.OutboundConfigs = c.privateTargetRendering()
	return json.Marshal(snapshot)
}

func filterRules(rules []json.RawMessage, apiTag string) ([]json.RawMessage, error) {
	if rules == nil {
		rules = []json.RawMessage{}
	}

	filtered := make([]json.RawMessage, 0, len(rules))
	for _, raw := range rules {
		var obj map[string]any
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, fmt.Errorf("invalid JSON in rule: %w", err)
		}

		// Check if outboundTag exists and matches apiTag
		if outboundTagValue, ok := obj["outboundTag"].(string); ok && outboundTagValue == apiTag {
			continue
		}
		if ruleTagValue, ok := obj["ruleTag"].(string); ok && nodeGuardRuleTag(ruleTagValue) {
			continue
		}

		filtered = append(filtered, raw)
	}

	return filtered, nil
}

var privateCIDRs = []string{
	"0.0.0.0/8",
	"10.0.0.0/8",
	"100.64.0.0/10",
	"127.0.0.0/8",
	"169.254.0.0/16",
	"172.16.0.0/12",
	"192.0.0.0/24",
	"192.168.0.0/16",
	"198.18.0.0/15",
	"224.0.0.0/4",
	"240.0.0.0/4",
	"::/128",
	"::1/128",
	"fc00::/7",
	"fe80::/10",
}

func replaceGeoIPPrivate(values any) (any, bool) {
	list, ok := values.([]any)
	if !ok {
		return values, false
	}

	updated := make([]any, 0, len(list)+len(privateCIDRs))
	changed := false
	for _, entry := range list {
		s, strOK := entry.(string)
		if strOK && strings.EqualFold(s, "geoip:private") {
			for _, cidr := range privateCIDRs {
				updated = append(updated, cidr)
			}
			changed = true
			continue
		}
		updated = append(updated, entry)
	}

	if !changed {
		return values, false
	}

	return updated, true
}

func normalizeGeoIPPrivateRules(rules []json.RawMessage) ([]json.RawMessage, error) {
	if rules == nil {
		return []json.RawMessage{}, nil
	}

	normalized := make([]json.RawMessage, 0, len(rules))
	for _, raw := range rules {
		var obj map[string]any
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, fmt.Errorf("invalid JSON in rule: %w", err)
		}

		ruleChanged := false
		if ip, ok := obj["ip"]; ok {
			newIP, changed := replaceGeoIPPrivate(ip)
			if changed {
				obj["ip"] = newIP
				ruleChanged = true
			}
		}

		if source, ok := obj["source"]; ok {
			newSource, changed := replaceGeoIPPrivate(source)
			if changed {
				obj["source"] = newSource
				ruleChanged = true
			}
		}

		if !ruleChanged {
			normalized = append(normalized, raw)
			continue
		}

		rawBytes, err := json.Marshal(obj)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal normalized rule: %w", err)
		}
		normalized = append(normalized, json.RawMessage(rawBytes))
	}

	return normalized, nil
}

// canonicalAPIServices maps a lowercased service name to its canonical form.
// ponytail: mirrors the switch in xray-core infra/conf/api.go APIConfig.Build().
// Ceiling: this set must be synced by hand against xray-core on upgrade —
// nothing detects drift automatically. TestSanitizeAPIServices pins the
// expected names, so a hand-edit to this map breaks the test and forces the
// expectations to be updated deliberately.
var canonicalAPIServices = map[string]string{
	"reflectionservice":  "ReflectionService",
	"handlerservice":     "HandlerService",
	"loggerservice":      "LoggerService",
	"statsservice":       "StatsService",
	"observatoryservice": "ObservatoryService",
	"routingservice":     "RoutingService",
}

// requiredAPIServices are always present — the node's own gRPC clients depend on
// HandlerService (users/inbounds) and StatsService (traffic); LoggerService
// preserves current behavior.
var requiredAPIServices = []string{"HandlerService", "LoggerService", "StatsService", "RoutingService"}

// sanitizeAPIServices returns the required API services plus any valid
// user-provided extras (canonicalized, deduped case-insensitively, sorted).
// Unknown service names are dropped with a logged warning rather than failing
// the backend, matching the rest of ApplyAPI's defensive normalization.
func sanitizeAPIServices(userProvided []string) []string {
	seen := make(map[string]struct{}, len(requiredAPIServices)+len(userProvided))
	result := make([]string, 0, len(requiredAPIServices)+len(userProvided))

	for _, s := range requiredAPIServices {
		key := strings.ToLower(s)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, s)
	}

	extras := make([]string, 0, len(userProvided))
	for _, s := range userProvided {
		key := strings.ToLower(strings.TrimSpace(s))
		if key == "" {
			continue
		}
		canonical, ok := canonicalAPIServices[key]
		if !ok {
			log.Printf("xray config: dropping unknown API service %q", s)
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		extras = append(extras, canonical)
	}

	sort.Strings(extras)
	return append(result, extras...)
}

const (
	defaultObservatoryProbeURL      = "https://www.google.com/generate_204"
	defaultObservatoryProbeInterval = "10s"
)

// defaultObservatory builds an observatory app that probes every eligible
// outbound (a tag whose protocol is not in observatoryExcludedProtocols). It is
// injected only when ObservatoryService is enabled but the operator configured
// no observatory/burstObservatory — without the observatory feature xray-core
// fails dependency resolution and the core exits. With no eligible outbounds it
// still returns a valid object so the dependency resolves.
func (c *Config) defaultObservatory() map[string]any {
	protocolByTag := c.outboundProtocolByTag()
	tags := make([]string, 0, len(protocolByTag))
	for tag, protocol := range protocolByTag {
		if _, excluded := observatoryExcludedProtocols[protocol]; excluded {
			continue
		}
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	return map[string]any{
		"subjectSelector": tags,
		"probeURL":        defaultObservatoryProbeURL,
		"probeInterval":   defaultObservatoryProbeInterval,
	}
}

func apiRuleSources() []string {
	seen := map[string]struct{}{
		"127.0.0.1": {},
		"::1":       {},
	}

	ifaces, err := net.Interfaces()
	if err != nil {
		return []string{"127.0.0.1", "::1"}
	}

	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}

		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}

		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			default:
				continue
			}

			if ip == nil || ip.IsUnspecified() {
				continue
			}

			seen[ip.String()] = struct{}{}
		}
	}

	sources := make([]string, 0, len(seen))
	for source := range seen {
		sources = append(sources, source)
	}
	sort.Strings(sources)

	return sources
}

func loopbackListenAddress(port int) string {
	addr := netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), uint16(port))
	return addr.String()
}

func (c *Config) outboundProtocolByTag() map[string]string {
	rawOutbounds, ok := c.OutboundConfigs.([]any)
	if !ok {
		return nil
	}

	out := make(map[string]string, len(rawOutbounds))
	for _, outbound := range rawOutbounds {
		obj, ok := outbound.(map[string]any)
		if !ok {
			continue
		}
		tag, _ := obj["tag"].(string)
		protocol, _ := obj["protocol"].(string)
		tag = strings.TrimSpace(tag)
		protocol = strings.TrimSpace(protocol)
		if tag == "" || protocol == "" {
			continue
		}
		out[tag] = protocol
	}

	return out
}

const malformedDomainGuardRuleTag = "PG_NODE_MALFORMED_DOMAIN_GUARD"

func (c *Config) blackholeOutboundTag() string {
	protocolByTag := c.outboundProtocolByTag()
	if len(protocolByTag) == 0 {
		return ""
	}

	tags := make([]string, 0, len(protocolByTag))
	for tag := range protocolByTag {
		if tag == apiGuardOutboundTag {
			continue
		}
		tags = append(tags, tag)
	}
	sort.Strings(tags)

	for _, tag := range tags {
		if strings.EqualFold(protocolByTag[tag], "blackhole") {
			return tag
		}
	}

	return ""
}

func malformedDomainGuardRule(outboundTag string) (json.RawMessage, error) {
	rule := map[string]any{
		"domain": []string{
			"regexp:^.{254,}$",
			"regexp:(^|\\.)[^.]{64,}(\\.|$)",
		},
		"outboundTag": outboundTag,
		"ruleTag":     malformedDomainGuardRuleTag,
		"type":        "field",
	}

	rawBytes, err := json.Marshal(rule)
	if err != nil {
		return nil, err
	}

	return json.RawMessage(rawBytes), nil
}

var observatoryExcludedProtocols = map[string]struct{}{
	"blackhole": {},
	"dns":       {},
	"loopback":  {},
}

func (c *Config) sanitizeObservatorySelectors() {
	protocolByTag := c.outboundProtocolByTag()
	if len(protocolByTag) == 0 {
		return
	}

	sanitize := func(section map[string]any) {
		if section == nil {
			return
		}
		raw, ok := section["subjectSelector"]
		if !ok {
			return
		}
		values, ok := raw.([]any)
		if !ok {
			return
		}

		filtered := make([]any, 0, len(values))
		for _, value := range values {
			tag, ok := value.(string)
			if !ok {
				continue
			}
			protocol, hasProtocol := protocolByTag[strings.TrimSpace(tag)]
			if hasProtocol {
				if _, excluded := observatoryExcludedProtocols[protocol]; excluded {
					continue
				}
			}
			filtered = append(filtered, tag)
		}
		section["subjectSelector"] = filtered
	}

	sanitize(c.Observatory)
	sanitize(c.BurstObservatory)
}

func (c *Config) ApplyAPI(apiPort, metricPort int) (err error) {
	// Remove the existing inbound with the API_INBOUND tag
	for i, inbound := range c.InboundConfigs {
		if inbound.Tag == "API_INBOUND" {
			c.InboundConfigs = append(c.InboundConfigs[:i], c.InboundConfigs[i+1:]...)
		}
	}

	apiTag := "API"

	var userServices []string
	if c.API != nil {
		userServices = c.API.Services
	}

	services := sanitizeAPIServices(userServices)
	c.API = &conf.APIConfig{
		Services: services,
		Tag:      apiTag,
		// Listen intentionally left empty: the node exposes the API only via the
		// loopback, source-restricted API_INBOUND below. Honoring a user listen
		// would open a second, unguarded gRPC entry point.
	}

	// ObservatoryService has a hard dependency on the observatory feature; enabling
	// it without an observatory/burstObservatory app makes xray exit on startup.
	// Inject a functional default so the toggle is crash-free and immediately useful.
	if slices.Contains(services, "ObservatoryService") &&
		c.Observatory == nil && c.BurstObservatory == nil {
		c.Observatory = c.defaultObservatory()
	}

	c.Metrics = map[string]any{
		"tag":    "metric",
		"listen": loopbackListenAddress(metricPort),
	}
	c.sanitizeObservatorySelectors()

	if c.RouterConfig == nil {
		c.RouterConfig = &conf.RouterConfig{}
	}

	rules := c.RouterConfig.RuleList
	rules, err = normalizeGeoIPPrivateRules(rules)
	if err != nil {
		return err
	}
	c.RouterConfig.RuleList, err = filterRules(rules, apiTag)
	if err != nil {
		return err
	}

	c.checkPolicy()

	inbound := &Inbound{
		Listen:   "127.0.0.1",
		Port:     apiPort,
		Protocol: "dokodemo-door",
		Settings: map[string]any{"address": "127.0.0.1"},
		Tag:      "API_INBOUND",
		clients:  make(map[string]api.Account),
	}

	c.InboundConfigs = append([]*Inbound{inbound}, c.InboundConfigs...)

	rule := map[string]any{
		"inboundTag":  []string{"API_INBOUND"},
		"source":      apiRuleSources(),
		"outboundTag": "API",
		"type":        "field",
	}

	rawBytes, err := json.Marshal(rule)
	if err != nil {
		return err
	}

	newRaw := json.RawMessage(rawBytes)

	userTags := c.userInboundTags()
	portGuard, err := apiGuardPortRule(userTags, apiPort, metricPort)
	if err != nil {
		return err
	}

	var prependRules []json.RawMessage
	if portGuard != nil {
		prependRules = append(prependRules, portGuard)
	}
	prependRules = append(prependRules, newRaw)
	if blockTag := c.blackholeOutboundTag(); blockTag != "" {
		guardRaw, err := malformedDomainGuardRule(blockTag)
		if err != nil {
			return err
		}
		prependRules = append(prependRules, guardRaw)
	}

	apiGuard, err := apiGuardRules(apiPort, metricPort)
	if err != nil {
		return err
	}
	siblingGuard, err := siblingGuardRules(userTags)
	if err != nil {
		return err
	}
	if portGuard != nil || len(apiGuard) > 0 || len(siblingGuard) > 0 {
		c.ensureAPIGuardOutbound()
		prependRules = append(prependRules, apiGuard...)
		prependRules = append(prependRules, siblingGuard...)
	}

	c.RouterConfig.RuleList = append(prependRules, c.RouterConfig.RuleList...)

	return nil
}

func (c *Config) checkPolicy() {
	if c.Policy == nil {
		c.Policy = &conf.PolicyConfig{Levels: make(map[uint32]*conf.Policy)}
		c.Policy.Levels[0] = &conf.Policy{StatsUserUplink: true, StatsUserDownlink: true}
		// StatsUserOnline is not set, which will default to false
	} else {
		if c.Policy.Levels == nil {
			c.Policy.Levels = make(map[uint32]*conf.Policy)
		}

		zero, ok := c.Policy.Levels[0]
		if !ok {
			c.Policy.Levels[0] = &conf.Policy{StatsUserUplink: true, StatsUserDownlink: true}
		} else {
			zero.StatsUserDownlink = true
			zero.StatsUserUplink = true
			// Don't modify StatsUserOnline, respect the value that's already there
		}
	}

	if c.Policy.System == nil {
		c.Policy.System = &conf.SystemPolicy{
			StatsInboundDownlink:  false,
			StatsInboundUplink:    false,
			StatsOutboundDownlink: true,
			StatsOutboundUplink:   true,
		}
	} else {
		c.Policy.System.StatsOutboundDownlink = true
		c.Policy.System.StatsOutboundUplink = true
	}
}

func (c *Config) GetLogFiles() (accessFile, errorFile string) {
	if c.LogConfig == nil {
		return "", ""
	}
	return c.LogConfig.AccessLog, c.LogConfig.ErrorLog
}

func NewConfig(config string, exclude []string) (*Config, error) {
	var xrayConfig Config
	err := json.Unmarshal([]byte(config), &xrayConfig)
	if err != nil {
		return nil, err
	}

	for _, i := range xrayConfig.InboundConfigs {
		if i.clients == nil {
			i.clients = make(map[string]api.Account)
		}
		if slices.Contains(exclude, i.Tag) {
			i.mu.Lock()
			i.exclude = true
			i.mu.Unlock()
		}
	}

	return &xrayConfig, nil
}
