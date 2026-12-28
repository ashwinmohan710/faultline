// Package resilience implements timeouts, retries with backoff and a circuit breaker.
package resilience

import (
	"context"
	"errors"
	"math/rand"
	"sync"
	"time"
)

var ErrOpen = errors.New("circuit open")

type Call func(ctx context.Context) error

// WithTimeout bounds a single attempt.
func WithTimeout(d time.Duration, call Call) Call {
	return func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, d)
		defer cancel()
		return call(ctx)
	}
}

// Retry repeats a failed call with exponential backoff and full jitter.
func Retry(attempts int, base time.Duration, call Call) Call {
	return func(ctx context.Context) (err error) {
		for i := 0; i < attempts; i++ {
			if err = call(ctx); err == nil || errors.Is(err, ErrOpen) {
				return err
			}
			if i == attempts-1 {
				break
			}
			wait := time.Duration(rand.Int63n(int64(base<<i) + 1))
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
			}
		}
		return err
	}
}

type State string

const (
	Closed   State = "closed"
	Open     State = "open"
	HalfOpen State = "half_open"
)

// Breaker opens when the failure ratio over a rolling window crosses the threshold,
// then admits one probe after the cooldown.
type Breaker struct {
	mu        sync.Mutex
	window    []bool
	size      int
	minCalls  int
	threshold float64
	cooldown  time.Duration
	state     State
	openedAt  time.Time
	probing   bool
	now       func() time.Time
}

func NewBreaker(size, minCalls int, threshold float64, cooldown time.Duration) *Breaker {
	return &Breaker{size: size, minCalls: minCalls, threshold: threshold, cooldown: cooldown,
		state: Closed, now: time.Now}
}

func (b *Breaker) State() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state
}

func (b *Breaker) allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch b.state {
	case Open:
		if b.now().Sub(b.openedAt) < b.cooldown {
			return false
		}
		b.state, b.probing = HalfOpen, true
		return true
	case HalfOpen:
		if b.probing {
			return false
		}
		b.probing = true
		return true
	}
	return true
}

func (b *Breaker) record(ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state == HalfOpen {
		b.probing = false
		if ok {
			b.state, b.window = Closed, nil
		} else {
			b.state, b.openedAt = Open, b.now()
		}
		return
	}
	if b.state == Open {
		return
	}
	b.window = append(b.window, ok)
	if len(b.window) > b.size {
		b.window = b.window[1:]
	}
	if len(b.window) < b.minCalls {
		return
	}
	failed := 0
	for _, result := range b.window {
		if !result {
			failed++
		}
	}
	if float64(failed)/float64(len(b.window)) >= b.threshold {
		b.state, b.openedAt = Open, b.now()
	}
}

// Wrap fails fast while the circuit is open.
func (b *Breaker) Wrap(call Call) Call {
	return func(ctx context.Context) error {
		if !b.allow() {
			return ErrOpen
		}
		err := call(ctx)
		b.record(err == nil)
		return err
	}
}
