// Copyright 2024 Rangertaha. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package table

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rangertaha/urlinsane/internal/plugins/report"
)

// Observed values are written by the party under investigation. A control
// byte in one must reach the analyst as visible text, never as a command to
// their terminal, with or without color.
func TestRenderNeutralizesTerminalControls(t *testing.T) {
	hostile := "v=spf1 \x1b[2J\x1b]0;pwned\x07\x1b[8mhidden\u009b31m"
	r := report.Report{
		Target: "examp1e.com\x1b[2J",
		Nodes: []report.NodeRow{{
			Type: "domain", Key: "examp1e.com\x07", Existence: "live",
			Props: []report.Prop{{Name: "txt", Kind: "string", Value: hostile}},
		}},
		Findings:    []report.Finding{{Severity: "high", Kind: "squat", Summary: "registrar \x1b]8;;http://x\x07"}},
		Truncations: []report.Truncated{{Round: 1, Reason: "round-cap", Detail: "\x1b[2J"}},
		Ledger:      []report.Declined{{Reason: "budget\x1b[2J"}},
	}
	for _, color := range []bool{false, true} {
		var buf bytes.Buffer
		if err := Render(&buf, r, report.Options{Color: color}); err != nil {
			t.Fatal(err)
		}
		out := buf.String()
		if color {
			// The renderer's own color codes are the only ESC allowed through.
			for _, code := range []string{reset, dim, bold, red, yellow, green, blue} {
				out = strings.ReplaceAll(out, code, "")
			}
		}
		if strings.ContainsAny(out, "\x1b\x07\u009b") {
			t.Errorf("color=%v: output carries raw control bytes: %q", color, out)
		}
		if !strings.Contains(out, `v=spf1 \x1b[2J\x1b]0;pwned\x07\x1b[8mhidden\x9b31m`) {
			t.Errorf("color=%v: hostile value not shown as visible escapes: %q", color, out)
		}
	}
}

// Ordinary values, including non-ASCII ones, print unchanged.
func TestSafeLeavesPrintableTextAlone(t *testing.T) {
	for _, s := range []string{"", "example.com", "exаmple.com", "münchen.de", "v=spf1 -all ⏎ x"} {
		if got := safe(s); got != s {
			t.Errorf("safe(%q) = %q, want unchanged", s, got)
		}
	}
}
