// Copyright 2024 Rangertaha. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package store

import (
	"errors"
	"testing"

	"github.com/rangertaha/urlinsane/internal/graph"
)

// A side-table enum outside one byte is corruption and must be refused, not
// wrapped onto a valid value (257 used to read back as StatusOK).
func TestDecodeSideRefusesOutOfRangeEnum(t *testing.T) {
	side := func(status int64) []byte {
		t.Helper()
		id := graph.NodeID{1}
		block, _, err := encodeList(10, func(e *enc) {
			e.i64(FormatVersion)
			e.sub(0, func(*enc) {})
			e.sub(0, func(*enc) {})
			e.sub(1, func(e *enc) {
				e.sub(3, func(e *enc) { e.raw(id[:]); e.str("dns"); e.i64(status) })
			})
			for i := 0; i < 6; i++ {
				e.sub(0, func(*enc) {})
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		return block
	}

	if s, err := decodeSide(side(int64(graph.StatusOK))); err != nil || len(s.Status) != 1 || s.Status[0].Status != graph.StatusOK {
		t.Fatalf("in-range status: got %+v, %v", s, err)
	}
	for _, bad := range []int64{256 + int64(graph.StatusOK), -1} {
		if s, err := decodeSide(side(bad)); err == nil {
			t.Errorf("decodeSide accepted status %d as %v", bad, s.Status[0].Status)
		} else if !errors.Is(err, errEnumRange) {
			t.Errorf("status %d: error %v, want errEnumRange", bad, err)
		}
	}
}
