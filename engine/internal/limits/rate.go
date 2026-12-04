package limits

import (
	"context"
	"time"
)

// All grants consume the global and user buckets atomically. A slow user's
// bucket cannot reserve future global capacity and starve other users.
type bucket struct {
	tokens float64
	at     time.Time
	rate   int64
}
type request struct {
	ctx          context.Context
	id           string
	n            int
	global, user int64
	done         chan struct{}
}

func capacity(rate int64) float64 { return float64(min(16*1024, max(1, rate*1024/10))) }
func (b *bucket) refill(now time.Time, rate int64) {
	if b.rate != rate || b.at.IsZero() {
		b.rate, b.at, b.tokens = rate, now, 0
	}
	b.tokens = min(capacity(rate), b.tokens+now.Sub(b.at).Seconds()*float64(rate*1024))
	b.at = now
}
func (m *Manager) Wait(ctx context.Context, id string, n int, global, user int64) error {
	if global == 0 && user == 0 {
		return ctx.Err()
	}
	quantum := 16 * 1024
	if global > 0 {
		quantum = min(quantum, int(capacity(global)))
	}
	if user > 0 {
		quantum = min(quantum, int(capacity(user)))
	}
	for n > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		chunk := min(n, quantum)
		r := &request{ctx: ctx, id: id, n: chunk, global: global, user: user, done: make(chan struct{})}
		m.mu.Lock()
		m.queue = append(m.queue, r)
		if !m.scheduling {
			m.scheduling = true
			go m.schedule()
		}
		m.mu.Unlock()
		m.signal()
		select {
		case <-r.done:
			n -= chunk
		case <-ctx.Done():
			m.signal()
			return ctx.Err()
		}
	}
	return ctx.Err()
}
func (m *Manager) signal() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}
func (m *Manager) schedule() {
	for {
		m.mu.Lock()
		now, delay, granted := time.Now(), 250*time.Millisecond, false
		for i := 0; i < len(m.queue); {
			r := m.queue[i]
			if r.ctx.Err() != nil {
				m.queue = append(m.queue[:i], m.queue[i+1:]...)
				continue
			}
			var buckets []*bucket
			if r.global > 0 {
				m.global.refill(now, r.global)
				buckets = append(buckets, &m.global)
			}
			if r.user > 0 {
				if m.rates[r.id] == nil {
					m.rates[r.id] = &bucket{}
				}
				b := m.rates[r.id]
				b.refill(now, r.user)
				buckets = append(buckets, b)
			}
			wait := time.Duration(0)
			for _, b := range buckets {
				if missing := float64(r.n) - b.tokens; missing > 0 {
					wait = max(wait, time.Duration(missing/float64(b.rate*1024)*float64(time.Second))+time.Microsecond)
				}
			}
			if wait == 0 {
				for _, b := range buckets {
					b.tokens -= float64(r.n)
				}
				m.queue = append(m.queue[:i], m.queue[i+1:]...)
				close(r.done)
				granted = true
				break
			}
			delay = min(delay, wait)
			i++
		}
		if len(m.queue) == 0 {
			m.queue = nil
			m.scheduling = false
			for id := range m.rates {
				if m.users[id] == 0 {
					delete(m.rates, id)
				}
			}
			m.mu.Unlock()
			return
		}
		m.mu.Unlock()
		if granted {
			continue
		}
		timer := time.NewTimer(delay)
		select {
		case <-timer.C:
		case <-m.wake:
		}
		timer.Stop()
	}
}
