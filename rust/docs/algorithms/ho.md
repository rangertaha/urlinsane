# ho — Hyphen Omission

## Summary

| | |
|---|---|
| Family | Token structure |
| Mode | Learned |
| Rust kind | `structure.hyphen_omit` |
| Intent prior | accidental-leaning |
| Classes | `Domain` (within a label), `Package` (npm, PyPI, crates.io, Go module paths), `Repository`, `Username`, `ContainerImage`, `CiAction` |

A `-` is dropped and the tokens on either side are joined. The teacher drops one hyphen at a time
and then all of them: `one-for-all` gives `onefor-all`, `one-forall` and `oneforall`.

## What it captures

This is the best-documented separator squat in the wild. The 2017 npm malware wave included
`crossenv` for `cross-env`, `babelcli` for `babel-cli` and `nodesass` for `node-sass`. Each is the
target with its hyphen dropped. A developer who remembers the words but not the punctuation types
the run-together form, and an attacker who registered it collects the install.

Class and registry decide whether the variant is a distinct name:

- **PyPI.** `python-dateutil` → `pythondateutil` is a distinct project. PEP 503 folds `-`, `_`
  and `.` into one another but does not fold them into *nothing*, so `ho` always yields a real
  PyPI variant.
- **crates.io.** `serde-json` → `serdejson` is distinct. Only `-` versus `_` is folded.
- **npm.** Distinct by string. But npm refuses new names that differ from an existing package only
  by punctuation, so most fresh `ho` squats are blocked today. The 2017 cases predate the rule.
  Findings now are legacy names, or registries and mirrors that do not apply it.
- **Domain.** `my-bank.com` → `mybank.com` is a new registrable domain. Both are LDH-valid, so every
  `ho` domain variant can be owned.
- **Go module paths.** Only the path element after the host is varied. A hyphen dropped in the host
  is a `Domain` variant of the host node, reached separately.

## The network

L4 class **segmenter** (`models/class/<class>/segmenter`) plus the class **seq2seq**. The segmenter
inputs are the skeleton `x: (B, L)`, the gap labels `s: (B, L-1)` over `{none, "-", "_", "."}`, a kind
token, and `Context` as a `(B, 64)` FiLM embedding (class, registry, target embedding,
language/script). Its heads are `boundary: (B, L-1)`, `sep_now: (B, L-1, 4)` and
`sep_edit: (B, L-1, 4)`.

For `ho`, proposals are gaps with `s = "-"` and `sep_edit = none`. A target with `h` hyphens has
`2^h − 1` omission subsets. The sampler draws subsets by summed gap log-prob, so `cross-env` →
`crossenv` and `node-sass` → `nodesass` rank first, and a five-hyphen name does not enumerate 31
variants it is unlikely anyone types. `Context.registry` shifts `sep_edit` sharply: on npm the
model learns that `-` → none is the common real-world slip. No `(algo, lang | layout)` resolution
applies.

## Training data

- **L0 teacher:** `rust/corpus/ho/_any/<class>.jsonl`. Every single omission plus the
  all-omitted form.
- **L0b observed:** public advisory datasets of known malicious package names (npm, PyPI) aligned to
  their targets. `ho` is one of the most frequent kinds there. Typo-fix commits that add back a
  missing hyphen in a dependency line are another source.
- **Negatives:** legitimately distinct pairs where both forms are popular, long-standing and
  separately maintained. These are mined from `db sync` with popularity and age thresholds on both
  sides.
- **Weighting:** observed ×4. Advisory-derived positives are held out by date for evaluation, so the
  model is tested on squats registered after its training cut-off.

## In the DAG

Generate: `canonicalise` (D) → `split` (D) → `segment` (**NN**) → `propose` (**NN**, subset
sampler over `sep_edit` + class seq2seq) → `class-syntax` (D) → `registry-canonicalise` (D) →
`dedupe` (D) → `rank` (**NN**, char LM) → `intent` (**NN**) → `emit` (D).

Detect: `canonicalise` (D) → `split` (D) → `skeleton-key` (D) ∥ `encode` → `ANN retrieve` (**NN**)
→ `merge` (D) → `edit-op tagger` + `kind head` (**NN**) → `score` (**NN**) → `intent` (**NN**) →
`equivalence` (D) → `apply-policy` (D) → `emit` (D).

## Detection

The tagger emits one `sep_delete("-")` per dropped hyphen, and the kind head fires
`structure.hyphen_omit`. When all separators are gone it also fires `structure.separator`. The
skeleton key makes recall exact: `crossenv` and `cross-env` share the skeleton `crossenv`, so a
lookup against the protected index finds the target without relying on embedding distance.

Evidence: `kind`, the dropped gaps (`gap 5: "-" → none`), the count dropped out of the target's
total, registry identities and `canonical_equal`, and `registry_blocks_new` where npm's punctuation
rule applies. Metadata signals (package age, install scripts, download gap) carry most of the
weight here. The edit is accidental-shaped, so the intent head relies on context to flag a crafted
registration.

## Evaluation

- Generation: recall@3 and recall@10 against date-held-out advisory squats.
- Kind head F1 for `structure.hyphen_omit`, and its overlap with `structure.separator`.
- Detection: recall at a fixed false-positive rate on the gold set, reported for the `ho` slice.
- Gold set: `crossenv`/`cross-env`, `babelcli`/`babel-cli` and `nodesass`/`node-sass` as positives.
  Hard negatives: popular run-together names whose hyphenated twin is an unrelated legitimate
  package.

## Limits and open questions

- Accidental-leaning is about the user's slip. The registration that exploits it is deliberate, so
  the intent head must not let the prior suppress a new, script-bearing `crossenv`.
- The blocked-by-registry flag depends on registry rules that change. They need versioned facts in
  `canonicalise`, not model weights.
- Long multi-hyphen names: is summed gap log-prob well calibrated for subsets of size two or more,
  or does it need a length prior?

## See also

- [README.md](README.md): families, modes and the kind head.
- [hi](hi.md), [sep](sep.md), [do](do.md).
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
