// Package mesh runs a user-drawn service graph: every box is an HTTP handler and every wire has
// its own injected faults and resilience policy.
package mesh

import (
	"errors"
	"fmt"
)

type Node struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Kind string  `json:"kind"` // client | service | database
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

type Edge struct {
	ID      string  `json:"id"`
	From    string  `json:"from"`
	To      string  `json:"to"`
	DelayMs int     `json:"delay_ms"`
	Loss    float64 `json:"loss"`
	Error   float64 `json:"error"`
	Cut     bool    `json:"cut"`
	Policy  string  `json:"policy"` // none | timeout | retry | breaker
}

type Topology struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

var policies = map[string]bool{"none": true, "timeout": true, "retry": true, "breaker": true}

// Validate rejects graphs that could not run safely, including anything with a cycle.
func (t Topology) Validate() error {
	if len(t.Nodes) > 16 || len(t.Edges) > 32 {
		return errors.New("limit is 16 services and 32 wires")
	}
	nodes := map[string]Node{}
	clients := 0
	for _, n := range t.Nodes {
		if _, dup := nodes[n.ID]; dup || n.ID == "" || n.Name == "" || len(n.Name) > 24 {
			return errors.New("services need unique ids and short names")
		}
		if n.Kind == "client" {
			clients++
		}
		nodes[n.ID] = n
	}
	if clients != 1 {
		return errors.New("exactly one client is required")
	}
	next, ids, pairs := map[string][]string{}, map[string]bool{}, map[string]bool{}
	for _, e := range t.Edges {
		_, from := nodes[e.From]
		to, ok := nodes[e.To]
		pair := e.From + ">" + e.To
		switch {
		case !from || !ok || e.From == e.To || to.Kind == "client":
			return fmt.Errorf("wire %s does not connect two services", e.ID)
		case ids[e.ID] || pairs[pair]:
			return errors.New("those services are already connected")
		case !policies[e.Policy] || e.DelayMs < 0 || e.DelayMs > 2000 ||
			e.Loss < 0 || e.Loss > 1 || e.Error < 0 || e.Error > 1:
			return fmt.Errorf("wire %s has settings out of range", e.ID)
		}
		ids[e.ID], pairs[pair] = true, true
		next[e.From] = append(next[e.From], e.To)
	}
	state := map[string]int{}
	var cyclic func(string) bool
	cyclic = func(id string) bool {
		if state[id] != 0 {
			return state[id] == 1
		}
		state[id] = 1
		for _, n := range next[id] {
			if cyclic(n) {
				return true
			}
		}
		state[id] = 2
		return false
	}
	for id := range nodes {
		if cyclic(id) {
			return errors.New("that wire would create a loop")
		}
	}
	return nil
}

// Default is a checkout path with a replicated payment service.
func Default() Topology {
	wire := func(from, to, policy string) Edge {
		return Edge{ID: from + "-" + to, From: from, To: to, Policy: policy}
	}
	return Topology{
		Nodes: []Node{
			{"client", "Shoppers", "client", 40, 240},
			{"checkout", "Checkout", "service", 260, 240},
			{"pay-a", "Payments", "service", 530, 80},
			{"pay-b", "Payments", "service", 530, 220},
			{"stock", "Inventory", "service", 530, 400},
			{"bank", "Bank", "service", 800, 150},
			{"db", "Stock DB", "database", 800, 400},
		},
		Edges: []Edge{
			wire("client", "checkout", "none"),
			wire("checkout", "pay-a", "breaker"),
			wire("checkout", "pay-b", "breaker"),
			wire("checkout", "stock", "retry"),
			wire("pay-a", "bank", "retry"),
			wire("pay-b", "bank", "retry"),
			wire("stock", "db", "timeout"),
		},
	}
}
