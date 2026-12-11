# ho — Hyphen Omission

## Summary

| | |
|---|---|
| Family | Token structure |
| Mode | Open |
| Rust kind | `structure.hyphen_omit` |
| Intent prior | accidental-leaning |
| Classes | `Domain` (within a label), `Package` (npm, PyPI, crates.io, Go module paths), `Repository`, `Username`, `ContainerImage`, `CiAction` |
| Network | trunk parse heads (gap head) + class editor, structure level (drop a `-` edge); no expert. Both directions. |

A `-` is dropped and the tokens on either side are joined. The teacher drops one hyphen at a time
and then all of them.

## What it captures

This is the best-documented separator squat in the wild. The 2017 npm malware wave included
`crossenv` for `cross-env`, `babelcli` for `babel-cli` and `nodesass` for `node-sass`. A developer
who remembers the words but not the punctuation types the run-together form, and an attacker who
registered it collects the install.

Class and registry decide whether the variant is a distinct name:

- **PyPI.** `python-dateutil` → `pythondateutil` is a distinct name: PEP 503 folds `-`, `_` and `.`
  into one another but not into *nothing*. PyPI still refuses a *new* project whose name, with
  separators removed (and `l`/`i` → `1`, `o` → `0`), matches an existing one, so fresh `ho` squats
  of existing projects are blocked as on npm; findings are legacy names and mirrors.
- **crates.io.** `serde-json` → `serdejson` is distinct. Only `-` versus `_` is folded.
- **npm.** Distinct by string, but npm refuses new names that differ from an existing one only by
  punctuation, so most fresh `ho` squats are blocked. Findings now are legacy names, or registries
  and mirrors that do not apply the rule.
- **Domain.** `my-bank.com` → `mybank.com` is a new registrable domain; every `ho` domain variant
  can be owned.
- **Go module paths.** Only path elements after the host vary; the host is a `Domain` node.

## Walkthrough

**Go test case** (`internal/plugins/variant/ho/ho_test.go`):

```go
// each hyphen removed, and all of them.
func TestGeneratesKnownVariants(t *testing.T) {
	got := ho.Spec().Gen("a-b-c")
	want := []string{"ab-c", "a-bc", "abc"}
```

It is a subset check (`varianttest.Missing`), so Go may emit more. The same file requires that
generate never returns its input (`a-b-c`, `example`, `example.com`), never returns a duplicate, and
returns nothing for `""`. No fixtures are used.

**Parse.** `a-b-c` has three leaves joined by `-` edges; npm `cross-env` is a core of two words:

```
NAME                       NAME (Package, npm)
├─ WORD a                  └─ CORE_PHRASE
├─ WORD b   (sep "-")         └─ CORE cross-env
└─ WORD c   (sep "-")            ├─ WORD cross
                                 └─ WORD env  ─compound→ cross   (sep "-")
```

**Typo direction.** The Go outputs are training targets: drop edge a–b, drop edge b–c, drop both.
For `cross-env` there is one edge, so the editor's job is to rank `crossenv` against other kinds;
for a longer name such as `eslint-plugin-react` it ranks subsets (illustrative):
`eslintplugin-react` −1.4, `eslint-pluginreact` −1.9, `eslintpluginreact` −2.6. The teacher gives
all three equal weight.

**Correction direction.** `ab-c` → `<structure.hyphen_omit> a-b-c`: kind token first, then the
dropped edge restored. For the squat `crossenv` the trunk finds the unmarked boundary `cross|env`,
and the trie-constrained beam ends on `<structure.hyphen_omit> cross-env`.

**Detect** (illustrative):

```
candidate  crossenv (npm)         target  cross-env (protected, Package)
kind       structure.hyphen_omit  (also structure.separator, −1.8)
tree diff  relabel edge WORD "cross" ─compound→ WORD "env": "-" → none
log P      correct −0.1   forward −0.7
evidence   dropped 1 of 1   registry_blocks_new: legacy name   install script: yes   intent 0.88
```

## The network

In the **name tree** ([../tokenizer.md#the-name-tree](../tokenizer.md#the-name-tree)) `ho`
**relabels the separator on an edge between sibling leaves** from `-` to none, for example the
`attaches_to` edge between `CORE babel` and `AFFIX_ROLE cli`. Per class (see
[../networks.md](../networks.md)):

- **Trunk parse heads** (`models/class/<class>/trunk`): the gap head finds boundaries, including
  the unmarked ones in an observed run-together name (helped by `WORD`/`CORE` gazetteer matches
  from the [lexicon](../lexicon.md)); the role head tags the parts either side.
- **Editor** (`models/class/<class>/editor`). At the **structure level** the decoder emits
  `<direction> <kind>`, then one `relabel EDGE "-" → none` per dropped hyphen. A target with `h`
  hyphens has `2^h − 1` omission subsets; the editor samples them by log-prob, so a five-hyphen name
  does not enumerate 31 variants nobody types. `Context.registry` shifts it sharply: on npm, `-` →
  none is the common slip, and dropping the edge to an `AFFIX_ROLE` is a frequent shape. The **leaf
  level** and experts handle combined edits.

**Typo direction.** Sample subsets of `-` edges and relabel them none.

**Correction direction.** The decoder emits `structure.hyphen_omit`, then the gap head's predicted
boundaries tell it where to put `-` back. No `(algo, lang | layout)` resolution applies.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `WORD` and `CORE`.
- **Slot:** Open, over gaps.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Registry canonicalisation, so a merge that is the same package is dropped.
- **Adds back:** Confirmed squats as existence entries.

## Training data

- **L0 teacher:** `rust/corpus/ho/_any/<class>.jsonl`. Every single omission plus the all-omitted
  form; typo examples as written, correction examples flipped. `Domain` rows from
  `datasets corpus --whole-host` (`"scope": "host"`) add subdomain labels.
- **L0b observed:** advisory datasets of known malicious package names (npm, PyPI) aligned to their
  targets, where `ho` is among the most frequent kinds, and typo-fix commits that add back a missing
  hyphen in a dependency line. Both are correction pairs natively.
- **Negatives:** distinct pairs where both forms are popular, long-standing and separately
  maintained, mined from `db sync` with popularity and age thresholds on both sides.
- **Weighting:** observed ×4. Advisory positives are held out by date, so the networks are tested on
  squats registered after the training cut-off.

## In the DAG

Generate: `canonicalise` (D) → `split` (D) → `tokenize + tag` (**NN**) → `structure permute`
(**NN**, editor: drop `-` on a subset of edges) → [per template] `lexical kinds` (**NN**) →
`reassemble` (D) → `class-syntax` (D) → `registry-canonicalise` (D) → `dedupe` (D) → `exists` (D:
[lexicon](../lexicon.md) lookup, registered or not) → `intent` (**NN**) → `emit` (D).

Detect: `canonicalise` (D) → `split` (D) → `tokenize + tag` (**NN**) → `correct` (**NN**, editor,
protected-name trie) ∥ `skeleton-key` (D) ∥ `encode` (**NN**) → `ANN retrieve` (**NN**) → `merge` (D) →
`forward-check` (**NN**, typo) → `align` (**NN**) → `tree-diff` (D) → `equivalence` (D) → `intent`
(**NN**) → `metadata` (D) → `apply-policy` (D) → `emit` (D).

## Detection

The trie-constrained correction beam returns the target with `structure.hyphen_omit`; when every
separator is gone it also returns `structure.separator` (except on `Domain`, which `sep` does not
cover), each with its log-prob. The **separator
skeleton key** is the exact backstop: `crossenv` and `cross-env` share the skeleton `crossenv`. The
forward check scores the omission in the typo direction.

Evidence: `kind`, the dropped gaps and how many of the target's hyphens they are, the tree diff
naming the parts each dropped hyphen sat between, correction and forward log-probs, registry
identities and `canonical_equal`, and `registry_blocks_new` where npm's or PyPI's rule applies. Metadata
(package age, install scripts, download gap) carries most of the weight: the edit is
accidental-shaped, so the intent head relies on context to flag a crafted registration. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (a `-` dropped between two words, structure level).

## Evaluation

- **Typo:** hit-rate@3 and @10 against date-held-out advisory squats; teacher-variant recovery.
- **Correction:** top-1 and top-5 intended name and kind on observed pairs and known squats; overlap
  with `structure.separator` on all-dropped variants.
- **Beam vs backstop:** recall from the trie beam, the skeleton key, and combined; detection recall
  at a fixed false-positive rate for the `ho` slice.
- Gold set: `crossenv`/`cross-env`, `babelcli`/`babel-cli` and `nodesass`/`node-sass` as positives.
  Hard negatives: popular run-together names whose hyphenated twin is an unrelated package.

## Limits and open questions

- Accidental-leaning is about the user's slip. The registration that exploits it is deliberate, so
  the intent head must not let the prior suppress a new, script-bearing `crossenv`.
- The blocked-by-registry flag depends on registry rules that change; they need versioned facts in
  `canonicalise`, not model weights.
- Long multi-hyphen names: is the editor's subset log-prob calibrated for subsets of two or more,
  or does it need a length prior?

## See also

- [README.md](README.md): the two directions, decoding modes and detection.
- [hi](hi.md), [sep](sep.md), [do](do.md).
- [../tokenizer.md](../tokenizer.md), [../lexicon.md](../lexicon.md): the name tree and known tokens.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
