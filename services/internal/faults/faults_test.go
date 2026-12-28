package faults

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func status(i *Injector) int {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {})
	rec := httptest.NewRecorder()
	i.Wrap(ok).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec.Code
}

func TestFaultsApplyAndExpire(t *testing.T) {
	i := &Injector{}
	i.Set(Config{Down: true}, 20*time.Millisecond)
	if got := status(i); got != http.StatusServiceUnavailable {
		t.Fatalf("got %d", got)
	}
	time.Sleep(30 * time.Millisecond)
	if got := status(i); got != http.StatusOK {
		t.Fatalf("fault did not expire: %d", got)
	}
}

func TestRejectsOutOfRangeConfig(t *testing.T) {
	if (Config{ErrorRate: 1.5}).Valid() || (Config{DelayMs: -1}).Valid() {
		t.Fatal("invalid config accepted")
	}
}
