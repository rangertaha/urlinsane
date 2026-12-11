# sep — Separator Substitution

## Summary

| | |
|---|---|
| Family | Token structure |
| Mode | Learned |
| Rust kind | `structure.separator` |
| Intent prior | intentional-leaning |
| Classes | `Package`, `Repository`, `Username`, `ContainerImage`, `CiAction`. Not `Domain`: `_` is not a hostname character, and dot/hyphen swaps there are [dhs](dhs.md). |

The name's word tokens are rejoined with a different separator. The teacher splits on `-`, `_` and
`.`, then rejoins all tokens with each of `-`, `_`, `.` and the empty string, dropping the
original: `my-lib` gives `my_lib`, `my.lib` and `mylib`. A single-token name has nothing to
re-separate. The teacher varies only the core, never the forge or registry qualifier, because
rejoining `github.com/acme/tool` on `-` invents a forge that does not exist.

## What it captures

Which separator a project uses is a convention people half-remember. Python is the sharpest case:
the import name is `my_lib` and the distribution is often `my-lib`. On npm `lodash.merge`,
`lodash-merge` and `lodash_merge` are three names. Whether a `sep` variant is a **different
package** at all is decided entirely by the registry. That makes this kind the clearest example of
why the class `Context` and the kernel's canonicalisation matter:

| Registry | Rule | `my-lib` → `my_lib` | `my-lib` → `my.lib` | `my-lib` → `mylib` |
|---|---|---|---|---|
| PyPI | PEP 503: `[-_.]+` → `-`, lowercase | same project | same project | distinct |
| crates.io | `-` ≡ `_`; `.` not allowed | same crate | invalid | distinct |
| npm | exact string, but new names differing only by punctuation are refused | distinct, usually blocked | distinct, usually blocked | distinct, usually blocked |
| Go module | exact path | distinct | distinct | distinct |
| Docker Hub | lowercase, `[._]`, `__` or runs of `-` between components | distinct | distinct | distinct |
| GitHub owner | alphanumerics and single interior `-` only | invalid | invalid | distinct |

Variants that canonicalise to the target's registry identity are **not packages an attacker can
register**. `pip install my_lib` installs `my-lib`. They must be filtered out of `generate` and never
raised by `detect`. Variants that are distinct but blocked from new registration are a third case:
real, but only as legacy collisions. They are flagged as such, not suppressed.

## The network

L4 class **segmenter** (`models/class/<class>/segmenter`). It is an instance of the edit-op tagger
architecture with per-gap heads, and the class **seq2seq** sits alongside it.

- Input: the separator-stripped skeleton `x: (B, L)` with L = 128; the gap labels `s: (B, L-1)` over
  `{none, "-", "_", "."}`; a kind token; and `Context` as a `(B, 64)` FiLM embedding that carries
  class, registry, target embedding and language/script.
- Encoder `H: (B, L, 256)`; gap features `[H_i ; H_{i+1}] : (B, L-1, 512)`.
- Heads: `boundary: (B, L-1)`, `sep_now: (B, L-1, 4)` (the registry's convention for this gap) and
  `sep_edit: (B, L-1, 4)` (the variant's label for this gap, given the kind).

For `sep`, a proposal relabels the existing separator gaps with another separator. The teacher
relabels uniformly (all gaps get the same new separator). The network may also learn mixed relabels
from observed data. `sep_now` is what makes this kind useful: a name in a registry where `_` is the
convention makes `-` the surprising, attacker-friendly alternative. On PyPI and crates.io, training
against the filtered targets drives `sep_edit` mass away from the canonical-equal labels, so the
sampler stops wasting draws. No `(algo, lang | layout)` resolution applies.

The **edit-op tagger** gains three separator ops for this whole family: `sep_insert(c)`,
`sep_delete(c)` and `sep_substitute(c → c')`, with `c ∈ {"-", "_", "."}`. They are emitted over the
aligned pair, and they are what the kind head reads.

## Training data

- **L0 teacher:** `rust/corpus/sep/_any/<class>.jsonl`, for `Package`, `Repository` and `Username`.
  `ContainerImage` and `CiAction` rows are derived through the same D rejoin over their cores.
- **Convention data:** all synced registry names, used to train `sep_now` with no variant needed.
- **L0b observed:** advisory squats that differ from the target only in separators. On npm and Go
  these are real. On PyPI only the to-empty form survives.
- **Negatives:** every canonical-equal teacher row, labelled `canonical_equal = true`. These teach
  the kind and intent heads that such a pair is identity, not a squat.
- **Weighting:** observed ×4. The empty-separator rows are shared with [ho](ho.md) and [do](do.md),
  and they carry a multi-label target.

## In the DAG

Generate: `canonicalise` (D) → `split` (D) → `segment` (**NN**) → `propose` (**NN**) →
`class-syntax` (D) → `registry-canonicalise` (D) → `dedupe` (D: drop variants whose registry
identity equals the target's; collapse variants that are equal to each other) → `registry-rules`
(D: mark `registry_blocks_new`) → `rank` (**NN**, char LM) → `intent` (**NN**) → `emit` (D).

Detect: `canonicalise` (D) → `split` (D) → `skeleton-key` (D) ∥ `encode` → `ANN retrieve` (**NN**)
→ `merge` (D) → `edit-op tagger` + `kind head` (**NN**) → `score` (**NN**) → `intent` (**NN**) →
`equivalence` (D) → `apply-policy` (D) → `emit` (D).

## Detection

The `equivalence` operator runs before anything is scored. A candidate whose registry identity
equals a protected target's is that target, and it is dropped as an exact match. Otherwise, the
tagger emits `sep_substitute` ops, and the kind head fires `structure.separator`, plus
`structure.dot_hyphen`, `structure.hyphen_omit` or `structure.dot_omit` where those describe it too.

Evidence: `kind` (all fired labels), the per-gap substitutions, both raw names and both registry
identities, `canonical_equal`, `registry_blocks_new`, and the registry convention (`sep_now`) for
the target. In SARIF these go in the result's `properties`, so a reviewer sees why `my_lib` was
cleared while `mylib` was not.

## Evaluation

- `sep_now` accuracy per registry (convention modelling).
- Canonical-duplicate rate before the filter, per registry. It should be near zero for PyPI and
  crates.io, and it is tracked as a direct test of Context sensitivity.
- Kind head F1 for `structure.separator`, with its confusion against the other structure kinds.
- Gold set: npm separator-only squats as positives. Hard negatives: PyPI and crates.io canonical
  twins (must never fire), and legitimate npm sibling packages under one maintainer.

## Limits and open questions

- Registry rules drift. PyPI has added a stricter "too similar" check on new names. Its exact folding
  (separators, confusable digits) must be confirmed and versioned in `canonicalise`.
- Runs of separators (`a__b`, `a--b`, both allowed by Docker) do not fit a single label per gap.
  Does the label set need a `run` marker?
- Why intentional-leaning: `-` and `_` share a key on most layouts, so a shift slip is possible, but
  `.` versus `-`/`_` is not a slip, and the registrations that exploit a convention swap are chosen.
  Context can move the prior either way.

## See also

- [README.md](README.md): families, modes and the kind head.
- [di](di.md), [do](do.md), [dhs](dhs.md), [hi](hi.md), [ho](ho.md), [tos](tos.md).
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
