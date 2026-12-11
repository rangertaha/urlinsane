// Copyright 2024 Rangertaha. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package model

import (
	"bytes"
	"testing"

	"github.com/ipld/go-ipld-prime/codec/dagcbor"
	"github.com/ipld/go-ipld-prime/datamodel"
	"github.com/ipld/go-ipld-prime/node/basicnode"
)

// A provenance corpus field that is not a list is a corrupt block, and must
// fail to decode rather than load as a model trained on nothing.
func TestDecodeRejectsCorpusThatIsNotAList(t *testing.T) {
	block, _, err := provenanced(t).Addressed()
	if err != nil {
		t.Fatal(err)
	}
	nb := basicnode.Prototype.Any.NewBuilder()
	if err := dagcbor.Decode(nb, bytes.NewReader(block)); err != nil {
		t.Fatal(err)
	}
	orig := nb.Build()

	out := basicnode.Prototype.List.NewBuilder()
	la, _ := out.BeginList(orig.Length())
	for i := int64(0); i < orig.Length(); i++ {
		v, _ := orig.LookupByIndex(i)
		if i != orig.Length()-1 {
			if err := datamodel.Copy(v, la.AssembleValue()); err != nil {
				t.Fatal(err)
			}
			continue
		}
		// The last field is provenance; replace its corpus (index 3).
		pl, _ := la.AssembleValue().BeginList(v.Length())
		for j := int64(0); j < v.Length(); j++ {
			pv, _ := v.LookupByIndex(j)
			if j == 3 {
				if err := pl.AssembleValue().AssignString("not-a-list-of-links"); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if err := datamodel.Copy(pv, pl.AssembleValue()); err != nil {
				t.Fatal(err)
			}
		}
		if err := pl.Finish(); err != nil {
			t.Fatal(err)
		}
	}
	if err := la.Finish(); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := dagcbor.Encode(out.Build(), &buf); err != nil {
		t.Fatal(err)
	}

	if h, err := Decode(buf.Bytes()); err == nil {
		t.Fatalf("Decode accepted a string corpus; decoded corpus = %v", h.Provenance().Corpus)
	}

	// The untouched block still decodes with its corpus intact.
	h, err := Decode(block)
	if err != nil {
		t.Fatalf("Decode(original): %v", err)
	}
	if got, want := len(h.Provenance().Corpus), len(provenanced(t).Provenance().Corpus); got != want || want == 0 {
		t.Fatalf("corpus links = %d, want %d (non-zero)", got, want)
	}
}
