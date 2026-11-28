package api

import (
	"strings"
	"sync"

	"github.com/xtls/xray-core/app/stats/command"
)

type counterCarry struct {
	mu     sync.Mutex
	values map[string]int64
}

func (c *counterCarry) keep(stats []*command.Stat) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, stat := range stats {
		if stat.GetValue() == 0 {
			continue
		}
		if c.values == nil {
			c.values = make(map[string]int64)
		}
		c.values[stat.GetName()] += stat.GetValue()
	}
}

func (c *counterCarry) take() map[string]int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	values := c.values
	c.values = nil
	return values
}

func (c *counterCarry) adopt(values map[string]int64) {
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

func (c *counterCarry) merge(pattern string, live []*command.Stat, reset bool) []*command.Stat {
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
			live[index] = &command.Stat{Name: name, Value: live[index].GetValue() + value}
		} else {
			position[name] = len(live)
			live = append(live, &command.Stat{Name: name, Value: value})
		}
		if reset {
			delete(c.values, name)
		}
	}
	return live
}
