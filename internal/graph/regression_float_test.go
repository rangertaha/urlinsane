// Copyright 2024 Rangertaha. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package graph

import (
	"testing"
)

// Regression: distinct floats give distinct read-set digests.

func floatRegistry(t *testing.T) *Registry {
	t.Helper()
	r := NewRegistry()
	if _, err := r.AddType(NodeTypeDef{
		Name: "geo", Cap: Observed, Version: 1,
		Canonical: func(s string) (string, error) { return s, nil },
		Fields:    []FieldDef{{Name: "lat", Kind: KindFloat}},
	}); err != nil {
		t.Fatal(err)
	}
	return r
}

// readDigest hashes a float as int64(v*1e9), so distinct floats collide.
func TestRegressionFloatReadDigestCollides(t *testing.T) {
	trig := Trigger{On: Selector{Types: []string{"geo"}}, Reads: Reads{Fields: []string{"lat"}}}
	digest := func(v float64) [32]byte {
		g := New(floatRegistry(t))
		id, err := g.Seed("geo", "g")
		if err != nil {
			t.Fatal(err)
		}
		ref := NodeRef{Type: "geo", Key: "g"}
		g.Apply(op("geoip"), id, Delta{Props: []PropSet{{Node: &ref, Field: "lat", Value: Float(v)}}})
		return g.readDigest(trig, id)
	}
	for _, pair := range [][2]float64{
		{1.00000000001, 1.00000000002}, // differ below 1e-9
		{1e10, 2e10},                   // both overflow int64 after *1e9
	} {
		if digest(pair[0]) == digest(pair[1]) {
			t.Errorf("lat=%v and lat=%v produce the same read-set digest (and so the same cache key)", pair[0], pair[1])
		}
	}
}
