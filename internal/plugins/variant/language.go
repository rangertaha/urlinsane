// Copyright 2024 Rangertaha. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package variant

import (
	"strings"
	"unicode"

	"github.com/rangertaha/urlinsane/pkg/kb"
)

// Adjacency answers "what is next to this character" for one layout. Taking a
// function rather than a *kb.Layout keeps the three generators testable with a
// literal, and independent of how Adjacency is computed.
type Adjacency func(char string) []string

// overKeyboards folds a generator over every selected layout.
func OverKeyboards(boards []*kb.Layout, fn func(string, Adjacency) []string) Generate {
	// Snapshot at construction. Resolving layouts per call would make an
	// operator's output depend on registration order at call time, which the
	// scheduler's cache assumes cannot happen.
	adjs := make([]Adjacency, 0, len(boards))
	for _, b := range boards {
		if b != nil {
			adjs = append(adjs, typable(b.Adjacent))
		}
	}
	return func(name string) []string {
		var out []string
		for _, adj := range adjs {
			out = append(out, fn(name, adj)...)
		}
		return out
	}
}

// overLanguages folds one per-language generator over every selected language.
func OverLanguages(langs []Language, fn func(Language, string) []string) Generate {
	// Snapshot for the same reason overKeyboards does.
	selected := append([]Language(nil), langs...)
	return func(name string) []string {
		var out []string
		for _, l := range selected {
			out = append(out, fn(l, name)...)
		}
		return out
	}
}

// typable drops the neighbours a name cannot contain.
//
// kb models the physical board, and on it the space bar really is next to the
// bottom letter row (docs/KB.md). That is right for geometry and wrong for a
// generator: no domain label, handle, package or repo name holds whitespace, so
// substituting, inserting or doubling one produced "lo by" and "lob y" from
// "lobby" -- candidates refused at best, and admitted as package or email nodes
// that cannot exist at worst. Control characters go for the same reason.
func typable(adj Adjacency) Adjacency {
	return func(char string) []string {
		all := adj(char)
		out := all[:0:0]
		for _, n := range all {
			if strings.IndexFunc(n, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) < 0 {
				out = append(out, n)
			}
		}
		return out
	}
}
