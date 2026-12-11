// Copyright 2024 Rangertaha. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package all

import (
	"testing"

	"github.com/rangertaha/urlinsane/internal/plugins/variant"
)

// A bit flip that turns a name's first or last letter into "." ("n" 0x6e ->
// "." 0x2e) must not be trimmed into a character omission and credited to bf.
func TestVariedCoreWithEdgeDotIsDropped(t *testing.T) {
	for key, omission := range map[string]string{
		"amazon.com": "amazo.com",
		"nike.com":   "ike.com",
	} {
		_, _, d, _ := run(t, only(t, "bf"), variant.TypeDomain, key)
		for _, k := range variantKeys(d) {
			if k == omission {
				t.Errorf("bf(%s) emitted %q, an omission produced by trimming an edge dot", key, k)
			}
		}
	}
}

// Dot insertion inside a name is legitimate and must survive.
func TestVariedCoreWithInnerDotIsKept(t *testing.T) {
	if got := variant.DefaultSplit(variant.TypeDomain, "amazon.com").Join("ama.zon"); got != "ama.zon.com" {
		t.Errorf("Join(ama.zon) = %q, want %q", got, "ama.zon.com")
	}
	for _, core := range []string{"amazo.", ".mazon"} {
		if got := variant.DefaultSplit(variant.TypeDomain, "amazon.com").Join(core); got != "" {
			t.Errorf("Join(%q) = %q, want it dropped", core, got)
		}
	}
}
