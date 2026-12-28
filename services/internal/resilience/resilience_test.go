package resilience

import (
	"context"
	"errors"
	"testing"
	"time"
)

var errBoom = errors.New("boom")

func fail(context.Context) error { return errBoom }
func pass(context.Context) error { return nil }

func TestRetryStopsOnSuccess(t *testing.T) {
	calls := 0
	err := Retry(3, time.Millisecond, func(context.Context) error {
		calls++
		if calls < 2 {
			return errBoom
		}
		return nil
	})(context.Background())
	if err != nil || calls != 2 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

func TestTimeoutCancelsSlowCall(t *testing.T) {
	err := WithTimeout(5*time.Millisecond, func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})(context.Background())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
}

func TestBreakerOpensProbesAndCloses(t *testing.T) {
	now := time.Now()
	b := NewBreaker(10, 4, 0.5, time.Second)
	b.now = func() time.Time { return now }
	for i := 0; i < 4; i++ {
		_ = b.Wrap(fail)(context.Background())
	}
	if b.State() != Open {
		t.Fatalf("state %s", b.State())
	}
	if err := b.Wrap(pass)(context.Background()); !errors.Is(err, ErrOpen) {
		t.Fatalf("open circuit let a call through: %v", err)
	}
	now = now.Add(2 * time.Second)
	if err := b.Wrap(pass)(context.Background()); err != nil || b.State() != Closed {
		t.Fatalf("probe should close circuit: %v %s", err, b.State())
	}
}

func TestFailedProbeReopens(t *testing.T) {
	now := time.Now()
	b := NewBreaker(10, 2, 0.5, time.Second)
	b.now = func() time.Time { return now }
	_ = b.Wrap(fail)(context.Background())
	_ = b.Wrap(fail)(context.Background())
	now = now.Add(2 * time.Second)
	_ = b.Wrap(fail)(context.Background())
	if b.State() != Open {
		t.Fatalf("state %s", b.State())
	}
}
