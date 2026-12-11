# di — Dot Insertion

## Summary

| | |
|---|---|
| Family | Token structure |
| Mode | Open |
| Rust kind | `structure.dot_insert` |
| Intent prior | mixed |
| Classes | `Domain`, `Email` (local part), `Package` (where the registry allows `.`), `Repository` (repo name only), `Username` (where the platform allows `.`) |
| Network | trunk parse heads (gap head) + class editor, structure level (split a label); no expert. Both directions. |

A `.` appears in a gap that had no separator. In most classes that is one extra character. In a
`Domain` it is a structural change: it splits a label in two and moves the registrable boundary.

## What it captures

The teacher puts a dot into every interior gap of the varied core and drops the edge positions,
because a leading or trailing dot names nothing. In its default `label` scope the core of a domain
is the registrable label only, so `example.com` gives `exa.mple.com`, `ex.ample.com`, and so on. The
`--whole-host` scope also varies the subdomain labels (`ww.w.example.com`). The effect depends on
the class:

- **Domain.** `exa.mple.com` is the host `exa` under the registrable domain `mple.com`. Whoever owns
  `mple.com` controls it, and that is not the owner of `example.com`. A dot inserted into the
  subdomain prefix (`ww.w.example.com`) leaves the registrable domain unchanged, so nobody but the
  target's owner can serve it. The first is a threat, the second is noise.
- **Email.** `john.smith@gmail.com` and `johnsmith@gmail.com` are one mailbox, because Gmail
  ignores dots in the local part. On most other providers they are two mailboxes.
- **Package.** npm allows `.` (`lodash.merge`), so `nodesass` → `node.sass` is a new name. PyPI
  folds `.` with `-` and `_` (PEP 503), so a dot only makes a distinct project where there was no
  separator. crates.io forbids `.`. In a Go module path a dot in the first element makes it a host.

Why it fools people: a dot reads as an ordinary separator, and readers check the left side of a host,
not where the registrable domain starts.

## Walkthrough

**Go test case** (`internal/plugins/variant/di/di_test.go`):

```go
// a dot inserted at each interior gap.
func TestGeneratesKnownVariants(t *testing.T) {
	got := di.Spec().Gen("abc")
	want := []string{"a.bc", "ab.c"}
```

It is a subset check (`varianttest.Missing`), so Go may emit more. The same file states rules the
Rust side keeps: generate never returns its input (`abc`, `example`, `example.com`), never returns a
duplicate, and returns nothing for `""`. No fixtures are used.

**Parse.** `abc` is one leaf with no predicted boundary; `paypal.com` is a host whose core the
trunk's gap head splits into two words:

```
NAME                       HOST paypal.com
└─ CORE abc                └─ REGISTRABLE
                              ├─ LABEL
                              │  └─ CORE paypal
                              │     ├─ WORD pay
                              │     └─ WORD pal  ─compound→ pay
                              └─ SUFFIX com
```

**Typo direction.** Both Go outputs are training targets: each is a structure edit `split CORE
"abc" at gap 1 | 2`. For `paypal.com` the editor ranks split points instead of treating them
uniformly (illustrative): `pay.pal.com` −1.0 (on the `compound` edge), `paypa.l.com` −3.6,
`p.aypal.com` −4.1. The teacher would give all five gaps equal weight.

**Correction direction.** `a.bc` → `<structure.dot_insert> abc`: the decoder emits the kind token,
then merges the two labels back. For the squat `pay.pal.com`, the trie-constrained beam can only end
on a protected name: `<structure.dot_insert> paypal.com`.

**Detect** (illustrative):

```
candidate  pay.pal.com            target  paypal.com (protected, Domain)
kind       structure.dot_insert
tree diff  split LABEL CORE "paypal" → "pay" · "pal"; REGISTRABLE paypal.com → pal.com
log P      correct −0.3   forward −1.0
evidence   registrable_changed: yes   attacker_ownable: needs lookup   intent 0.55
```

## The network

In the **name tree** ([../tokenizer.md#the-name-tree](../tokenizer.md#the-name-tree)) a `di`
variant **splits a label node** in two, and for a `Domain` the `REGISTRABLE` node moves. It is a
structure-level edit. Two networks take part, per class (see [../networks.md](../networks.md)):

- **Trunk parse heads** (`models/class/<class>/trunk`): the gap head `[B, L−1, 5]` (no boundary,
  or a boundary with `none`, `-`, `_`, `.`), the role head and the arc head build the tree. For
  `Domain`, PSL boundary features `(B, L-1, 2)` are inputs; `WORD`/`CORE` gazetteer matches from
  the [lexicon](../lexicon.md) help place word boundaries. `Context` is a prefix token.
- **Editor** (`models/class/<class>/editor`). At the **structure level** its decoder emits
  `<direction> <kind>`, then the edit: `split LABEL @gap "."`. The gap head's boundary
  probabilities are features, so splits land on word boundaries. At the **leaf level** (and through
  the lexical experts) it handles a dot insertion combined with another edit (`exa.mpel.com`).

**Typo direction.** Sample splits; each relabels one gap from no separator to `"."`. Log-prob is
the structure edit plus any leaf edits.

**Correction direction.** The decoder emits `structure.dot_insert`, then merges adjacent labels
back. On `detect` the intended name is decoded through the protected-name trie.

No `(algo, lang | layout)` resolution applies; language enters only through `Context`.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `SUBDOMAIN`, `SUFFIX` and `WORD`, to tell a new label from a split word.
- **Slot:** Open, over gaps; validity comes from the PSL roles.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Whether the result's registrable part is owned by someone else (via `DOMAIN` existence).
- **Adds back:** Confirmed squats as existence entries.

## Training data

- **L0 teacher:** `rust/corpus/di/_any/<class>.jsonl`. Every interior gap uniformly: the support,
  not the distribution. `Domain` rows come in both scopes: `"scope": "label"` (default) and
  `"scope": "host"` from `datasets corpus --whole-host`, which covers the subdomain prefix.
- **Both directions:** each teacher pair is a typo example and, flipped, a correction example;
  parsed on both sides, a structure edit (one label → two).
- **L0b observed:** typo-fix pairs where the fix removes a stray period (correction pairs natively),
  plus mined lookalike domains whose registrable part plus subdomain spells a protected label.
- **Conventions:** the gap head trains on registry and zone listings (npm writes `lodash.merge`).
- **Negatives:** pairs with equal registry identity (PyPI `a.b` vs `a-b`), and domain insertions
  that leave the registrable domain unchanged.
- **Weighting:** observed ×4 over teacher. `Domain` rows are reweighted by whether the new
  registrable domain is delegable (not itself a public suffix).

## In the DAG

Generate: `canonicalise` (D) → `split` (D) → `tokenize + tag` (**NN**, trunk parse heads) →
`structure permute` (**NN**, editor: split a label node) → [per template] `lexical kinds` (**NN**,
editor leaf level / experts) → `reassemble` (D) → `class-syntax` (D: LDH 1–63, registry charsets) →
`registrable` (D: recompute the PSL split, drop variants whose registrable domain is unchanged) →
`registry-canonicalise` (D) → `dedupe` (D, by registry identity) → `exists` (D:
[lexicon](../lexicon.md) lookup, registered or not) → `intent` (**NN**) → `emit` (D).

Detect: `canonicalise` (D) → `split` (D) → `tokenize + tag` (**NN**) → `correct` (**NN**, editor,
protected-name trie) ∥ `skeleton-key` (D) ∥ `encode` (**NN**) → `ANN retrieve` (**NN**) → `merge` (D) →
`forward-check` (**NN**, editor, typo) → `align` (**NN**) → `tree-diff` (D) → `equivalence` (D) →
`intent` (**NN**) → `metadata` (D) → `apply-policy` (D) → `emit` (D).

## Detection

The trie-constrained correction beam merges the split labels and can only reach real targets. The
backstop is the **separator skeleton key**: every separator-only variant shares its target's
skeleton, so an exact lookup finds the target when the beam misses it. ANN retrieval covers
combined edits. The forward check scores the split in the typo direction.

Evidence: `kind`, the gap diff (`gap 3: none → "."`), the tree diff, correction and forward
log-probs, registry identities, `canonical_equal`, and for `Domain` `registrable_changed` and
`attacker_ownable`. A `Domain` variant whose registrable domain is unchanged is never a finding, and
an `Email` variant on a dot-folding provider is the same mailbox. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (a `.` inserted at a word boundary, structure level).

## Evaluation

- **Typo:** hit-rate@10 and @50 against L0b observed pairs after the D filters; teacher-variant
  recovery per scope (the Go `want` cases must be in the support).
- **Correction:** top-1 and top-5 intended name and kind on observed pairs and known lookalike
  domains; confusion with `structure.separator`.
- **Beam vs backstop:** recall from the trie beam alone, the skeleton key alone, and combined.
- Gold set: `Domain` positives whose new registrable domain was registered. Hard negatives: dotted
  npm names whose undotted form is an unrelated package, Gmail dot-variants, and same-registrable
  subdomain insertions.

## Limits and open questions

- Ownability depends on the live zone; the online `lookup` (later) closes that gap.
- Should `Email` provider rules (Gmail-style dot folding) live in `canonicalise` or in a provider
  table owned by the `Email` class?
- The kind is language-free, so the corpus path uses `_any` ([corpus paths](README.md#corpus-paths)).

## See also

- [README.md](README.md): the two directions, decoding modes and detection.
- [do](do.md), [dhs](dhs.md), [sep](sep.md): the other dot and separator kinds.
- [../tokenizer.md](../tokenizer.md), [../lexicon.md](../lexicon.md): the name tree and known tokens.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
