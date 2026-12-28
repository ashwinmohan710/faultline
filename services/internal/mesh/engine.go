package mesh

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	r "faultline/internal/resilience"
)

var calls = promauto.NewCounterVec(prometheus.CounterOpts{Name: "mesh_calls_total"},
	[]string{"wire", "outcome"})

const window = 3 * time.Second

type sample struct {
	at      time.Time
	outcome string // ok | failed | rejected
	latency float64
}

type WireStats struct {
	RPS      float64 `json:"rps"`
	OK       int     `json:"ok"`
	Failed   int     `json:"failed"`
	Rejected int     `json:"rejected"`
	Breaker  r.State `json:"breaker"`
}

type Overall struct {
	Success *float64 `json:"success"`
	P95     *float64 `json:"p95"`
	RPS     float64  `json:"rps"`
}

type Engine struct {
	mu       sync.Mutex
	topology Topology
	breakers map[string]*r.Breaker
	wires    map[string][]sample
	requests []sample
	base     string
	client   *http.Client
	Timeout  time.Duration
}

// NewEngine sends calls between services as real HTTP requests to base.
func NewEngine(base string, client *http.Client) *Engine {
	e := &Engine{base: base, client: client, Timeout: 400 * time.Millisecond}
	e.apply(Default())
	return e
}

func (e *Engine) apply(t Topology) {
	breakers, wires := map[string]*r.Breaker{}, map[string][]sample{}
	for _, edge := range t.Edges {
		b, ok := e.breakers[edge.ID]
		if !ok {
			b = r.NewBreaker(20, 6, 0.6, 2*time.Second)
		}
		breakers[edge.ID], wires[edge.ID] = b, e.wires[edge.ID]
	}
	e.topology, e.breakers, e.wires = t, breakers, wires
}

func (e *Engine) Update(t Topology) error {
	if err := t.Validate(); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.apply(t)
	return nil
}

func (e *Engine) Reset() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.breakers, e.wires, e.requests = nil, nil, nil
	e.apply(Default())
}

func (e *Engine) record(wire, outcome string, latency time.Duration) {
	calls.WithLabelValues(wire, outcome).Inc()
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, ok := e.wires[wire]; ok {
		e.wires[wire] = append(trim(e.wires[wire], window), sample{time.Now(), outcome, latency.Seconds()})
	}
}

func trim(s []sample, age time.Duration) []sample {
	cut := time.Now().Add(-age)
	i := 0
	for i < len(s) && s[i].at.Before(cut) {
		i++
	}
	return s[i:]
}

// hop is one attempt over a wire: the injected network faults, then the real HTTP call.
func (e *Engine) hop(edge Edge) r.Call {
	return func(ctx context.Context) (err error) {
		start := time.Now()
		defer func() {
			outcome := "ok"
			if err != nil {
				outcome = "failed"
			}
			e.record(edge.ID, outcome, time.Since(start))
		}()
		if edge.Cut {
			return errors.New("connection refused")
		}
		if rand.Float64() < edge.Loss {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Second):
				return errors.New("request lost")
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(edge.DelayMs) * time.Millisecond):
		}
		if rand.Float64() < edge.Error {
			return errors.New("injected failure")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.base+"/node/"+edge.To, nil)
		if err != nil {
			return err
		}
		res, err := e.client.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		_, _ = io.Copy(io.Discard, res.Body)
		if res.StatusCode >= 300 {
			return fmt.Errorf("status %d", res.StatusCode)
		}
		return nil
	}
}

func (e *Engine) call(ctx context.Context, edge Edge) error {
	e.mu.Lock()
	breaker := e.breakers[edge.ID]
	e.mu.Unlock()
	attempt := e.hop(edge)
	timed := r.WithTimeout(e.Timeout, attempt)
	switch edge.Policy {
	case "none":
		return r.WithTimeout(3*time.Second, attempt)(ctx)
	case "timeout":
		return timed(ctx)
	case "retry":
		return r.Retry(3, 25*time.Millisecond, timed)(ctx)
	}
	if breaker == nil {
		return errors.New("wire removed")
	}
	err := r.Retry(2, 25*time.Millisecond, breaker.Wrap(timed))(ctx)
	if errors.Is(err, r.ErrOpen) {
		e.record(edge.ID, "rejected", 0)
	}
	return err
}

// Serve handles a request arriving at a service. Wires to services that share a name are
// replicas and are tried in order; every differently named dependency has to succeed.
func (e *Engine) Serve(ctx context.Context, id string) error {
	e.mu.Lock()
	names := map[string]string{}
	for _, n := range e.topology.Nodes {
		names[n.ID] = n.Name
	}
	var order []string
	groups := map[string][]Edge{}
	for _, edge := range e.topology.Edges {
		if edge.From != id {
			continue
		}
		name := names[edge.To]
		if !slices.Contains(order, name) {
			order = append(order, name)
		}
		groups[name] = append(groups[name], edge)
	}
	e.mu.Unlock()

	for _, name := range order {
		var err error
		for _, edge := range groups[name] {
			if err = e.call(ctx, edge); err == nil {
				break
			}
		}
		if err != nil {
			return fmt.Errorf("%s unavailable: %w", name, err)
		}
	}
	return nil
}

// Run generates steady traffic from the client until the context ends.
func (e *Engine) Run(ctx context.Context, rps int) {
	slots := make(chan struct{}, 100)
	tick := time.NewTicker(time.Second / time.Duration(rps))
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		select {
		case slots <- struct{}{}:
		default:
			continue
		}
		go func() {
			defer func() { <-slots }()
			e.mu.Lock()
			client := ""
			for _, n := range e.topology.Nodes {
				if n.Kind == "client" {
					client = n.ID
				}
			}
			connected := slices.ContainsFunc(e.topology.Edges, func(x Edge) bool { return x.From == client })
			e.mu.Unlock()
			if !connected {
				return
			}
			start := time.Now()
			reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			outcome := "ok"
			if e.Serve(reqCtx, client) != nil {
				outcome = "failed"
			}
			e.mu.Lock()
			e.requests = append(trim(e.requests, window), sample{time.Now(), outcome, time.Since(start).Seconds()})
			e.mu.Unlock()
		}()
	}
}

type Snapshot struct {
	Topology
	Wires   map[string]WireStats `json:"wires"`
	Overall Overall              `json:"overall"`
}

func (e *Engine) Snapshot() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := Snapshot{Topology: e.topology, Wires: map[string]WireStats{}}
	for id, samples := range e.wires {
		stats := WireStats{Breaker: e.breakers[id].State()}
		for _, s := range trim(samples, window) {
			switch s.outcome {
			case "ok":
				stats.OK++
			case "failed":
				stats.Failed++
			default:
				stats.Rejected++
			}
		}
		stats.RPS = float64(stats.OK+stats.Failed) / window.Seconds()
		out.Wires[id] = stats
	}
	recent := trim(e.requests, window)
	if len(recent) > 0 {
		ok, latencies := 0, make([]float64, 0, len(recent))
		for _, s := range recent {
			if s.outcome == "ok" {
				ok++
			}
			latencies = append(latencies, s.latency*1000)
		}
		slices.Sort(latencies)
		success := 100 * float64(ok) / float64(len(recent))
		p95 := latencies[(len(latencies)*95+99)/100-1]
		out.Overall = Overall{&success, &p95, float64(len(recent)) / window.Seconds()}
	}
	return out
}
