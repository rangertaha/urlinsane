// Copyright 2024 Rangertaha. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package graph

import (
	"testing"
	"time"
)

// Regression: exactly one claim wins each materialized value.

func timeAt(d int) time.Time { return time.Date(2020, 1, d, 0, 0, 0, 0, time.UTC) }

func TestRegressionAssertionWonTwoWinners(t *testing.T) {
	g, seed := seeded(t)
	ref := NodeRef{Type: "domain", Key: "example.com"}
	g.Apply(Provenance{Operator: "whois", Round: 1}, seed, Delta{Props: []PropSet{
		{Node: &ref, Field: "created", Value: Time(timeAt(1))},
	}})
	g.Apply(Provenance{Operator: "rdap", Round: 2}, seed, Delta{Props: []PropSet{
		{Node: &ref, Field: "created", Value: Time(timeAt(2))},
	}})
	winners := 0
	for _, a := range g.Assertions(seed) {
		if a.Won {
			winners++
			t.Logf("Won=true: %s %v", a.By.Operator, a.Value.Time())
		}
	}
	if winners != 1 {
		t.Fatalf("%d assertions marked Won for one materialized field, want 1", winners)
	}
}

func TestRegressionAssertionSameOperatorLoserMarkedWon(t *testing.T) {
	g, seed := seeded(t)
	ref := NodeRef{Type: "domain", Key: "example.com"}
	g.Apply(Provenance{Operator: "dns", Round: 1}, seed, Delta{Props: []PropSet{
		{Node: &ref, Field: "rank", Value: Int(1)},
		{Node: &ref, Field: "rank", Value: Int(2)},
	}})
	n, _ := g.Node(seed)
	f, _ := n.Type.sch.Field("rank")
	v, _ := n.Props.Get(f)
	for _, a := range g.Assertions(seed) {
		if a.Won && !a.Value.equal(v) {
			t.Fatalf("assertion rank=%d marked Won but materialized value is %d", a.Value.Num(), v.Num())
		}
	}
}

// Round cap reported although expansion converged within the cap.
