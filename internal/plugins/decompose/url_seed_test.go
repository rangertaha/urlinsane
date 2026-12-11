// Copyright 2024 Rangertaha. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package decompose

import "testing"

// Seeds pasted as URLs must land on what the URL names, not on the wrapper.
func TestDetectSeedURLForms(t *testing.T) {
	for in, want := range map[string]string{
		// A port is no part of a repo's identity.
		"ssh://git@github.com:22/acme/tool.git": "repo github.com/acme/tool",
		"https://github.com:443/acme/tool":      "repo github.com/acme/tool",
		"https://github.com/acme/tool":          "repo github.com/acme/tool",
		"git@github.com:acme/tool.git":          "repo github.com/acme/tool",
		// URL userinfo is not an email local part.
		"https://bob@example.com": "domain example.com",
		// mailto: wraps an address; it is not part of it.
		"mailto:bob@example.com": "email bob@example.com",
		"MAILTO:Bob@Example.com": "email Bob@example.com",
		// Ordinary addresses are unchanged, including a legal "/" local part.
		"bob@example.com": "email bob@example.com",
		"a/b@example.com": "email a/b@example.com",
	} {
		typ, key, err := DetectSeed(in)
		if got := typ + " " + key; err != nil || got != want {
			t.Errorf("DetectSeed(%q) = %q (err %v), want %q", in, got, err, want)
		}
	}
}
