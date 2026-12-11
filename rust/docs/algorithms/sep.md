# sep — Separator Substitution

## Summary

| | |
|---|---|
| Family | Token structure |
| Mode | Open |
| Rust kind | `structure.separator` |
| Intent prior | intentional-leaning |
| Classes | `Package`, `Repository`, `Username`, `ContainerImage`, `CiAction`. Not `Domain`: `_` is not a hostname character, and dot/hyphen swaps there are [dhs](dhs.md). |
| Network | trunk parse heads (gap head) + class editor, structure level (relabel every edge separator); no expert. Both directions. |

The name's word tokens are rejoined with a different separator. The teacher splits on `-`, `_` and
`.`, then rejoins all tokens with each of `-`, `_`, `.` and the empty string, dropping the
original. A single-token name has nothing to re-separate. The teacher varies only the core, never
the forge or registry qualifier: rejoining `github.com/acme/tool` on `-` invents a forge.

## What it captures

Which separator a project uses is a convention people half-remember. Python is the sharpest case:
the import name is `my_lib` and the distribution is often `my-lib`. On npm `lodash.merge`,
`lodash-merge` and `lodash_merge` are three names. Whether a `sep` variant is a **different
package** at all is decided by the registry:

| Registry | Rule | `my-lib` → `my_lib` | `my-lib` → `my.lib` | `my-lib` → `mylib` |
|---|---|---|---|---|
| PyPI | PEP 503: `[-_.]+` → `-`, lowercase; new names equal to an existing one with separators removed are refused | same project | same project | distinct, blocked if new |
| crates.io | `-` ≡ `_`; `.` not allowed | same crate | invalid | distinct |
| npm | exact string, but new names differing only by punctuation are refused | distinct, usually blocked | distinct, usually blocked | distinct, usually blocked |
| Go module | exact path | distinct | distinct | distinct |
| Docker Hub | lowercase, `[._]`, `__` or runs of `-` between components | distinct | distinct | distinct |
| GitHub owner | alphanumerics and single interior `-` only | invalid | invalid | distinct |

Variants that canonicalise to the target's registry identity are **not packages an attacker can
register**: `pip install my_lib` installs `my-lib`. Generate filters them out and detect never
raises them. Variants that are distinct but blocked from new registration are real only as legacy
collisions; they are flagged, not suppressed.

## Walkthrough

**Go test case** (`internal/plugins/variant/sep/sep_test.go`):

```go
// every separator normalised to each of the others.
func TestGeneratesKnownVariants(t *testing.T) {
	got := sep.Spec().Gen("a-b_c")
	want := []string{"a-b-c", "a_b_c", "a.b.c", "abc"}
```

It is a subset check (`varianttest.Missing`). Every edge gets the same new separator, so mixed
relabels such as `a_b-c` are not teacher outputs. The same file requires that generate never
returns its input (`a-b_c`, `example`, `example.com`), never returns a duplicate, and returns
nothing for `""`. No fixtures are used.

**Parse.** `a-b_c` has three leaves with edges `-` and `_`; npm `lodash.merge` is a core with a
role affix:

```
NAME                       NAME (Package, npm)
├─ WORD a                  └─ CORE_PHRASE
├─ WORD b   (sep "-")         ├─ CORE lodash
└─ WORD c   (sep "_")         └─ WORD merge  ─modifies→ lodash   (sep ".")
```

**Typo direction.** The Go outputs are training targets: relabel both edges to `-`, `_`, `.` or
none. For `lodash.merge` the editor ranks by registry convention (illustrative): `lodash-merge`
−0.8 (`-` is npm's commonest separator), `lodashmerge` −1.6, `lodash_merge` −3.2. On PyPI the same
editor puts almost no mass on `-`/`_`/`.` relabels, because they are the same project.

**Correction direction.** `a_b_c` → `<structure.separator> a-b_c`: kind token first, then the
**intended separator per edge**. For the squat `lodash-merge` the trie-constrained beam ends on
`<structure.separator> lodash.merge`, because only that spelling is in the protected trie.

**Detect** (illustrative):

```
candidate  lodash-merge (npm)     target  lodash.merge (protected, Package)
kind       structure.separator    (also structure.dot_hyphen, −1.1)
tree diff  relabel edge CORE "lodash" ← WORD "merge": "." → "-"
log P      correct −0.4   forward −0.8
evidence   canonical_equal: no   registry_blocks_new: yes (legacy)   exists: yes   intent 0.72
```

## The network

In the **name tree** ([../tokenizer.md#the-name-tree](../tokenizer.md#the-name-tree)) a `sep`
variant **relabels the separator on the edges between sibling leaves**. Per class (see
[../networks.md](../networks.md)):

- **Trunk parse heads** (`models/class/<class>/trunk`), shared by every token-structure kind. Input:
  the separator-stripped characters `[B, L]` (L = 128) with the observed separator per gap, the
  `split` roles, gazetteer features from the [lexicon](../lexicon.md) (`WORD`, `CORE` matches),
  and `Context` as a prefix token (class, registry, target embedding, language/script). The **gap
  head** `[B, L−1, 5]` gives no boundary, or a boundary with `none`, `-`, `_`, `.`: the registry's
  convention for that gap. The role and arc heads build the tree.
- **Editor** (`models/class/<class>/editor`). At the **structure level** the decoder emits
  `<direction> <kind>`, then one `relabel EDGE c → c'` per changed edge. It can learn mixed relabels
  from observed data. The gap head's convention is what makes this kind useful: where `_` is the
  convention, `-` is the surprising, attacker-friendly alternative. On PyPI and crates.io, training
  against filtered targets drives mass away from canonical-equal relabels.

**Typo direction.** Relabel edges of the name: `my-lib` → `my_lib`, `mylib`.

**Correction direction.** The decoder emits `structure.separator`, then predicts the intended
separator on each edge of the observed name.

The gap diff between two names is written in three ops: `sep_insert(c)`, `sep_delete(c)` and
`sep_substitute(c → c')`, `c ∈ {"-", "_", "."}`. No `(algo, lang | layout)` resolution applies.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `WORD` and `CORE`, and the registry of the name.
- **Slot:** Open, over gaps.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Each registry's canonicalisation rule (PyPI PEP 503, crates `-`/`_`), held on its `registry` record ([data.md](../data.md#schema--tables-and-relations)).
- **Adds back:** Confirmed squats as existence entries.

## Training data

- **L0 teacher:** `rust/corpus/sep/_any/<class>.jsonl` for `Package`, `Repository` and `Username`;
  typo examples as written, correction examples flipped. `ContainerImage` and `CiAction` rows are
  derived through the same rejoin over their cores.
- **Convention data:** every name in the lexicon's `PACKAGE` role, used to train the gap head.
- **L0b observed:** advisory squats that differ from the target only in separators (correction
  pairs natively). On npm and Go these are real; on PyPI only the to-empty form survives.
- **Negatives:** every canonical-equal teacher row, labelled `canonical_equal = true`.
- **Weighting:** observed ×4. The empty-separator rows are shared with [ho](ho.md) and [do](do.md);
  their correction targets carry more than one kind token.

## In the DAG

Generate: `canonicalise` (D) → `split` (D) → `tokenize + tag` (**NN**) → `structure permute`
(**NN**, editor: relabel edge separators) → [per template] `lexical kinds` (**NN**) → `reassemble`
(D) → `class-syntax` (D) → `registry-canonicalise` (D) → `dedupe` (D: drop variants whose registry
identity equals the target's; collapse equal variants) → `registry-rules` (D: mark
`registry_blocks_new`) → `exists` (D: lexicon lookup, registered or not) → `intent` (**NN**) →
`emit` (D).

Detect: `canonicalise` (D) → `split` (D) → `equivalence` (D) → `tokenize + tag` (**NN**) →
`correct` (**NN**, editor, protected-name trie) ∥ `skeleton-key` (D) ∥ `encode` (**NN**) →
`ANN retrieve` (**NN**) → `merge` (D) → `forward-check` (**NN**, typo) → `align` (**NN**) → `tree-diff`
(D) → `intent` (**NN**) → `metadata` (D) → `apply-policy` (D) → `emit` (D).

## Detection

`equivalence` runs first: a candidate whose registry identity equals a protected target's is that
target, dropped as an exact match. Otherwise the trie-constrained correction beam returns the target
with `structure.separator`, and also `structure.dot_hyphen`, `structure.hyphen_omit` or
`structure.dot_omit` where those describe the same edit, each with its own log-prob. The
**separator skeleton key** is the exact backstop for separator-only variants.

Evidence: `kind` (all hypotheses), the per-gap ops, the tree diff naming **which parts each changed
separator sits between**, both raw names and registry identities, `canonical_equal`,
`registry_blocks_new`, `exists`, the registry convention per gap, and correction and forward
log-probs. In SARIF these go in `properties`, so a reviewer sees why `my_lib` was cleared while
`mylib` was not. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`_` → `-` on npm, structure level, or the keystroke pattern `Shift+[-] → [-]`).

## Evaluation

- **Typo:** hit-rate@10 against observed separator squats; teacher-variant recovery; the
  canonical-duplicate rate before the filter, per registry (near zero for PyPI and crates.io).
- **Correction:** top-1 and top-5 intended name and kind on observed pairs and known squats;
  per-edge intended-separator accuracy, per registry.
- **Beam vs backstop:** recall from the trie beam, the skeleton key, and combined.
- Gold set: npm separator-only squats as positives. Hard negatives: PyPI and crates.io canonical
  twins (must never fire), and legitimate npm sibling packages under one maintainer.

## Limits and open questions

- Registry rules drift. PyPI's "too similar" check on new names (separators removed, `l`/`i` → `1`,
  `o` → `0`) and npm's punctuation rule must be versioned in `canonicalise`.
- Runs of separators (`a__b`, `a--b`, both allowed by Docker) do not fit one label per gap. Does the
  label set need a `run` marker?
- Why intentional-leaning: `-` and `_` share a key on most layouts, so a shift slip is possible, but
  `.` versus `-`/`_` is not a slip, and registrations that exploit a convention swap are chosen.

## See also

- [README.md](README.md): the two directions, decoding modes and detection.
- [di](di.md), [do](do.md), [dhs](dhs.md), [hi](hi.md), [ho](ho.md), [tos](tos.md).
- [../tokenizer.md](../tokenizer.md), [../lexicon.md](../lexicon.md): the name tree and known tokens.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
