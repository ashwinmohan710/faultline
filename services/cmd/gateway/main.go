// Command gateway calls the processor through one of four resilience policies.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	r "faultline/internal/resilience"
	"faultline/internal/telemetry"
)

var (
	requests = promauto.NewCounterVec(prometheus.CounterOpts{Name: "gateway_requests_total"},
		[]string{"policy", "outcome"})
	latency = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "gateway_request_seconds",
		Buckets: []float64{.01, .025, .05, .1, .25, .5, 1, 2, 4},
	}, []string{"policy"})
)

type gateway struct {
	upstream string
	client   *http.Client
	mu       sync.RWMutex
	breaker  *r.Breaker
}

func newBreaker() *r.Breaker { return r.NewBreaker(40, 20, 0.7, time.Second) }

func (g *gateway) charge(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.upstream+"/charge", nil)
	if err != nil {
		return err
	}
	res, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	if res.StatusCode >= 500 {
		return fmt.Errorf("upstream returned %d", res.StatusCode)
	}
	return nil
}

// policy composes the protections cumulatively, so each one can be compared with the last.
func (g *gateway) policy(name string, charge r.Call) (r.Call, bool) {
	timed := r.WithTimeout(250*time.Millisecond, charge)
	switch name {
	case "none":
		return r.WithTimeout(5*time.Second, charge), true
	case "timeout":
		return timed, true
	case "retry":
		return r.Retry(3, 25*time.Millisecond, timed), true
	case "breaker":
		g.mu.RLock()
		defer g.mu.RUnlock()
		return r.Retry(3, 25*time.Millisecond, g.breaker.Wrap(timed)), true
	}
	return nil, false
}

func (g *gateway) pay(w http.ResponseWriter, req *http.Request) {
	name := req.URL.Query().Get("policy")
	attempts := 0
	call, ok := g.policy(name, func(ctx context.Context) error {
		attempts++
		return g.charge(ctx)
	})
	if !ok {
		http.Error(w, "unknown policy", http.StatusBadRequest)
		return
	}
	start := time.Now()
	err := call(req.Context())
	latency.WithLabelValues(name).Observe(time.Since(start).Seconds())

	outcome, status := "ok", http.StatusOK
	switch {
	case errors.Is(err, r.ErrOpen):
		outcome, status = "rejected", http.StatusServiceUnavailable
	case errors.Is(err, context.DeadlineExceeded):
		outcome, status = "timeout", http.StatusGatewayTimeout
	case err != nil:
		outcome, status = "error", http.StatusBadGateway
	}
	requests.WithLabelValues(name, outcome).Inc()
	g.mu.RLock()
	state := g.breaker.State()
	g.mu.RUnlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"outcome": outcome, "breaker": state, "attempts": attempts})
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	shutdown, err := telemetry.Setup(context.Background(), "gateway")
	if err != nil {
		log.Fatal(err)
	}
	defer shutdown(context.Background())

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 200
	g := &gateway{
		upstream: env("UPSTREAM_URL", "http://localhost:9001"),
		client:   &http.Client{Transport: otelhttp.NewTransport(transport)},
		breaker:  newBreaker(),
	}

	mux := http.NewServeMux()
	mux.Handle("/pay", otelhttp.NewHandler(http.HandlerFunc(g.pay), "pay"))
	mux.HandleFunc("/admin/reset", func(w http.ResponseWriter, _ *http.Request) {
		g.mu.Lock()
		g.breaker = newBreaker()
		g.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })

	addr := env("ADDR", ":9000")
	log.Printf("gateway listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
