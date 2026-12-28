package mesh

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func running(t *testing.T) *Engine {
	var engine *Engine
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if engine.Serve(req.Context(), strings.TrimPrefix(req.URL.Path, "/node/")) != nil {
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	t.Cleanup(server.Close)
	engine = NewEngine(server.URL, server.Client())
	return engine
}

func cut(t *testing.T, e *Engine, ids ...string) {
	topology := Default()
	for i := range topology.Edges {
		for _, id := range ids {
			if topology.Edges[i].ID == id {
				topology.Edges[i].Cut = true
			}
		}
	}
	if err := e.Update(topology); err != nil {
		t.Fatal(err)
	}
}

func TestReplicaTakesOverWhenAWireIsCut(t *testing.T) {
	e := running(t)
	cut(t, e, "checkout-pay-a")
	for range 20 {
		if err := e.Serve(context.Background(), "client"); err != nil {
			t.Fatal(err)
		}
	}
	wires := e.Snapshot().Wires
	if wires["checkout-pay-a"].Breaker != "open" || wires["checkout-pay-a"].Rejected == 0 {
		t.Fatalf("breaker did not open: %+v", wires["checkout-pay-a"])
	}
	if wires["checkout-pay-b"].OK != 20 {
		t.Fatalf("replica not used: %+v", wires["checkout-pay-b"])
	}
}

func TestRequestFailsWhenEveryReplicaIsCut(t *testing.T) {
	e := running(t)
	cut(t, e, "checkout-pay-a", "checkout-pay-b")
	if e.Serve(context.Background(), "client") == nil {
		t.Fatal("expected failure")
	}
}

func TestRejectsLoopsAndBadSettings(t *testing.T) {
	loop := Default()
	loop.Edges = append(loop.Edges, Edge{ID: "x", From: "bank", To: "checkout", Policy: "none"})
	if loop.Validate() == nil {
		t.Fatal("loop accepted")
	}
	bad := Default()
	bad.Edges[0].Loss = 2
	if bad.Validate() == nil {
		t.Fatal("out of range loss accepted")
	}
}
