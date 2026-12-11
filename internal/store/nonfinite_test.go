// Copyright 2024 Rangertaha. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package store

import (
	"math"
	"strings"
	"testing"

	"github.com/rangertaha/urlinsane/internal/graph"
)

// A non-finite float must fail the Save. dag-cbor writes NaN and ±Inf but
// refuses to read them, so a Save that succeeded returned a root that could
// never be loaded again.
func TestSaveRefusesNonFiniteFloats(t *testing.T) {
	cases := map[string]func(f *fixture){
		"score NaN":  func(f *fixture) { f.g.SetScore(f.seed, "parked", math.NaN()) },
		"score -Inf": func(f *fixture) { f.g.SetScore(f.seed, "parked", math.Inf(-1)) },
		"prop +Inf": func(f *fixture) {
			domRef := ref("domain", "example.com")
			f.apply(t, graph.Provenance{Operator: "geo", Round: 5}, f.ids["domain:example.com"],
				graph.Delta{Props: []graph.PropSet{{Node: &domRef, Field: "score", Value: graph.Float(math.Inf(1))}}})
		},
		"prop NaN": func(f *fixture) {
			domRef := ref("domain", "example.com")
			f.apply(t, graph.Provenance{Operator: "geo", Round: 5}, f.ids["domain:example.com"],
				graph.Delta{Props: []graph.PropSet{{Node: &domRef, Field: "score", Value: graph.Float(math.NaN())}}})
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			f := build(t, buildOpts{})
			mutate(f)
			s := memStore()
			root, err := s.Save(f.g, SaveOptions{Seed: f.seed})
			if err == nil {
				if _, lerr := s.Load(root); lerr != nil {
					t.Fatalf("Save returned root %s, but Load fails: %v", root, lerr)
				}
				t.Fatalf("Save accepted a non-finite float")
			}
			if !strings.Contains(err.Error(), "non-finite") {
				t.Errorf("Save error = %v, want it to name the non-finite float", err)
			}
		})
	}
}

// Finite edge cases still round-trip, so the guard is not over-broad.
func TestSaveKeepsFiniteFloatEdgeCases(t *testing.T) {
	for _, v := range []float64{0, math.Copysign(0, -1), math.MaxFloat64, -math.MaxFloat64, math.SmallestNonzeroFloat64} {
		f := build(t, buildOpts{})
		f.g.SetScore(f.seed, "parked", v)
		s := memStore()
		root, err := s.Save(f.g, SaveOptions{Seed: f.seed})
		if err != nil {
			t.Fatalf("Save(%v): %v", v, err)
		}
		if _, err := s.Load(root); err != nil {
			t.Fatalf("Load after Save(%v): %v", v, err)
		}
	}
}
