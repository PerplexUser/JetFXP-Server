package limits

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRateCancellationAndSlowUserIsolation(t *testing.T) {
	m := New()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- m.Wait(ctx, "slow", 65536, 512, 1) }()
	time.Sleep(20 * time.Millisecond)
	start := time.Now()
	if e := m.Wait(context.Background(), "fast", 32768, 512, 0); e != nil {
		t.Fatal(e)
	}
	if time.Since(start) > time.Second {
		t.Fatal("slow user reserved global capacity")
	}
	cancel()
	select {
	case e := <-done:
		if e == nil {
			t.Fatal("cancellation ignored")
		}
	case <-time.After(time.Second):
		t.Fatal("wait did not cancel")
	}
}
func TestBandwidth31Seconds(t *testing.T) {
	if os.Getenv("JETFXP_LONG_TESTS") != "1" {
		t.Skip("set JETFXP_LONG_TESTS=1 for measured 31-second acceptance")
	}
	m := New()
	ctx, cancel := context.WithTimeout(context.Background(), 31*time.Second)
	defer cancel()
	start := time.Now()
	var count atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			for m.Wait(ctx, id, 16384, 512, 256) == nil {
				count.Add(16384)
			}
		}(string(rune('a' + i)))
	}
	wg.Wait()
	elapsed := time.Since(start).Seconds()
	rate := float64(count.Load()) / elapsed / 1024
	t.Logf("duration=%.3fs aggregate=%.2f KiB/s target=512 deviation=%.2f%%", elapsed, rate, (rate/512-1)*100)
	if rate < 512*.85 || rate > 512*1.15 {
		t.Fatalf("rate outside ±15%%: %.2f", rate)
	}
}
