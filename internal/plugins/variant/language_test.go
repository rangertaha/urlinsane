// Copyright 2024 Rangertaha. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package variant

import (
	"strings"
	"testing"
	"unicode"

	"github.com/rangertaha/urlinsane/pkg/kb"
)

// The space bar is a physical neighbour of the bottom row, but no name can
// hold whitespace, so a keyboard generator must never be offered one.
func TestOverKeyboardsOffersNoWhitespace(t *testing.T) {
	var offered []string
	spy := func(name string, adj Adjacency) []string {
		for _, r := range name {
			offered = append(offered, adj(string(r))...)
		}
		return nil
	}
	var boards []*kb.Layout
	for _, id := range []string{"kbdus", "kbdpash"} {
		if l, err := kb.Get(id); err == nil {
			boards = append(boards, l)
		}
	}
	if len(boards) == 0 {
		t.Skip("no layouts available")
	}
	OverKeyboards(boards, spy)("zxcvbnm,./lobby")
	if len(offered) == 0 {
		t.Fatal("no neighbours offered at all; the filter is over-broad")
	}
	for _, n := range offered {
		if strings.IndexFunc(n, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
			t.Errorf("neighbour %q offered to a generator", n)
		}
	}
}

// The filter must not alias or mutate what the layout returned.
func TestTypableLeavesSourceIntact(t *testing.T) {
	src := []string{"a", " ", "b", " ", "c"}
	got := typable(func(string) []string { return src })("x")
	if strings.Join(got, "") != "abc" {
		t.Errorf("typable = %q, want [a b c]", got)
	}
	if strings.Join(src, "|") != "a| |b| |c" {
		t.Errorf("source slice was mutated: %q", src)
	}
}
