# acs — Adjacent Character Substitution

## Summary

- **Family:** Keyboard.
- **Mode:** Learned.
- **Rust kind:** `keyboard.substitute`.
- **Intent prior:** accidental.
- **Classes:** all text classes; strongest signal on `Domain`, `Package`, `Username`.
- **Network:** `keyboard/<layout>` slip model, `_multi` fallback.

One intended key is replaced by a key next to it on the physical board. The teacher id `acs`
appears only in the corpus path and the model card.

## What it captures

The finger lands on a neighbour of the key it aimed at: `google` → `goofle` (`g`→`f`),
`example` → `ezample` (`x`→`z` on US QWERTY), `reqwest` → `reqeest`. The same intent gives a
different slip on another board: on AZERTY `a` sits where QWERTY has `q`, so `amazon` slips to
`zmazon` there and to `smazon` on QWERTY.

It fools people because the result is one character off and the wrong character is the one the
reader's own fingers would produce. It is also what users really type into address bars and
`pip install`, so a squatter registers the likeliest slips of a popular name and waits.

The teacher (`internal/plugins/variant/acs`) replaces every character with every neighbour
within the default strike radius (about eight keys), on every selected layout, with spaces and
control characters filtered out. Each neighbour is equally likely in the teacher. Real slips are
not uniform: same-row neighbours beat diagonal ones, the strong hand slips differently from the
weak one, and slips cluster mid-word. Learning that non-uniform distribution is the point of
the network.

## The network

One network per layout at `models/algo/keyboard/<layout>`, where `<layout>` is the layout id
(for example `kbdus`, `kbdfr`, `kbdgr`). Layout is **data, not code**: every key is described
by a geometry vector, so a new layout needs only its geometry table.

- **Key table.** Each of the layout's `K` keys becomes a feature vector: centre `x`, `y`,
  width, row, column, finger, hand, and the modifier state (base, Shift, AltGr) that produces
  the character. A small MLP embeds it: `[K, f_geo] → [K, d_g]`.
- **Span encoder.** The span's characters, each joined to the geometry embedding of the key
  that types it: `[B, L] chars → [B, L, d]` (char embedding + `d_g` projection + position).
  `Context` (`[B, d_c]`) is added as a prefix token. A small bidirectional transformer encodes
  the span.
- **Slip heads.** A per-position op head over `{keep, substitute, insert_before,
  insert_after, double_replace}` gives `[B, L, 5]`. A key-pointer head attends from each
  position to the key table and gives `[B, L, K]`, the distribution over the key actually
  struck. Because the output vocabulary is the key table, no output layer depends on the layout.
- **Sampling.** `propose` takes the top N `(position, substitute, key)` triples by joint
  log-prob and returns them as `Rewrite`s with their log-probs.

`acs` reads only the `substitute` op; [aci](aci.md) and [rar](rar.md) read the other ops of
the same forward pass, so one inference serves all three kinds.

**Context.** `language` and `script` give a prior over layouts (`de` → `kbdgr` first); an
explicit layout in `Context` overrides it. `ecosystem / registry` supplies the class charset
mask (lowercase for npm, LDH for `Domain`), applied to the key-pointer logits. `target
embedding` matters only on the detect path.

**Resolution.** `(keyboard, layout)` resolves to the layout's network. Layouts whose adjacency
graph and character map are identical (for example a locale that ships on the US driver)
share one set of weights through a ModelStore alias. A layout without its own weights resolves
to `keyboard/_multi`, which was trained on all layouts with geometry as input and so still
generalises.

## Training data

- **L0 teacher.** `rust/corpus/acs/<layout>/<class>.jsonl`. It gives full coverage of which
  substitutions are physically possible on each layout, at low per-example weight.
- **L0b observed.** Mined typo → correction pairs (GitHub Typo Corpus, Wikipedia revisions,
  Birkbeck) that align to a single substitution between adjacent keys, labelled with a layout
  where it can be derived. They are upweighted, because they carry the real slip frequencies.
- **Keystroke data (gated, later).** Consented or public research datasets with near-miss
  keys refine the per-layout networks. Not required for a first model.
- **Negatives.** Single substitutions between non-adjacent keys and homoglyph substitutions
  that are not adjacent: unlikelihood targets on the key-pointer head, and negatives for the
  kind head.

## In the DAG

Generate: canonicalise (**D**) → split into spans (**D**) → resolve layouts from `Context`
(**D**) → `keyboard/<layout>` slip model (**NN**) → charset / registry mask (**D**) → merge
across layouts and dedupe (**D**) → char LM rank (**NN**) → intent head annotate (**NN**) →
emit (**D**).

Detect: canonicalise (**D**) → split (**D**) → encode (**NN**) → ANN retrieval of targets
(**NN**) → edit-op tagger + kind head on the aligned pair (**NN**) → `keyboard/<layout>`
scores `P(candidate | target, layout)` (**NN**) → key-geometry lookup (**D**) → intent head
(**NN**) → merge, score, apply-policy, emit (**D**).

## Detection

The tagger marks one `substitute` position. The kind head raises `keyboard.substitute` when
the substituted pair is close in some layout's geometry. The key-geometry lookup runs over the
layouts that `Context` makes plausible and keeps the one under which the slip model gives the
highest likelihood. The finding carries:

- the target and the edit path (position, intended char, typed char);
- the **key pair and layout**: `x`→`z` on `kbdus`, 1.0 key units apart, same row, left hand,
  ring finger;
- the slip log-prob and the kind label.

These go into the SARIF result's evidence properties. The accidental prior lowers intent, so a
lone adjacent-key slip of a low-popularity name rates low unless metadata (new package, a large
download gap, install scripts) raises it.

## Evaluation

- **Teacher-variant recovery:** share of the teacher's acs variants found in the top N, per
  layout. It checks coverage.
- **Hit-rate@N on observed pairs:** held-out L0b slips found in the top N proposals. This is
  the headline number and must beat the uniform teacher.
- **Observed-pair recall (detect):** held-out slips that are recognised and labelled
  `keyboard.substitute`.
- **Precision on hard negatives:** gold-set pairs of established names one adjacent key apart
  that must not be flagged as squats.
- **Layout attribution:** on pairs whose layout is known, how often the reported layout is
  right.

## Limits and open questions

- `o`→`0` and `l`→`;` are both adjacent slips and homoglyphs ([hr](hr.md)). The kind head is
  multi-label, but the intent head must settle which reading wins.
- Layout attribution is weak for slips that are adjacent on most layouts. Report "any QWERTY"
  rather than claim one?
- Mobile keyboards have different geometry and auto-correct. Are they layouts here, or a
  separate network?
- How far beyond the default radius is a slip still worth proposing?

## See also

- [README.md](README.md) — the families, modes and the kind head.
- [aci.md](aci.md), [rar.md](rar.md) — the other heads of the same network.
- [../networks.md](../networks.md) — instancing per layout and the intent head.
- [../kernel.md](../kernel.md) — NN and D operators in the DAG.
- [../data.md](../data.md) — the teacher corpus, observed pairs and keystroke data.
- [../detection.md](../detection.md) — evidence and findings.
