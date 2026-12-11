# bf — Bit Flipping

## Summary

- **Family:** Character edit.
- **Mode:** Constrained.
- **Rust kind:** `edit.bitflip`.
- **Intent prior:** machine (neither accidental human slip nor crafted lookalike).
- **Classes:** `Domain` first; other classes generated but scored low unless data says otherwise.
- **Network:** class editor `models/class/<class>/editor`, leaf level, both directions, decoding
  constrained to one-bit neighbours; layout- and language-free.

One bit of one byte of the name flips in memory or on the wire, and the machine asks for a
different name than the one the user typed.

## What it captures

`microsoft.com` → `mic2osoft.com` (`r` 0x72 → `2` 0x32, bit 6), `cnn.com` → `snn.com` (bit 4).
This is **bitsquatting**: faulty or hot DRAM, a cosmic-ray upset or a bad cable corrupts a stored
hostname, and the resolver looks up the flipped name. No person makes the error or reads the
result; the name simply receives traffic, in proportion to the target's query volume.

The teacher (`pkg/typo.BitFlipping`, wrapped by `internal/plugins/variant/bf`) flips each of the
8 bits of each byte: exactly `8 × len(bytes)` strings, unfiltered, including case changes,
control characters and invalid bytes.

## Walkthrough

**Go test case.** `internal/plugins/variant/bf/bf_test.go`:

```go
// a single bit flipped in one octet, the DRAM-error attack.
func TestGeneratesKnownVariants(t *testing.T) {
	got := bf.Spec().Gen("ab")
	want := []string{"cb", "ac"}
```

`a` 0x61 → `c` 0x63 is bit 1; `b` 0x62 → `c` 0x63 is bit 0. `varianttest.Missing` makes it a
subset check; Go emits all 16 flips. The file also requires: never return the input, no
duplicates, empty input gives nothing.

**Parse.**

```
ab                microsoft.com (Domain)
NAME              HOST
└─ CORE  ab       └─ REGISTRABLE
                     ├─ LABEL
                     │  └─ CORE  microsoft
                     └─ SUFFIX  com
```

**Typo direction.** On `ab` the mask leaves the one-bit neighbours inside the charset, and `cb`
and `ac` are among them. `Ab` (bit 5, a case flip) and `áb` (bit 7: Go turns the flipped byte 0xE1 into the rune U+00E1)
are masked out. On
`microsoft.com` the editor ranks the masked set (log-probs illustrative):

```
mic2osoft.com   r→2  0x72→0x32  bit 6   −1.6   (registered by others in published studies)
microsmft.com   o→m  0x6F→0x6D  bit 1   −2.4
mhcrosoft.com   i→h  0x69→0x68  bit 0   −2.7
```

**Correction direction.** `cb` → `<edit.bitflip> ab`, decoded under the same one-bit mask (a flip
is its own inverse). On detect, `mic2osoft.com` is decoded through the protected-domain trie:
`<edit.bitflip> microsoft.com`, −0.1.

**Detect** (illustrative):

```
candidate  mic2osoft.com                 target   microsoft.com
kind       edit.bitflip
tree diff  edit leaf CORE "microsoft": offset 3, bit 6, 0x72 'r' → 0x32 '2'
correct    −0.1     forward  −1.6        intent   0.71 (machine prior; registrant differs)
```

## The network

The class editor at `models/class/<class>/editor`, at **leaf level**, on the canonical byte form:
for `Domain`, the ASCII A-label, so a flip inside an `xn--` label yields a different Unicode name.

**Constraint.** At each position the output is masked to the input byte (copy) or to the
characters **exactly one bit away**, minus bit-5 case flips on letters (canonicalisation folds
them back) and characters outside the class charset (bit 7 always is; LDH for `Domain`). The beam
carries a flag so exactly one position flips. Structure rules are in the mask: no label may start
or end with `-` or be empty. Flips of `.` (0x2E → `n`) are kept, so decoding runs over the whole
name, separators included. The network cannot emit anything that is not a valid one-bit
neighbour.

**What it learns.** Within that set, which flips are plausible and really registered: requested
by resolvers, registrable in the suffix, and taken by attackers for targets of this popularity.

**Typo direction.** `P(variant | name, edit.bitflip, context)`: sample the N likeliest squats.
**Correction direction.** `P(kind, intended | observed, context)`: emit the kind, then undo the
flip under the same mask.

**`exhaustive` option.** A data operator walks every valid one-bit neighbour and the editor scores
each one, for pre-registration sweeps that want completeness over ranking.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** All roles: bit errors ignore token boundaries, but the gazetteer still tells which part was hit.
- **Slot:** Constrained by the one-bit-neighbour mask, built from the class charset rather than a lexicon query.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** For `DOMAIN` targets: rank and traffic, since bitsquats pay off only on very busy names.
- **Adds back:** Registered bitsquats found in CT logs or zones, as `DOMAIN` entries with an abuse fact.

## Training data

- **L0 teacher.** `rust/corpus/bf/_any/<class>.jsonl`. Filtered, it is exactly the constrained
  vocabulary: the test oracle for the mask, and low-weight pairs in both directions.
- **Registered positives.** One-bit variants of popular targets registered by someone other than
  the owner (zone files, certificate transparency, published studies). Typo examples, and
  flipped, correction examples.
- **Negatives.** Valid flips nobody registered, and flips owned defensively by the target's owner.
- **Weighting.** By target popularity. There are no observed human pairs; people do not flip bits.

## In the DAG

Generate: canonicalise (**D**) → split (**D**) → tokenize + tag (**NN**) → structure permute
(**NN**) → one-bit mask (**D**) → class editor, typo direction, `edit.bitflip` (**NN**) →
reassemble (**D**) → merge, dedupe, registry-identity filter (**D**) → intent head (**NN**) → emit (**D**). With
`exhaustive`, a vocabulary walk (**D**) feeds every neighbour to the editor for scoring.

This kind is **lexical**, but for `bf` the selected leaves are all of them, separators included,
because bit errors ignore token boundaries
([tokenizer.md](../tokenizer.md#tag-permutations-generating-at-the-structure-level)).

Detect: canonicalise (**D**) → split (**D**) → tokenize + tag (**NN**) → correction beam, one-bit
mask and protected-name trie (**NN**) → backstop: ANN retrieval (**NN**) and the exact one-bit
neighbour key (**D**) → forward check (**NN**) → tree diff (**D**) → intent head (**NN**) →
score, apply-policy, emit (**D**).

## Detection

The correction beam returns `(target, edit.bitflip, log-prob)`. The **one-bit backstop** stays
exact: the candidate and a protected name have the same byte length and differ in one byte whose
XOR has a single bit set. It is a lookup, never a generator; a hit the beam missed is counted as a
recall bug. Generated flips get a [lexicon](../lexicon.md) existence check (`DOMAIN` registered or
not), so pre-registration sweeps can rank unregistered ones.

The finding carries the target, the **byte offset, bit index, and original and flipped bytes**,
the leaf and role it fell in, the A-label and U-label if punycode is involved, and both
log-probs. `goofle` is a bit flip and an adjacent-key slip ([acs](acs.md)) at once; both kinds
go in. The **machine** prior says the *edit* came from no human hand, but a bitsquat registration
is still deliberate, so risk comes from popularity and registration metadata. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`g → f`, one bit at index 0, character level).

## Evaluation

- **Mask exactness:** the filtered teacher set equals the constrained vocabulary. A test.
- **Typo hit-rate@N:** registered bitsquats of held-out targets in the top N, split by date.
- **Correction top-1 / top-5** on known bitsquats, with kind `edit.bitflip`.
- **Beam vs backstop recall:** found by the beam versus only by the one-bit key.
- **Precision on hard negatives:** short legitimate names one bit apart (three-letter domains).

## Limits and open questions

- Is `bf` worth running for classes other than `Domain`? The scenario can disable it per class.
- Registered positives are sparse; for less popular targets, `exhaustive` covers the gap.

## See also

- [README.md](README.md) — directions, decoding modes, families.
- [../networks.md](../networks.md) — the editor and constrained decoding.
- [../tokenizer.md](../tokenizer.md) — name tree and roles.
- [../lexicon.md](../lexicon.md) — existence checks and the protected names.
- [../detection.md](../detection.md) — correct-then-match and evidence.
