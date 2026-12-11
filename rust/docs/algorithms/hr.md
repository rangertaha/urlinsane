# hr — Homoglyph Replacement

## Summary

- **Family:** Visual.
- **Mode:** Open.
- **Rust kind:** `visual.homoglyph`.
- **Intent prior:** intentional.
- **Classes:** all; Unicode lookalikes only where the class allows them (`Domain` via IDN, some
  `Username` platforms); ASCII lookalikes everywhere.
- **Network:** visual expert `visual/<script>` (editor over a glyph-image encoder), both
  directions, `_multi` fallback.

One or more characters are replaced by characters that look the same: from another script, a
digit, or a pair of letters that renders like one.

## What it captures

`apple.com` → `аррӏе.com` (all Cyrillic; A-label `xn--80ak6aa92e.com`), `paypal` → `paypa1`,
`microsoft` → `rnicrosoft` (`rn` as `m`), `docker` → `clocker` (`cl` as `d`). Nobody types a
Cyrillic `а` by accident, so this is a deliberate construction. The eye compares shapes, not code
points, and in address bars, terminals and lockfile diffs the shapes match.

The teacher (`pkg/typo.HomoglyphSwapping`, wrapped by `internal/plugins/variant/hr`) replaces one
character at a time with each entry of `datasets/languages/<lang>/homoglyph.lst`, all equally
likely. The table only knows the pairs someone wrote down.

## Walkthrough

**Go test case.** `internal/plugins/variant/hr/hr_test.go`:

```go
// a character replaced by one that looks like it.
func TestGeneratesKnownVariants(t *testing.T) {
	got := hr.Spec(varianttest.Langs()).Gen("look")
	want := []string{"1ook", "l0ok", "lo0k"}
```

`varianttest.Langs()` is a fixed test language whose homoglyph table is only `o → 0` and
`l → 1`. `varianttest.Missing` makes it a subset check. The file also requires: never return the
input, no duplicates, empty input gives nothing.

**Parse.**

```
look              paypal.com (Domain)
NAME              HOST
└─ CORE  look     └─ REGISTRABLE
                     ├─ LABEL
                     │  └─ CORE  paypal
                     └─ SUFFIX  com
```

**Typo direction.** On `look` the three `want` strings are typo targets, and the expert also
finds `I` for `l` from the images alone. On `paypal.com` (log-probs illustrative):

```
paypa1.com    l→1 (ASCII)                       −1.1
раураӏ.com    whole-script Cyrillic, all six    −2.0
pаypal.com    one Cyrillic а in a Latin label   −4.3   (browsers show it as punycode)
```

**Correction direction.** `l0ok` → `<visual.homoglyph> look`: each unit maps back to the glyph it
imitates. On detect, `раураӏ.com` is decoded through the protected-domain trie:
`<visual.homoglyph> paypal.com`, −0.05.

**Detect** (illustrative):

```
candidate  раураӏ.com (xn--80aa0cbo65f.com)   target   paypal.com
kind       visual.homoglyph
tree diff  edit leaf CORE "paypal": 6 substitutions, Latin → Cyrillic, skeletons equal
correct    −0.05    forward  −2.0        intent   0.93 (intentional prior)
```

## The network

A **lexical expert** at `models/algo/visual/<script>`, keyed by the **target's** script
(`visual/latin` covers lookalikes of Latin characters from any script); the kind token
`visual.homoglyph` routes leaf edits to it. It learns confusability **from rendered images**.

- **Glyph rendering (D).** Each inventory unit (code points in play, plus `rn`, `cl`, `vv`, `ll`)
  is rasterised under a pinned font set `F`: `[G, F, 1, 32, 32]`. Fonts are pinned by hash.
- **Glyph encoder (NN).** A small CNN maps renders to `[G, F, d]`, pooled to `[G, d]`. Trained
  contrastively on teacher pairs, Unicode confusables and font degradations; hard negatives are
  pairs readers tell apart (`m`/`n`, `e`/`c`). Embeddings are precomputed.
- **Substitution editor (NN).** Encoder over `[B, L]` (char + glyph embedding + leaf role and
  tree path); `Context`, direction and kind as prefix tokens. A position head `[B, L]` and a
  substitution head `[B, L, G']` over the masked inventory.
- **String check (NN).** Candidate and target rendered whole, catching kerning effects (`rn`).

**Typo direction.** `P(variant | name, visual.homoglyph, context)`: **generate lookalikes** per
position, ranked by glyph similarity and by what squatters use.

**Correction direction.** `P(kind, intended | observed, context)`: **de-confuse**, mapping each
unit (or `rn`, `cl`) back to the glyph it imitates. The same glyph embeddings serve both.

**Decoding.** Open, masked by class charset and script policy. npm, PyPI and container names are
ASCII, so only ASCII lookalikes survive; for `Domain`, the TLD's IDN tables decide, and
whole-script swaps are preferred because browsers show mixed-script labels as punycode.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** All roles; `CORE` matters most. The script of each span.
- **Slot:** Open; `visual/<script>` generates, masked by the class charset (ASCII for most registries, IDNA for `Domain`).
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Whether the registry or TLD allows the script (an IDN policy fact on the `SUFFIX`).
- **Adds back:** Registered homoglyph domains, as `DOMAIN` entries with an abuse fact.

## Training data

- **L0 teacher.** `rust/corpus/hr/<lang>/<class>.jsonl`, language mapped to script by a D table.
  Typo examples as-is, correction examples flipped, and encoder positives.
- **Public confusables.** Unicode TR39, and the rendered images, which are the main signal.
- **Observed squats.** Phishing and squatting lists, registry takedowns. Correction examples
  natively; intent positives.
- **Negatives.** Legitimate native-script names, and ASCII names with normal digits (`i18n`, `k8s`).

## In the DAG

Generate: canonicalise (**D**) → split (**D**) → tokenize + tag (**NN**) → structure permute
(**NN**) → resolve script (**D**) → visual expert, typo direction, on the selected leaves (**NN**)
→ class / IDN / script mask (**D**) → string check (**NN**) → reassemble (**D**) → punycode for
`Domain` (**D**) → merge, dedupe (**D**) → intent head (**NN**) → emit (**D**). The kind is
**lexical**: it edits leaves of the
[structure templates](../tokenizer.md#tag-permutations-generating-at-the-structure-level).

Detect: canonicalise, keep code points, compute skeleton (**D**) → split (**D**) → tokenize + tag
(**NN**) → correction beam over the protected-name trie (**NN**) → backstop: ANN over raw and
skeleton forms (**NN**) and skeleton equality (**D**) → forward check (**NN**) → tree diff and
glyph similarity (**D** + **NN**) → intent head (**NN**) → score, apply-policy, emit (**D**).

**Skeleton is a separate field.** Canonicalisation keeps code points and stores the confusable
skeleton beside them. Replacing characters by their skeleton would turn `аррӏе` into `apple`, an
exact match that is never flagged. Skeleton equality with different code points is evidence.

## Detection

The correction beam de-confuses into the protected-name trie; the backstop adds ANN and skeleton
hits. A correction to a name the [lexicon](../lexicon.md) does not know is discarded. The finding
carries the target; each substituted position with **code points and names** (`a` → U+0430
CYRILLIC SMALL LETTER A); the **scripts** and a **mixed-script** flag; glyph similarity and the
font where the pair is most alike; skeleton match; the role of the changed leaf; both log-probs;
and U-label and **A-label** for `Domain`. The intentional prior puts a homoglyph at distance 1
far above a slip at the same distance. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (Latin `a` → Cyrillic `а`, character level).

## Evaluation

- **Typo hit-rate@N** on known squats of held-out targets; teacher pairs in the top-k neighbours.
- **Confusable recall:** TR39 pairs recovered on held-out fonts.
- **Correction top-1 / top-5** on known squats and TR39-built pairs.
- **Beam vs backstop recall:** found by the trie beam versus only by ANN or skeleton equality.
- **Precision on hard negatives:** native-script IDNs, ASCII names with normal digits.

## Limits and open questions

- [detection.md](../detection.md) must not read "homoglyph normalisation" as skeleton
  substitution of the indexed form.
- `o`→`0` is also a keyboard slip ([acs](acs.md)); correction emits both kinds, intent decides.
- `rn` ↔ `m` and `cl` ↔ `d` are also machine misreadings, generated by the `ocr/<script>` expert
  ([coverage.md](../coverage.md#new-channels)). `hr` owns what a human eye confuses; the OCR kind
  owns what a reading machine outputs. Correction emits both kind tokens.

## See also

- [README.md](README.md) — directions, decoding modes, families.
- [../networks.md](../networks.md) — lexical experts and the intent head.
- [../tokenizer.md](../tokenizer.md) — name tree, roles, structure permutation.
- [../lexicon.md](../lexicon.md) — protected names and existence checks.
- [../detection.md](../detection.md) — correct-then-match, canonicalisation, evidence.
