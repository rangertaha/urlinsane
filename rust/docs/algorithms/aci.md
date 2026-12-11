# aci — Adjacent Character Insertion

## Summary

- **Family:** Keyboard.
- **Mode:** Open.
- **Rust kind:** `keyboard.insert`.
- **Intent prior:** accidental.
- **Classes:** all text classes; strongest on `Domain`, `Package`, `Username`.
- **Network:** keyboard expert `keyboard/<layout>` (insert ops), both directions, `_multi`
  fallback.

The intended key and a neighbouring key are both struck, so one extra character appears next to
the intended one.

## What it captures

A finger catches the edge of the next key: `google` → `goopgle` (`p` beside `o`), `lodash` →
`lodasgh` (`g` beside `h`), `numpy` → `numopy`. The extra character lands **before or after**
the intended one, depending on which key the finger reached first. It fools people because the
original letters are all still there, in order; a reader checks for them and passes over the
extra one.

The teacher (`internal/plugins/variant/aci`) inserts every neighbour of every character both
before and after it, on every selected layout, then dedupes. All neighbours and both sides are
equally likely in the teacher. In real typing a roll in the direction of travel is more common,
and the side depends on which finger moves.

## Walkthrough

**Go test case.** `internal/plugins/variant/aci/aci_test.go`:

```go
// a key adjacent to one typed alongside it.
func TestGeneratesKnownVariants(t *testing.T) {
	got := aci.Spec(varianttest.Boards()).Gen("abc")
	want := []string{"sabc", "asbc", "qabc"}
```

`varianttest.Boards()` is the real US layout (`kbdus`). `varianttest.Missing` makes it a subset
check, so Go also emits `aqbc`, `abvc` and more. `sabc` and `asbc` are the same slip (`s` with
`a`) on either side. The file also requires: never return the input, no duplicates, empty input
gives nothing.

**Parse.**

```
abc               lodash (Package, npm)
NAME              NAME
└─ CORE  abc      └─ CORE  lodash
```

**Typo direction.** On `abc`, all three `want` strings are typo targets. On `lodash` the expert
samples (log-probs illustrative):

```
lodasgh    g before h, same row         −1.3
lodsash    s before a, same row         −1.7
loidash    i after o, same row          −2.0
lodawsh    w after a, diagonal          −3.9
```

Both sides of adjacent positions that give one string have their probabilities merged before
ranking. The teacher would rank all of them equally.

**Correction direction.** `sabc` → `<keyboard.insert> abc`. On detect, `lodasgh` is decoded
through the npm protected-name trie: `<keyboard.insert> lodash`, −0.4.

**Detect** (illustrative):

```
candidate  lodasgh                       target   lodash (npm)
kind       keyboard.insert
tree diff  edit leaf CORE "lodash": insert g before h at 5 (kbdus, same row, left hand)
correct    −0.4     forward  −1.3        intent   0.21 (accidental)
```

## The network

The same keyboard expert as [acs](acs.md), at `models/algo/keyboard/<layout>`; `aci` reads its
insert ops. Key table `[K, f_geo] → [K, d_g]`; encoder `[B, L] → [B, L, d]` with key geometry,
leaf role and tree path ([tokenizer](../tokenizer.md)); `Context`, direction and kind as prefix
tokens; op head `[B, L, 5]` (`insert_before`, `insert_after` here); key-pointer head `[B, L, K]`.
The expert scores `(key, layer)` pairs across all modifier layers, so the stray key may come from
another layer, and each insertion is weighted by keyboard priors learned from known typos
([keyboard.md](../keyboard.md#weighting-slips-from-known-typos)).

**Typo direction.** `P(variant | name, keyboard.insert, context)`. The op head picks the anchor
and side, and the key-pointer head predicts **which neighbouring key was also struck**.

**Correction direction.** `P(kind, intended | observed, context)`. The decoder emits
`keyboard.insert` first, then marks the extra character to delete. The key-pointer head scores
it as a stray strike of each neighbour, which **identifies the intended anchor key**. If it sits
between two candidate anchors, both readings stay in the beam.

**Decoding.** Open, masked by the class charset (no `_` in a domain label, no uppercase on npm).
Length limits (63 octets per DNS label, 214 characters on npm) are in the mask, not learned.

**Context and resolution.** As [acs](acs.md): layout prior from `language` / `script`, explicit
layout wins, aliasing for identical layouts, `keyboard/_multi` fallback.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `CORE` and `WORD` spans; the protected `CORE` entries.
- **Slot:** Open; the layout table supplies the neighbours.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Rank and download gap of the matched target.
- **Adds back:** Confirmed squats as existence entries with an abuse fact.

## Training data

- **L0 teacher.** `rust/corpus/aci/<layout>/<class>.jsonl`, low weight. Typo examples as-is,
  correction examples flipped.
- **L0b observed.** Mined typo → fix pairs that align to one adjacent-key insertion, upweighted.
  The aligner records the side when only one neighbour is adjacent, and leaves it ambiguous
  otherwise.
- **Keystroke data (gated, later).** Near-miss and double-strike events.
- **Negatives.** Non-adjacent insertions, and plain repetitions, so the decoder emits
  `edit.repeat` ([cr](cr.md)) when the extra letter only duplicates its neighbour.

## In the DAG

Generate: canonicalise (**D**) → split (**D**) → tokenize + tag (**NN**) → structure permute
(**NN**) → resolve layouts (**D**) → keyboard expert, typo direction, on the selected leaves
(**NN**) → charset / length mask (**D**) → reassemble (**D**) → merge, dedupe, registry-identity
filter (**D**) → intent head (**NN**) → emit (**D**).

This kind is **lexical**: it edits leaves of the templates the structure model samples
([tokenizer.md](../tokenizer.md#tag-permutations-generating-at-the-structure-level)).

Detect: canonicalise (**D**) → split (**D**) → tokenize + tag (**NN**) → correction beam over the
protected-name trie (**NN**) → backstop: ANN retrieval (**NN**) and exact structural keys (**D**)
→ forward check, typo direction (**NN**) → tree diff (**D**) → intent head (**NN**) → score,
apply-policy, emit (**D**).

## Detection

The correction beam returns `(target, keyboard.insert, log-prob)`; the ANN backstop adds what it
missed. A correction to a name the [lexicon](../lexicon.md) does not know is discarded, and
generated variants carry a registered / unregistered flag from it. The forward check scores
`P(candidate | target, keyboard.insert, context)`. The finding carries the target, the tree
diff, the **anchor key, inserted key, side and layout** (`p` after `o` on `kbdus`, 1.0 key
units, right hand), and both log-probs. If the inserted character equals a neighbour, correction
also emits `edit.repeat` ([cr](cr.md)); both go into the evidence, and both are accidental. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`o → op` on `kbdus`, keystroke level).

## Evaluation

- **Typo hit-rate@N** on held-out real insertions.
- **Teacher-variant recovery** per layout (the Go `want` list is a floor).
- **Correction top-1 / top-5** on observed pairs and known squats, with the right kind token.
- **Side accuracy** on observed pairs with an unambiguous side.
- **Beam vs backstop recall:** found by the trie beam alone versus only through ANN.
- **Precision on hard negatives:** established names one adjacent letter apart.

## Limits and open questions

- Insertions at a token boundary are rarer in typing but the most readable. Weight by which?
- The keyboard expert and the class editor can both generate the same insertion. The merge keeps
  the higher log-prob, but they are not yet calibrated against each other.
- Two-key strikes on touch screens look like insertions over a much wider radius. They belong to
  the `touch/<layout>` expert ([coverage.md](../coverage.md#new-channels)), not `keyboard/<layout>`.

## See also

- [README.md](README.md) — directions, decoding modes, families.
- [acs.md](acs.md) — the expert these ops share.
- [rar.md](rar.md), [cr.md](cr.md) — neighbouring kinds.
- [../networks.md](../networks.md) — editor and lexical experts.
- [../tokenizer.md](../tokenizer.md) — name tree, roles, structure permutation.
- [../lexicon.md](../lexicon.md) — protected names and existence checks.
- [../detection.md](../detection.md) — correct-then-match and findings.
- [../data.md](../data.md) — teacher corpus, observed pairs, keystroke data.
