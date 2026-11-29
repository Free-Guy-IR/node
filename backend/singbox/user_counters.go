package singbox

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/pasarguard/node/backend/singbox/api"
	statscmd "github.com/pasarguard/node/backend/singbox/api/proto"
	"github.com/pasarguard/node/common"
)

const (
	userCounterPrefix   = "user>>>"
	counterCarryTimeout = 5 * time.Second
)

type userCarry struct {
	mu     sync.Mutex
	values map[string]int64
}

func (c *userCarry) keep(ctx context.Context, client *api.Client) error {
	resp, err := client.QueryStats(ctx, userCounterPrefix, true)
	if err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	for _, stat := range resp.GetStat() {
		if stat.GetValue() == 0 {
			continue
		}
		if c.values == nil {
			c.values = make(map[string]int64)
		}
		c.values[stat.GetName()] += stat.GetValue()
	}
	return nil
}

func (c *userCarry) take() map[string]int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	values := c.values
	c.values = nil
	return values
}

func (c *userCarry) adopt(values map[string]int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for name, value := range values {
		if value == 0 {
			continue
		}
		if c.values == nil {
			c.values = make(map[string]int64)
		}
		c.values[name] += value
	}
}

func (c *userCarry) read(ctx context.Context, client *api.Client, pattern string, reset bool) (*common.StatResponse, error) {
	resp, err := client.QueryStats(ctx, pattern, reset)
	if err != nil {
		return nil, err
	}
	return api.BuildStatResponse(c.merge(pattern, resp.GetStat(), reset)), nil
}

func (c *userCarry) merge(pattern string, live []*statscmd.Stat, reset bool) []*statscmd.Stat {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(c.values) == 0 {
		return live
	}

	position := make(map[string]int, len(live))
	for index, stat := range live {
		position[stat.GetName()] = index
	}
	for name, value := range c.values {
		if !strings.Contains(name, pattern) {
			continue
		}
		if index, ok := position[name]; ok {
			live[index] = &statscmd.Stat{Name: name, Value: live[index].GetValue() + value}
		} else {
			position[name] = len(live)
			live = append(live, &statscmd.Stat{Name: name, Value: value})
		}
		if reset {
			delete(c.values, name)
		}
	}
	return live
}

func (s *SingBox) carryUnreadCounters() bool {
	s.drainMu.Lock()
	defer s.drainMu.Unlock()
	return s.drainUnreadCounters()
}

func (s *SingBox) drainUnreadCounters() bool {
	if s.client == nil || s.core == nil || !s.core.Started() {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), counterCarryTimeout)
	defer cancel()
	return s.keepUnreadCounters(ctx)
}

func (s *SingBox) keepUnreadCounters(ctx context.Context) bool {
	answered := true
	if err := s.users.keep(ctx, s.client); err != nil {
		log.Printf("sing-box: the unread user counters could not be read before the restart and are lost with the old core: %v", err)
		answered = false
	}
	if err := s.inbounds.keep(ctx, s.client); err != nil {
		log.Printf("sing-box: the unread inbound counters could not be read before the restart and are lost with the old core: %v", err)
		answered = false
	}
	return answered
}

var carriedLedgerPrefixes = [...]string{consumerOutbounds: "outbounds|", consumerInbounds: "inbounds|"}

func (s *SingBox) TakeUnreadCounters() map[string]int64 {
	values := s.users.take()
	for consumer, balance := range s.inbounds.take() {
		for name, value := range balance {
			if value == 0 {
				continue
			}
			if values == nil {
				values = make(map[string]int64)
			}
			values[carriedLedgerPrefixes[consumer]+name] += value
		}
	}
	return values
}

func (s *SingBox) AdoptUnreadCounters(values map[string]int64) {
	users := make(map[string]int64)
	var ledger [2]map[string]int64
	for name, value := range values {
		if strings.HasPrefix(name, userCounterPrefix) {
			users[name] += value
			continue
		}
		for consumer, prefix := range carriedLedgerPrefixes {
			if counter, ok := strings.CutPrefix(name, prefix); ok {
				if ledger[consumer] == nil {
					ledger[consumer] = make(map[string]int64)
				}
				ledger[consumer][counter] += value
			}
		}
	}
	s.users.adopt(users)
	s.inbounds.adopt(ledger)
}
