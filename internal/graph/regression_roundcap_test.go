// Copyright 2024 Rangertaha. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package graph

import (
	"testing"
)

// Regression: a run converging at the round cap is not truncated.

func TestRegressionRoundCapFalseTruncation(t *testing.T) {
	g, _ := seeded(t)
	once := &fakeOp{
		id: "once", ver: 1, trig: onDomain(Reads{}),
		fn: func(v View) (Delta, Outcome) { return Delta{}, Empty() },
	}
	s := run(t, g, []Operator{once}, Limits{MaxRounds: 1})
	// Nothing is eligible after round 1: prove it with a fresh eligibility scan.
	if left := len(s.eligible()); left != 0 {
		t.Fatalf("setup: %d pairs still eligible", left)
	}
	if tr := g.Truncations(); len(tr) != 0 {
		t.Fatalf("converged run (no work left) reported truncations %+v", tr)
	}
}

// Ledger row for a candidate declined at the far end of an observation edge
// records the subject's depth, not the depth the candidate would have had.
