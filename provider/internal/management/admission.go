package management

import (
	"context"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// admission has no background worker. Each waiting caller owns its queue entry
// and timer; only the head can consume a pacing opportunity.
type admission struct {
	mu        sync.Mutex
	changed   chan struct{}
	queue     []*admissionWaiter
	active    int
	limit     int
	spacing   time.Duration
	next      time.Time
	cooldown  time.Time
	throttles int
}

type admissionWaiter struct{ _ byte }

func newAdmission(limit int, rate float64) *admission {
	return &admission{limit: limit, spacing: time.Duration(float64(time.Second) / rate), changed: make(chan struct{})}
}

func (a *admission) notify() {
	close(a.changed)
	a.changed = make(chan struct{})
}

func (a *admission) acquire(ctx context.Context) (func(), error) {
	// Nonzero-sized entries must have distinct addresses even when empty.
	entry := &admissionWaiter{}
	a.mu.Lock()
	a.queue = append(a.queue, entry)
	for {
		if err := ctx.Err(); err != nil {
			index := slices.Index(a.queue, entry)
			a.queue = slices.Delete(a.queue, index, index+1)
			a.notify()
			a.mu.Unlock()
			return nil, err
		}
		now := time.Now()
		ready := maxTime(a.next, a.cooldown)
		head := a.queue[0] == entry && a.active < a.limit
		if head && !now.Before(ready) {
			a.queue = slices.Delete(a.queue, 0, 1)
			a.active++
			a.next = now.Add(a.spacing)
			a.notify()
			a.mu.Unlock()
			var once sync.Once
			return func() {
				once.Do(func() {
					a.mu.Lock()
					defer a.mu.Unlock()
					a.active--
					a.notify()
				})
			}, nil
		}
		changed := a.changed
		var timer *time.Timer
		var tick <-chan time.Time
		if head {
			timer = time.NewTimer(ready.Sub(now))
			tick = timer.C
		}
		a.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-changed:
		case <-tick:
		}
		if timer != nil {
			timer.Stop()
		}
		a.mu.Lock()
	}
}

func (a *admission) throttle(guidance string, minimum, maximum time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	delay, valid := serverRetryDelay(guidance, now)
	if !valid {
		delay, _ = retryDelay(min(a.throttles, 30), "", now, minimum, maximum)
	}
	a.throttles++
	a.cooldown = maxTime(a.cooldown, now.Add(delay))
	a.notify()
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func serverRetryDelay(guidance string, now time.Time) (time.Duration, bool) {
	guidance = strings.TrimSpace(guidance)
	seconds, err := strconv.ParseUint(guidance, 10, 64)
	if err == nil {
		if seconds > math.MaxInt64/uint64(time.Second) {
			return time.Duration(math.MaxInt64), true
		}
		return time.Duration(seconds) * time.Second, true
	}
	if err != nil && strings.HasPrefix(guidance, "+") {
		return 0, false
	}
	if date, err := http.ParseTime(guidance); err == nil {
		return max(0, date.Sub(now)), true
	}
	// An overflowing decimal is valid guidance, not permission to retry early.
	if guidance != "" && strings.IndexFunc(guidance, func(r rune) bool { return r < '0' || r > '9' }) == -1 {
		return time.Duration(math.MaxInt64), true
	}
	return 0, false
}

type admittedBody struct {
	io.ReadCloser
	finish func()
	once   sync.Once
}

func (b *admittedBody) Close() (err error) {
	b.once.Do(func() {
		defer b.finish()
		err = b.ReadCloser.Close()
	})
	return err
}

// notDispatched retains only reviewed local errors; it never wraps raw transport
// errors. It allows Decode to distinguish queue cancellation from a sent write.
type notDispatched struct{ cause error }

func (e *notDispatched) Error() string { return "management API request was not dispatched" }
func (e *notDispatched) Unwrap() error { return e.cause }
