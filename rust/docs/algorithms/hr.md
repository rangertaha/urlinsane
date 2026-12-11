# hr — Homoglyph Replacement

## Summary

- **Family:** Visual.
- **Mode:** Learned.
- **Rust kind:** `visual.homoglyph`.
- **Intent prior:** intentional.
- **Classes:** all; Unicode lookalikes only where the class allows them (`Domain` via IDN, some `Username` platforms); ASCII lookalikes everywhere.
- **Network:** `visual/<script>` glyph-image encoder, `_multi` fallback.

One or more characters are replaced by characters that look the same: from another script, a
digit, or a pair of letters that renders like one.

## What it captures

`apple.com` → `аррӏе.com` (all Cyrillic: `а` U+0430, `р` U+0440, `ӏ` U+04CF, `е` U+0435;
the A-label is `xn--80ak6aa92e.com`), `paypal` → `paypa1`, `microsoft` → `rnicrosoft` (`rn`
as `m`), `google` → `g00gle`, `lodash` → `1odash`, `docker` → `clocker` (`cl` as `d`).

Nobody types a Cyrillic `а` by accident, so this kind is a deliberate construction. It fools
people because the eye compares shapes, not code points, and in the fonts of address bars,
terminals and lockfile diffs the shapes are identical or nearly so.

The teacher (`pkg/typo.HomoglyphSwapping`, wrapped by `internal/plugins/variant/hr`) replaces
one character at a time with each entry of a per-language lookalike table
(`datasets/languages/<lang>/homoglyph.lst`). Entries can be multi-character (`cl` for `d`,
`lb` for `b`). Every entry is equally likely, and the table only knows the pairs someone wrote
down.

## The network

The network learns confusability **from rendered images**, so it finds lookalikes no table
lists and ranks them by how alike they really look.

- **Glyph rendering (D).** Every unit in the inventory (code points of the scripts in play,
  plus common multi-character units such as `rn`, `cl`, `vv`, `ll`) is rasterised under a
  pinned font set `F` (sans, serif, monospace, and the families used by browser address bars
  and terminals): `[G, F, 1, 32, 32]` grayscale, double width for two-character units. Fonts
  are pinned by hash so renders are reproducible.
- **Glyph encoder (NN).** A small CNN (or a ViT on 4×4 patches) maps each render to
  `[G, F, d]`; pooling over fonts gives `[G, d]`, L2-normalised. It is trained
  contrastively: positives are the teacher pairs, Unicode confusable data, and the same glyph
  under different fonts and degradations (blur, small sizes, stroke weight); hard negatives are
  pairs that look related but that readers tell apart (`m`/`n`, `e`/`c`). The glyph
  embeddings are precomputed and indexed, so a lookup is a nearest-neighbour query.
- **Substitution model (NN).** Over a span `[B, L]` chars → `[B, L, d]` (char + glyph
  embedding + `Context` prefix), a position head `[B, L]` picks where to substitute (positions
  with close lookalikes; usually one or two, or the whole span for a whole-script swap), and a
  substitution head scores each allowed unit by glyph similarity: `[B, L, G']`, with `G'` the
  inventory after the class mask.
- **String check (NN).** Each sampled candidate and its target are rendered as whole strings
  and compared, catching effects single glyphs miss (kerning that merges `r` and `n`).

Weights live at `models/algo/visual/<script>`, keyed by the **target's** script:
`visual/latin` covers lookalikes of Latin characters from any script. `(visual, script)`
resolves to that network or to `visual/_multi`.

**Context.** `language / script` selects the network and the mixed-script policy.
`ecosystem / registry` sets the inventory mask: npm, PyPI and container names are ASCII, so
only ASCII lookalikes (`1`/`l`/`I`, `0`/`o`, `rn`/`m`, `vv`/`w`, `cl`/`d`) survive; for
`Domain`, the TLD's IDN tables decide which scripts a label may use. **Mixed-script
awareness:** browsers show mixed-script labels as punycode, so for `Domain` the model prefers
whole-script substitutions (all Cyrillic) over a single Cyrillic letter in a Latin label.

## Training data

- **L0 teacher.** `rust/corpus/hr/<lang>/<class>.jsonl`, mapped from language to script by a
  D table. It gives the known pairs as positives for the encoder and as targets for the
  substitution model.
- **Public confusable data.** Unicode TR39 confusables and the rendered images themselves;
  the images are the main signal.
- **Observed squats.** Known homoglyph squats from public phishing and squatting lists, and
  known lookalike package names from registry takedowns, as positives for the intent head.
- **Negatives.** Legitimate native-script names (a Cyrillic brand on a Cyrillic site), and
  ASCII names whose digits are normal (`i18n`, `l10n`, `k8s`).

## In the DAG

Generate: canonicalise (**D**) → split (**D**) → resolve script (**D**) → substitution model
over glyph index (**NN**) → class / IDN / script mask (**D**) → string check (**NN**) →
punycode encode for `Domain` (**D**) → merge, dedupe (**D**) → intent head annotate (**NN**) →
emit (**D**). The char LM is not used to rank: a lookalike is meant to be unpronounceable as
written.

Detect: canonicalise (**D**) → split (**D**) → script analysis and confusable skeleton (**D**)
→ encode (**NN**) → ANN retrieval over raw and skeleton forms (**NN**) → edit-op tagger + kind
head (**NN**) → glyph similarity per substituted pair (**NN**) → intent head (**NN**) → merge,
score, apply-policy, emit (**D**).

**Canonicalisation.** The kernel's audited canonicalisation runs before store and detect. It
must keep code points (normalisation, IDNA mapping, case folding) and compute the confusable
skeleton as a separate field. If it replaced characters by their skeleton, `аррӏе` would become
`apple`, count as an exact match, and never be flagged. Skeleton equality with different code
points is itself strong evidence for this kind.

## Detection

The tagger marks substitute positions; the kind head raises `visual.homoglyph` when the glyph
encoder puts the pairs close. The finding carries the target; each substituted position with
both **code points and names** (`a` → U+0430 CYRILLIC SMALL LETTER A); the **scripts** in the
label and a **mixed-script** flag; glyph similarity per pair and the font in which they are
most alike; whether the skeletons match; and the U-label and **A-label** for `Domain`. The
intentional prior raises the intent score, which is why a homoglyph at edit distance 1 rates
far above a fat-finger slip at the same distance.

## Evaluation

- **Teacher-variant recovery:** teacher pairs in the top-k glyph neighbours.
- **Confusable recall:** TR39 pairs recovered, on fonts held out from training.
- **Human agreement:** rank correlation with a gold set of pairs rated by people for
  likeness.
- **Hit-rate@N and observed recall** on known squats.
- **Precision on hard negatives:** native-script IDNs and ASCII names with normal digits.

## Limits and open questions

- [detection.md](../detection.md) describes canonicalisation as "Unicode/homoglyph
  normalisation". That must not mean skeleton substitution of the indexed form; the two docs
  need to agree.
- Browser IDN display policies change; the mixed-script preference depends on current data.
- Should new pairs found by the network extend the canonicaliser's skeleton table? That table
  is audited, so changes go through review, never automatically.
- `o`→`0` is also an adjacent-key slip ([acs](acs.md)); the intent head decides.

## See also

- [README.md](README.md) — the families, modes and the kind head.
- [acs.md](acs.md) — overlap with keyboard slips.
- [../networks.md](../networks.md) — instancing per script and the intent head.
- [../kernel.md](../kernel.md) — DAG operators and canonicalisation.
- [../data.md](../data.md) — the `homoglyph` relation and teacher corpus.
- [../detection.md](../detection.md) — shared canonicalisation and evidence.
