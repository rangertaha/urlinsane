// Copyright 2024 Rangertaha. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package graph

import (
	"testing"
)

// Regression: depth is independent of edge order, and the ledger records it.

func TestRegressionLedgerDepthIgnoresEdgeCost(t *testing.T) {
	g, seed := seeded(t)
	g.SetBudgets(Budgets{PerType: map[string]int{"ip": 1}})
	from := NodeRef{Type: "domain", Key: "example.com"}
	g.Apply(op("dns"), seed, Delta{Edges: []EdgeRef{
		{From: from, Rel: "RESOLVES_TO", To: NodeRef{Type: "ip", Key: "10.0.0.1"}},
		{From: from, Rel: "RESOLVES_TO", To: NodeRef{Type: "ip", Key: "10.0.0.2"}},
	}})
	var admittedDepth int
	for _, n := range g.Nodes() {
		if n.Key == "10.0.0.1" {
			admittedDepth = g.Depth(n.ID)
		}
	}
	rows := g.Ledger()
	if len(rows) != 1 {
		t.Fatalf("ledger = %+v", rows)
	}
	if rows[0].Depth != admittedDepth {
		t.Fatalf("declined sibling 10.0.0.2 recorded at depth %d; admitted sibling 10.0.0.1 on the identical edge is at depth %d", rows[0].Depth, admittedDepth)
	}
}

// A provisional (bare-admitted) node used as an edge source hands its
// placeholder depth to its child; when the provisional depth is later
// overridden upwards, the child keeps the too-small depth.
func TestRegressionProvisionalDepthLeaksToChild(t *testing.T) {
	g, seed := seeded(t)
	a := NodeRef{Type: "domain", Key: "a.com"}
	ip := NodeRef{Type: "ip", Key: "10.0.0.1"}
	g.Apply(op("x"), seed, Delta{
		Nodes: []NodeRef{a},
		Edges: []EdgeRef{
			{From: a, Rel: "RESOLVES_TO", To: ip},
			{From: NodeRef{Type: "domain", Key: "example.com"}, Rel: "RESOLVES_TO", To: a},
		},
	})
	var aID, ipID NodeID
	for _, n := range g.Nodes() {
		switch n.Key {
		case "a.com":
			aID = n.ID
		case "10.0.0.1":
			ipID = n.ID
		}
	}
	t.Logf("depth a.com=%d ip=%d", g.Depth(aID), g.Depth(ipID))
	if g.Depth(ipID) != g.Depth(aID)+1 {
		t.Fatalf("ip's only in-edge is an observation edge from a.com (depth %d), so ip should be %d; got %d",
			g.Depth(aID), g.Depth(aID)+1, g.Depth(ipID))
	}
}

// Depth of a node depends on the order of edges inside one delta.
func TestRegressionDepthDependsOnEdgeOrder(t *testing.T) {
	depthOfIP := func(reversed bool) int {
		g, seed := seeded(t)
		a := NodeRef{Type: "domain", Key: "a.com"}
		ip := NodeRef{Type: "ip", Key: "10.0.0.1"}
		edges := []EdgeRef{
			{From: a, Rel: "RESOLVES_TO", To: ip},
			{From: NodeRef{Type: "domain", Key: "example.com"}, Rel: "RESOLVES_TO", To: a},
		}
		if reversed {
			edges[0], edges[1] = edges[1], edges[0]
		}
		g.Apply(op("x"), seed, Delta{Nodes: []NodeRef{a}, Edges: edges})
		for _, n := range g.Nodes() {
			if n.Key == "10.0.0.1" {
				return g.Depth(n.ID)
			}
		}
		t.Fatal("ip not admitted")
		return -1
	}
	if x, y := depthOfIP(false), depthOfIP(true); x != y {
		t.Fatalf("same delta, edge order swapped: ip depth %d vs %d", x, y)
	}
}
