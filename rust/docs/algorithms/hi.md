# hi — Hyphen Insertion

## Summary

| | |
|---|---|
| Family | Token structure |
| Mode | Open |
| Rust kind | `structure.hyphen_insert` |
| Intent prior | intentional-leaning |
| Classes | `Domain` (within a label), `Package` (npm, PyPI, crates.io, Go module paths), `Repository`, `Username` (GitHub-style handles), `ContainerImage`, `CiAction` |
| Network | trunk parse heads (gap head) + class editor, structure level (add a `-` edge); no expert. Both directions. |

A `-` appears in a gap that had no separator. The teacher inserts at every position, edges
included. That is a uniform proposal set; the networks learn which gaps matter.

## What it captures

The useful variants split a name at a **word boundary**: `paypal` → `pay-pal`, `nodesass` →
`node-sass`, `crossenv` → `cross-env`. The result looks like a deliberate, more readable spelling
of the same thing. A hyphen at a non-boundary (`payp-al`) is rare in real names and real squats.

Validity is set by the class and the registry, and the D syntax check enforces it:

- **Domain.** LDH rules: no hyphen at the start or end of a label, and no `--` at positions 3–4
  unless the label is an `xn--` A-label. A hyphen inside the registrable label always produces a
  new registrable domain, so every valid `hi` domain variant can be owned.
- **PyPI.** Names start and end with an alphanumeric. `my-lib`, `my_lib` and `my.lib` are one
  project, but `mylib` → `my-lib` is a distinct name under PEP 503. PyPI's "too similar" check
  (separators removed, `l`/`i` → `1`, `o` → `0`) refuses it as a *new* project when the other
  exists, so the risk is legacy pairs and mirrors, as on npm.
- **crates.io.** `-` and `_` are equivalent, so inserting `-` where a `_` sits is a no-op, while
  `serdejson` → `serde-json` is distinct.
- **npm.** Distinct by string, but npm refuses new names that differ from an existing one only by
  punctuation. The remaining risk is legacy collisions and mirrors that do not apply the rule.
- **GitHub usernames.** No leading, trailing or consecutive hyphens.

Why it fools people: a hyphenated form reads as the "official" spelling, and developers
half-remember whether a name was hyphenated.

## Walkthrough

**Go test case** (`internal/plugins/variant/hi/hi_test.go`):

```go
// a hyphen inserted at every gap including the ends.
func TestGeneratesKnownVariants(t *testing.T) {
	got := hi.Spec().Gen("abc")
	want := []string{"-abc", "a-bc", "ab-c", "abc-"}
```

It is a subset check (`varianttest.Missing`), so Go may emit more. The same file requires that
generate never returns its input (`abc`, `example`, `example.com`), never returns a duplicate, and
returns nothing for `""`. No fixtures are used.

**Parse.** `abc` is one leaf; `paypal.com` has a core the gap head splits into two words with an
unmarked `compound` edge:

```
NAME                       HOST paypal.com
└─ CORE abc                └─ REGISTRABLE
                              ├─ LABEL
                              │  └─ CORE paypal
                              │     ├─ WORD pay
                              │     └─ WORD pal  ─compound→ pay   (sep none)
                              └─ SUFFIX com
```

**Typo direction.** All four Go outputs are training targets, but `-abc` and `abc-` fail
`class-syntax` for `Domain`, PyPI and GitHub, so they only teach the support. For `paypal.com` the
editor ranks by word boundary (illustrative): `pay-pal.com` −0.6 (on the `compound` edge),
`payp-al.com` −4.9, `p-aypal.com` −5.3. The teacher gives all seven gaps equal weight.

**Correction direction.** `a-bc` → `<structure.hyphen_insert> abc`: kind token first, then the
edge relabelled back to none. For the squat `pay-pal.com` the trie-constrained beam ends on the
protected name: `<structure.hyphen_insert> paypal.com`.

**Detect** (illustrative):

```
candidate  pay-pal.com            target  paypal.com (protected, Domain)
kind       structure.hyphen_insert
tree diff  relabel edge WORD "pay" ─compound→ WORD "pal" in CORE: none → "-"
log P      correct −0.2   forward −0.6
evidence   on_boundary: 0.97   registrable_changed: yes   attacker_ownable: yes   intent 0.84
```

## The network

In the **name tree** ([../tokenizer.md#the-name-tree](../tokenizer.md#the-name-tree)) `hi`
**relabels the separator on an edge between sibling leaves** from none to `-`. When the name was one
leaf (`CORE paypal`), the parse has already split it into `compound` leaves with an unmarked edge,
and the hyphen lands there. Per class (see [../networks.md](../networks.md)):

- **Trunk parse heads** (`models/class/<class>/trunk`). `hi` relies on the **gap head**'s boundary
  output more than any other kind: a likely word boundary is where a hyphen is plausible, so
  `pay|pal` far outranks `payp|al`. `WORD`/`CORE` gazetteer matches from the
  [lexicon](../lexicon.md) and language/script in `Context` supply the lexical knowledge.
- **Editor** (`models/class/<class>/editor`). At the **structure level** the decoder emits
  `<direction> <kind>`, then `relabel EDGE none → "-"`, with the gap head's boundary probability as
  a feature. The **leaf level** and experts handle a hyphen combined with another edit.

**Typo direction.** Sample unmarked edges and relabel them `-`.

**Correction direction.** The decoder emits `structure.hyphen_insert`, then relabels a hyphen edge
back to none. No `(algo, lang | layout)` resolution applies; language enters only through
`Context`.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `WORD` and `CORE`, so a hyphen lands at a word boundary.
- **Slot:** Open, over gaps.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Registry naming rules (whether `-` is allowed, and how it canonicalises).
- **Adds back:** Confirmed squats as existence entries.

## Training data

- **L0 teacher:** `rust/corpus/hi/_any/<class>.jsonl`. Every gap, uniformly: support and syntax,
  not ranking. Flipped, the rows are correction examples. `Domain` rows from
  `datasets corpus --whole-host` (`"scope": "host"`) add subdomain labels.
- **Boundary supervision:** registry names that already contain separators give free word-boundary
  labels once stripped (`cross-env` → `crossenv`, boundary at 5), plus dictionary segmentations.
- **L0b observed:** known registry squats that hyphenate a protected name, and typo-fix pairs that
  remove a wrong hyphen (correction pairs natively).
- **Negatives:** syntax-invalid inserts (edge hyphens), PEP 503 and crates.io canonical-equal
  pairs, and popular legitimate pairs where both forms are long-standing and unrelated.
- **Weighting:** observed ×4. Teacher rows at non-boundary gaps are down-weighted by the boundary
  label, so they stay in the support without dominating it.

## In the DAG

Generate: `canonicalise` (D) → `split` (D) → `tokenize + tag` (**NN**) → `structure permute`
(**NN**, editor: relabel an unmarked edge to `-`) → [per template] `lexical kinds` (**NN**) →
`reassemble` (D) → `class-syntax` (D) → `registry-canonicalise` (D) → `dedupe` (D, by registry
identity) → `exists` (D: [lexicon](../lexicon.md) lookup, registered or not) → `intent` (**NN**) →
`emit` (D).

Detect: `canonicalise` (D) → `split` (D) → `tokenize + tag` (**NN**) → `correct` (**NN**, editor,
protected-name trie) ∥ `skeleton-key` (D) ∥ `encode` (**NN**) → `ANN retrieve` (**NN**) → `merge` (D) →
`forward-check` (**NN**, typo) → `align` (**NN**) → `tree-diff` (D) → `equivalence` (D) → `intent`
(**NN**) → `metadata` (D) → `apply-policy` (D) → `emit` (D).

## Detection

The trie-constrained correction beam returns the target with `structure.hyphen_insert`. The
**separator skeleton key** is the exact backstop, because the skeletons are equal. The forward check
scores the insertion in the typo direction. The parse adds `on_boundary`: an on-boundary hyphen is
the intentional shape; off-boundary looks more like a slip, or an unrelated name.

Evidence: `kind`, the gap diff, the tree diff naming the parts the hyphen sits between, `on_boundary`
with its probability, correction and forward log-probs, registry identities and `canonical_equal`,
and `registry_blocks_new` where the registry blocks punctuation-only collisions (npm, PyPI). The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (a `-` inserted at a word boundary, structure level).

## Evaluation

- **Typo:** hit-rate@5 and @10 against observed hyphenated squats (good proposals are few, so the
  bar is high at small N); teacher-variant recovery restricted to syntax-valid gaps.
- **Correction:** top-1 and top-5 intended name and kind on observed pairs and known squats; boundary
  F1 of the gap head on held-out separator-stripped names, by class.
- **Beam vs backstop:** recall from the trie beam, the skeleton key, and combined.
- Gold set: hyphenated squats of popular unhyphenated names as positives. Hard negatives: distinct
  hyphenated and unhyphenated pairs that both clear popularity thresholds, and PyPI/crates.io
  canonical twins.

## Limits and open questions

- Word segmentation of brand names and acronyms (`gcloud`, `pgx`) is ambiguous, so the gap head
  will be uncertain on exactly the names attackers like.
- The exact npm punctuation rule and PyPI's "too similar" rule (which does cover separator-only
  collisions) must be written into `canonicalise` as versioned registry facts.
- Why intentional-leaning: the hyphen key is rarely hit by accident, and on-boundary insertions are
  a constructed, readable alternative. An off-boundary insert should lower the intent score.

## See also

- [README.md](README.md): the two directions, decoding modes and detection.
- [ho](ho.md), [sep](sep.md), [dhs](dhs.md), [tos](tos.md).
- [../tokenizer.md](../tokenizer.md), [../lexicon.md](../lexicon.md): the name tree and known tokens.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
