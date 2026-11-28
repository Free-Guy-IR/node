package singbox

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/pasarguard/node/common"
)

func billedUsers(t *testing.T, sb *SingBox, statType common.StatType, name string, reset bool) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	for key, value := range mustLedgerRead(t, sb, statType, name, reset) {
		if value != 0 {
			out[key] = value
		}
	}
	return out
}

func TestCountersKeptBeforeARestartAreBilledOnceAfterIt(t *testing.T) {
	sb, fake := newLedgerSingBox(t)
	fake.add("user>>>1.alice>>>traffic>>>downlink", 1000)
	fake.add("user>>>2.bob>>>traffic>>>uplink", 300)
	fake.add(ledgerHy2Down, 700)

	sb.keepUnreadCounters(context.Background())
	fake.restart()
	fake.add("user>>>1.alice>>>traffic>>>downlink", 50)

	expectLedger(t, "alice read without a reset", billedUsers(t, sb, common.StatType_UserStat, "1.alice", false), map[string]int64{"1.alice/downlink": 1050})
	expectLedger(t, "users", billedUsers(t, sb, common.StatType_UsersStat, "", true), map[string]int64{"1.alice/downlink": 1050, "2.bob/uplink": 300})
	expectLedger(t, "users read again", billedUsers(t, sb, common.StatType_UsersStat, "", true), map[string]int64{})
	expectLedger(t, "outbounds", mustLedgerRead(t, sb, common.StatType_Outbounds, "", true), map[string]int64{"Hysteria2/downlink": 700})
	expectLedger(t, "inbounds", mustLedgerRead(t, sb, common.StatType_Inbounds, "", true), map[string]int64{"Hysteria2/downlink": 700})
}

func TestAUserReadTakesOnlyThatUsersKeptCounters(t *testing.T) {
	sb, fake := newLedgerSingBox(t)
	fake.add("user>>>1.alice>>>traffic>>>downlink", 1000)
	fake.add("user>>>11.alicia>>>traffic>>>downlink", 400)

	sb.keepUnreadCounters(context.Background())
	fake.restart()

	expectLedger(t, "alice", billedUsers(t, sb, common.StatType_UserStat, "1.alice", true), map[string]int64{"1.alice/downlink": 1000})
	expectLedger(t, "users after alice was read", billedUsers(t, sb, common.StatType_UsersStat, "", true), map[string]int64{"11.alicia/downlink": 400})
	if _, err := sb.GetStats(context.Background(), &common.StatRequest{Type: common.StatType_UserStat}); err == nil {
		t.Fatal("a user read without a name returned no error")
	}
}

func TestAFailedRestartDrainKeepsTheCountersOnTheCore(t *testing.T) {
	sb, fake := newLedgerSingBox(t)
	fake.add("user>>>1.alice>>>traffic>>>downlink", 1000)
	fake.add(ledgerHy2Down, 700)

	fake.failNext()
	fake.failNext()
	sb.keepUnreadCounters(context.Background())

	expectLedger(t, "users", billedUsers(t, sb, common.StatType_UsersStat, "", true), map[string]int64{"1.alice/downlink": 1000})
	expectLedger(t, "inbounds", mustLedgerRead(t, sb, common.StatType_Inbounds, "", true), map[string]int64{"Hysteria2/downlink": 700})
}

func TestRestartDrainsRacingResetReadsBillEveryUserByteOnce(t *testing.T) {
	sb, fake := newLedgerSingBox(t)
	const counter = "user>>>1.alice>>>traffic>>>downlink"
	const writers, writes, readers, drains = 8, 250, 6, 80

	var billed atomic.Int64
	stop := make(chan struct{})
	errs := make(chan error, readers)
	var reading sync.WaitGroup
	for range readers {
		reading.Add(1)
		go func() {
			defer reading.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				got, err := ledgerRead(sb, common.StatType_UsersStat, "", true)
				if err != nil {
					errs <- err
					return
				}
				billed.Add(got["1.alice/downlink"])
			}
		}()
	}

	var working sync.WaitGroup
	for i := range writers {
		working.Add(1)
		go func() {
			defer working.Done()
			for range writes {
				fake.add(counter, int64(i+1))
			}
		}()
	}
	working.Add(1)
	go func() {
		defer working.Done()
		for range drains {
			sb.keepUnreadCounters(context.Background())
		}
	}()
	working.Wait()
	close(stop)
	reading.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("a racing reset read failed: %v", err)
	}
	billed.Add(mustLedgerRead(t, sb, common.StatType_UsersStat, "", true)["1.alice/downlink"])

	var want int64
	for i := range writers {
		want += int64(i+1) * writes
	}
	if got := billed.Load(); got != want {
		t.Fatalf("racing reset reads and restart drains billed %d bytes, want %d", got, want)
	}
}
