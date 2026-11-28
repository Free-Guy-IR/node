package api

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xtls/xray-core/app/stats/command"
	"google.golang.org/grpc"
)

type fakeCounters struct {
	command.UnimplementedStatsServiceServer

	mu     sync.RWMutex
	values map[string]*atomic.Int64
	hold   chan struct{}
	held   chan struct{}
}

func (f *fakeCounters) add(name string, delta int64) {
	f.mu.RLock()
	counter, ok := f.values[name]
	f.mu.RUnlock()
	if !ok {
		f.mu.Lock()
		if counter, ok = f.values[name]; !ok {
			counter = new(atomic.Int64)
			f.values[name] = counter
		}
		f.mu.Unlock()
	}
	counter.Add(delta)
}

func (f *fakeCounters) holdNextCarry() (held <-chan struct{}, release func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hold = make(chan struct{})
	f.held = make(chan struct{})
	hold := f.hold
	return f.held, func() {
		f.mu.Lock()
		f.hold, f.held = nil, nil
		f.mu.Unlock()
		close(hold)
	}
}

func (f *fakeCounters) QueryStats(_ context.Context, request *command.QueryStatsRequest) (*command.QueryStatsResponse, error) {
	f.mu.RLock()
	response := &command.QueryStatsResponse{}
	for name, counter := range f.values {
		if !strings.Contains(name, request.GetPattern()) {
			continue
		}
		value := counter.Load()
		if request.GetReset_() {
			value = counter.Swap(0)
		}
		response.Stat = append(response.Stat, &command.Stat{Name: name, Value: value})
	}
	hold, held := f.hold, f.held
	f.mu.RUnlock()

	if request.GetPattern() == "" && request.GetReset_() && hold != nil {
		f.mu.Lock()
		if f.held == held {
			f.held = nil
			close(held)
		}
		f.mu.Unlock()
		<-hold
	}
	return response, nil
}

func startFakeCounters(t *testing.T) (*fakeCounters, *XrayHandler) {
	t.Helper()

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	fake := &fakeCounters{values: make(map[string]*atomic.Int64)}
	command.RegisterStatsServiceServer(server, fake)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	handler, err := NewXrayAPI(listener.Addr().(*net.TCPAddr).Port)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(handler.Close)
	return fake, handler
}

func queryCounters(t *testing.T, handler *XrayHandler, pattern string, reset bool) map[string]int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := handler.QueryStats(ctx, pattern, reset)
	if err != nil {
		t.Fatalf("QueryStats(%q, reset=%v): %v", pattern, reset, err)
	}
	out := make(map[string]int64)
	for _, stat := range resp.GetStat() {
		if _, twice := out[stat.GetName()]; twice {
			t.Fatalf("QueryStats(%q, reset=%v) reported %s twice", pattern, reset, stat.GetName())
		}
		if stat.GetValue() != 0 {
			out[stat.GetName()] = stat.GetValue()
		}
	}
	return out
}

func describe(values map[string]int64) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", key, values[key]))
	}
	return "{" + strings.Join(parts, " ") + "}"
}

func expectQuery(t *testing.T, handler *XrayHandler, pattern string, reset bool, want map[string]int64) {
	t.Helper()
	if got := queryCounters(t, handler, pattern, reset); describe(got) != describe(want) {
		t.Fatalf("QueryStats(%q, reset=%v) = %s, want %s", pattern, reset, describe(got), describe(want))
	}
}

const (
	aliceDown  = "user>>>alice>>>traffic>>>downlink"
	aliceUp    = "user>>>alice>>>traffic>>>uplink"
	bobDown    = "user>>>bob>>>traffic>>>downlink"
	directDown = "outbound>>>direct>>>traffic>>>downlink"
	directUp   = "outbound>>>direct>>>traffic>>>uplink"
)

func TestCarriedCountersAreReportedOnceAndOnlyToTheirOwnQueries(t *testing.T) {
	fake, handler := startFakeCounters(t)
	fake.add(aliceDown, 100)
	fake.add(bobDown, 30)
	fake.add(directDown, 130)

	if err := handler.CarryUnreadCounters(context.Background()); err != nil {
		t.Fatal(err)
	}
	fake.add(aliceDown, 5)

	expectQuery(t, handler, "user>>>alice>>>", false, map[string]int64{aliceDown: 105})
	expectQuery(t, handler, "outbound>>>", false, map[string]int64{directDown: 130})
	expectQuery(t, handler, "user>>>", false, map[string]int64{aliceDown: 105, bobDown: 30})
	expectQuery(t, handler, "user>>>alice>>>", true, map[string]int64{aliceDown: 105})
	expectQuery(t, handler, "user>>>", true, map[string]int64{bobDown: 30})
	expectQuery(t, handler, "user>>>", true, map[string]int64{})
	expectQuery(t, handler, "outbound>>>", true, map[string]int64{directDown: 130})
	expectQuery(t, handler, "outbound>>>", true, map[string]int64{})

	if err := handler.CarryUnreadCounters(context.Background()); err != nil {
		t.Fatal(err)
	}
	fake.add(aliceUp, 9)
	if err := handler.CarryUnreadCounters(context.Background()); err != nil {
		t.Fatal(err)
	}
	fake.add(aliceUp, 1)
	if err := handler.CarryUnreadCounters(context.Background()); err != nil {
		t.Fatal(err)
	}
	expectQuery(t, handler, "user>>>", true, map[string]int64{aliceUp: 10})
}

func TestAReadWhileTheCarryIsInFlightNeitherLosesNorRepeatsBytes(t *testing.T) {
	fake, handler := startFakeCounters(t)
	fake.add(aliceDown, 100)
	fake.add(directDown, 100)
	held, release := fake.holdNextCarry()

	carried := make(chan error, 1)
	go func() { carried <- handler.CarryUnreadCounters(context.Background()) }()
	<-held

	fake.add(aliceDown, 7)
	expectQuery(t, handler, "user>>>", true, map[string]int64{aliceDown: 7})
	expectQuery(t, handler, "outbound>>>", false, map[string]int64{})

	release()
	if err := <-carried; err != nil {
		t.Fatal(err)
	}

	expectQuery(t, handler, "user>>>", true, map[string]int64{aliceDown: 100})
	expectQuery(t, handler, "user>>>", true, map[string]int64{})
	expectQuery(t, handler, "outbound>>>", true, map[string]int64{directDown: 100})
}

func TestCarryingRacingResetReadsAndTrafficBillsEveryByteOnce(t *testing.T) {
	fake, handler := startFakeCounters(t)
	names := []string{aliceDown, aliceUp, bobDown, directDown, directUp}

	var written sync.Map
	var writers sync.WaitGroup
	until := time.Now().Add(1500 * time.Millisecond)
	for writer := range 4 {
		writers.Add(1)
		go func() {
			defer writers.Done()
			random := rand.New(rand.NewPCG(uint64(writer), 7))
			for step := 0; time.Now().Before(until); step++ {
				name := names[random.IntN(len(names))]
				delta := int64(1 + random.IntN(1<<16))
				fake.add(name, delta)
				total, _ := written.LoadOrStore(name, new(atomic.Int64))
				total.(*atomic.Int64).Add(delta)
				if step%64 == 0 {
					time.Sleep(100 * time.Microsecond)
				}
			}
		}()
	}

	var billedMu sync.Mutex
	billed := make(map[string]int64)
	bill := func(values map[string]int64) {
		billedMu.Lock()
		defer billedMu.Unlock()
		for name, value := range values {
			billed[name] += value
		}
	}

	stop := make(chan struct{})
	var others sync.WaitGroup
	for _, pattern := range []string{"user>>>", "outbound>>>", "user>>>alice>>>", "user>>>"} {
		others.Add(1)
		go func() {
			defer others.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				resp, err := handler.QueryStats(ctx, pattern, true)
				cancel()
				if err != nil {
					t.Errorf("QueryStats(%q): %v", pattern, err)
					return
				}
				values := make(map[string]int64)
				for _, stat := range resp.GetStat() {
					values[stat.GetName()] += stat.GetValue()
				}
				bill(values)
				_, _ = handler.QueryStats(context.Background(), pattern, false)
			}
		}()
	}
	carries := 0
	others.Add(1)
	go func() {
		defer others.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			if err := handler.CarryUnreadCounters(context.Background()); err != nil {
				t.Errorf("CarryUnreadCounters: %v", err)
				return
			}
			carries++
		}
	}()

	writers.Wait()
	close(stop)
	others.Wait()
	bill(queryCounters(t, handler, "user>>>", true))
	bill(queryCounters(t, handler, "outbound>>>", true))

	want := make(map[string]int64)
	written.Range(func(name, total any) bool {
		want[name.(string)] = total.(*atomic.Int64).Load()
		return true
	})
	if describe(billed) != describe(want) {
		t.Fatalf("after %d carries racing the reset reads, billed %s, written %s", carries, describe(billed), describe(want))
	}
	if carries < 50 {
		t.Fatalf("only %d carries ran while the traffic was being read", carries)
	}
	t.Logf("%d carries raced the reset reads, every byte was billed once: %s", carries, describe(billed))
}
