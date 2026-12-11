# aci — Adjacent Character Insertion

## Summary

- **Family:** Keyboard.
- **Mode:** Learned.
- **Rust kind:** `keyboard.insert`.
- **Intent prior:** accidental.
- **Classes:** all text classes; strongest on `Domain`, `Package`, `Username`.
- **Network:** `keyboard/<layout>` slip model (insert heads), `_multi` fallback.

The intended key and a neighbouring key are both struck, so one extra character appears next to
the intended one.

## What it captures

A finger catches the edge of the next key: `google` → `goopgle` (`p` beside `o`), `lodash` →
`lodasgh` (`g` beside `h`), `numpy` → `numopy` (`o` struck with `p`).
The extra character can land **before or after** the intended one, depending on which key the
finger reached first.

It fools people because the original letters are all still there, in order. A reader checks
for the expected letters and passes over the extra one, especially in long names.

The teacher (`internal/plugins/variant/aci`) inserts every neighbour of every character both
before and after it, on every selected layout, then dedupes: inserting a neighbour after
character *i* and before character *i+1* can give the same string. All neighbours and both
sides are equally likely in the teacher. In real typing they are not: a roll onto the next key
in the direction of travel is more common, and the side depends on which finger moves.

## The network

The same `keyboard/<layout>` network as [acs](acs.md), at `models/algo/keyboard/<layout>`;
`aci` reads its insert ops. Input and shapes are shared:

- key table `[K, f_geo] → [K, d_g]` (centre, width, row, column, finger, hand, modifier state);
- span encoder `[B, L] chars → [B, L, d]`, with the struck key's geometry and `Context` as a
  prefix token;
- op head `[B, L, 5]`, of which `insert_before` and `insert_after` matter here;
- key-pointer head `[B, L, K]` for the inserted key.

`propose` takes the top N `(position, side, key)` triples by joint log-prob. Because the two
sides of adjacent positions can produce the same string, the proposer merges their
probabilities before ranking, so the network is not penalised for spreading one slip over two
descriptions. Training uses the same merged target.

**Context.** `language` / `script` give a layout prior; an explicit layout wins. The
`ecosystem / registry` charset mask is applied to the key-pointer logits (no `_` in a domain
label, no uppercase in an npm name). Length matters: the class model length limits (63 octets
per DNS label, 214 characters for npm) are enforced by the mask, not learned.

**Resolution.** `(keyboard, layout)` → layout weights, aliasing layouts with identical
adjacency, else `keyboard/_multi`.

## Training data

- **L0 teacher.** `rust/corpus/aci/<layout>/<class>.jsonl`: every physically possible
  insertion, low weight.
- **L0b observed.** Mined pairs that align to a single insertion where the inserted character
  is adjacent to a neighbour of it, upweighted. The aligner records the side when the inserted
  character is adjacent to only one of its two neighbours, and leaves it ambiguous otherwise.
- **Keystroke data (gated, later).** Near-miss and double-strike events from consented
  datasets.
- **Negatives.** Insertions of non-adjacent characters, and plain repetitions (`cr`), so the
  kind head learns to separate `keyboard.insert` from `edit.repeat`.

## In the DAG

Generate: canonicalise (**D**) → split (**D**) → resolve layouts (**D**) →
`keyboard/<layout>` slip model (**NN**) → charset / length mask (**D**) → merge across layouts,
dedupe (**D**) → char LM rank (**NN**) → intent head annotate (**NN**) → emit (**D**).

Detect: canonicalise (**D**) → split (**D**) → encode (**NN**) → ANN retrieval (**NN**) →
edit-op tagger + kind head (**NN**) → slip model scores the insertion (**NN**) → key-geometry
lookup (**D**) → intent head (**NN**) → merge, score, apply-policy, emit (**D**).

## Detection

The tagger marks one `insert` position. The kind head raises `keyboard.insert` when the inserted
character is near one of its neighbours under a plausible layout. The finding carries:

- the target, the edit path and the inserted character;
- the **anchor key, inserted key, side and layout**: `p` inserted after `o` on `kbdus`, 1.0
  key units apart, right hand;
- the slip log-prob and the kind label.

If the inserted character equals one of its neighbours, the pair is also an
[edit.repeat](cr.md); both labels go into the evidence, and the intent prior is accidental
either way.

## Evaluation

- **Teacher-variant recovery** per layout in the top N.
- **Hit-rate@N on observed pairs:** held-out real insertions found in the top N.
- **Side accuracy:** on observed pairs with an unambiguous side, how often the more likely
  side is the true one.
- **Observed-pair recall (detect)** for `keyboard.insert`.
- **Precision on hard negatives:** established names that differ from a popular name by one
  adjacent letter (a stem and its derived name), which must not be flagged.

## Limits and open questions

- Insertions at the span boundary (before the first character, after the last) are rarer in
  real typing but the most readable. Are they weighted by readability or by typing data?
- The keyboard slip model and the class seq2seq can both propose the same insertion. The
  merge keeps the higher log-prob, but the two are not calibrated against each other yet.
- Two-key strikes on touch screens look like insertions over a much wider radius.

## See also

- [README.md](README.md) — the families, modes and the kind head.
- [acs.md](acs.md) — the network these heads share.
- [rar.md](rar.md), [cr.md](cr.md) — neighbouring kinds.
- [../networks.md](../networks.md) — instancing per layout.
- [../kernel.md](../kernel.md) — the DAG operators.
- [../data.md](../data.md) — teacher corpus, observed pairs, keystroke data.
- [../detection.md](../detection.md) — evidence and findings.
