// Copyright 2024 Rangertaha. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package eval

import "testing"

// An undated entry must not hide a dated one for the same name, whichever
// order crt.sh returns them in: "" sorts below every date, so a bare `<`
// comparison kept the undated entry when it came first.
func TestFirstSeenIgnoresEntryOrder(t *testing.T) {
	f := Filter{Brand: "paypal.com"}
	undated := crtEntry{NameValue: "paypa1.com"}
	dated := crtEntry{NameValue: "paypa1.com", NotBefore: "2019-05-01T00:00:00"}
	later := crtEntry{NameValue: "paypa1.com", NotBefore: "2021-01-01T00:00:00"}

	for name, entries := range map[string][]crtEntry{
		"undated first": {undated, dated, later},
		"undated last":  {later, dated, undated},
		"undated mid":   {later, undated, dated},
	} {
		recs := recordsFrom(entries, f)
		if len(recs) != 1 {
			t.Fatalf("%s: got %d records, want 1", name, len(recs))
		}
		if got := recs[0].FirstSeen; got != "2019-05-01" {
			t.Errorf("%s: FirstSeen = %q, want %q", name, got, "2019-05-01")
		}
	}

	// A name only ever seen undated stays undated.
	if recs := recordsFrom([]crtEntry{undated}, f); len(recs) != 1 || recs[0].FirstSeen != "" {
		t.Errorf("undated only: got %+v, want one record with empty FirstSeen", recs)
	}
}
