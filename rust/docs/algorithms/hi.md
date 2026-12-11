# hi — Hyphen Insertion

## Summary

| | |
|---|---|
| Family | Token structure |
| Mode | Learned |
| Rust kind | `structure.hyphen_insert` |
| Intent prior | intentional-leaning |
| Classes | `Domain` (within a label), `Package` (npm, PyPI, crates.io, Go module paths), `Repository`, `Username` (GitHub-style handles), `ContainerImage`, `CiAction` |

A `-` appears in a gap that had no separator. The teacher inserts at every position, edges
included: `example` gives `-example`, `e-xample`, … `example-`. That is a uniform proposal set. The
network learns which gaps matter.

## What it captures

The useful variants split a name at a **word boundary**: `paypal` → `pay-pal`, `nodesass` →
`node-sass`, `crossenv` → `cross-env`. The result looks like a deliberate, more readable spelling
of the same thing. A hyphen at a non-boundary (`payp-al`) is rare in real names and rare in real
squats.

Validity is set by the class and the registry, and the D syntax check enforces it:

- **Domain.** LDH rules. No hyphen at the start or end of a label, and no `--` at positions 3–4
  unless the label is an `xn--` A-label. A hyphen inside the registrable label always produces a new
  registrable domain, so every valid `hi` domain variant can be owned by an attacker.
- **PyPI.** Names must start and end with an alphanumeric. Under PEP 503, `my-lib`, `my_lib` and
  `my.lib` are one project, but `mylib` → `my-lib` is a real, distinct project.
- **crates.io.** `-` and `_` are equivalent for crate identity, so inserting `-` where a `_` already
  sits is a no-op, while `serdejson` → `serde-json` is distinct.
- **npm.** Distinct by string. But npm has refused new names that differ from an existing package
  only by punctuation for some years. The registry already blocks the fresh `hi` squat, and the
  remaining risk is legacy collisions and mirrors that do not apply the rule.
- **GitHub usernames.** No leading, trailing or consecutive hyphens.

Why it fools people: a hyphenated form reads as the "official" or "proper" spelling, and
developers half-remember whether a name was hyphenated.

## The network

L4 class **segmenter** (`models/class/<class>/segmenter`) plus the class **seq2seq**. The segmenter
inputs are the skeleton `x: (B, L)`, the gap labels `s: (B, L-1)` over `{none, "-", "_", "."}`, a kind
token, and `Context` as a `(B, 64)` FiLM embedding (class, registry, target embedding,
language/script). Its heads are `boundary: (B, L-1)`, `sep_now: (B, L-1, 4)` and
`sep_edit: (B, L-1, 4)`.

`hi` relies on the **boundary head** more than any other kind. Proposals are gaps with `s = none`,
scored as `log P(boundary_g) + log P(sep_edit_g = "-")`. So `pay|pal` far outranks `payp|al`. The
boundary head is a word segmenter. On names in a known language, language/script in `Context` lets
it lean on lexical knowledge, and the class seq2seq handles a hyphen insertion combined with another
edit. No `(algo, lang | layout)` network is resolved: the language enters only as a Context feature.

## Training data

- **L0 teacher:** `rust/corpus/hi/_any/<class>.jsonl`. Every gap, uniformly. These rows teach
  the support and the syntax, not the ranking.
- **Boundary supervision:** registry names that already contain separators give free word-boundary
  labels once the separators are stripped (`cross-env` → `crossenv` with a boundary at 5).
  Dictionary segmentations from `datasets/` add more.
- **L0b observed:** known registry squats that hyphenate a protected name, and typo-fix pairs that
  remove a wrong hyphen.
- **Negatives:** syntax-invalid inserts (edge hyphens), PEP 503 and crates.io canonical-equal
  pairs, and popular legitimate pairs where both the hyphenated and unhyphenated forms are
  long-standing and unrelated.
- **Weighting:** observed ×4. Teacher rows at non-boundary gaps are down-weighted by the boundary
  label, so they stay in the support without dominating it.

## In the DAG

Generate: `canonicalise` (D) → `split` (D) → `segment` (**NN**) → `propose` (**NN**,
boundary-weighted `sep_edit` sampler + class seq2seq) → `class-syntax` (D) →
`registry-canonicalise` (D) → `dedupe` (D, by registry identity) → `rank` (**NN**, char LM) →
`intent` (**NN**) → `emit` (D).

Detect: `canonicalise` (D) → `split` (D) → `skeleton-key` (D) ∥ `encode` → `ANN retrieve` (**NN**)
→ `merge` (D) → `edit-op tagger` + `kind head` (**NN**) → `segment` both strings (**NN**) → `score`
(**NN**) → `intent` (**NN**) → `equivalence` (D) → `apply-policy` (D) → `emit` (D).

## Detection

The tagger emits `sep_insert("-")` and the kind head fires `structure.hyphen_insert`. Segmenting
both strings adds one more feature: whether the inserted hyphen sits on a predicted word boundary.
An on-boundary hyphen is the intentional shape. An off-boundary hyphen looks more like a slip, or like
an unrelated name. The skeleton key retrieves the target exactly.

Evidence: `kind`, the gap diff (`gap 4: none → "-"`), `on_boundary` with its probability, the
registry identities and `canonical_equal`, and, where the registry blocks punctuation-only
collisions, `registry_blocks_new: true`, so policy can tell a legacy collision from a fresh one.

## Evaluation

- Boundary head: F1 on held-out separator-stripped registry names, by class.
- Generation: recall@5 and recall@10 against observed hyphenated squats. Because good proposals are
  few, the bar is high at small k.
- Kind head F1 for `structure.hyphen_insert`.
- Gold set: hyphenated squats of popular unhyphenated names as positives. Hard negatives:
  legitimately distinct hyphenated and unhyphenated pairs that both clear popularity thresholds, and
  PyPI/crates.io canonical twins.

## Limits and open questions

- Word segmentation of brand names and acronyms (`gcloud`, `pgx`) is ambiguous, so the boundary head
  will be uncertain on exactly the names attackers like.
- The exact npm punctuation rule, and whether PyPI's newer "too similar" check also covers
  separator-only collisions, must be verified and written into `canonicalise` as registry facts with
  a version and a source.
- Why intentional-leaning: the hyphen sits on the top row under the pinky and is rarely hit by
  accident, and on-boundary insertions are a constructed, readable alternative. An off-boundary insert
  should lower the intent score, and the head learns that.

## See also

- [README.md](README.md): families, modes and the kind head.
- [ho](ho.md), [sep](sep.md), [dhs](dhs.md), [tos](tos.md).
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
