# co — Character Omission

## Summary

- **Family:** Character edit.
- **Mode:** Open.
- **Rust kind:** `edit.omit`.
- **Intent prior:** accidental.
- **Classes:** all text classes.
- **Network:** class editor `models/class/<class>/editor`, leaf level, both directions;
  layout-free.

One character of the intended name is left out.

## What it captures

`google` → `gogle`, `requests` → `reqests`, `kubernetes` → `kubernets`, `github` → `githb`.
Omission is the most common real typo: a key is pressed too lightly, or one of two fast strokes
is dropped. The reader's eye fills in the missing letter, most of all in long names and doubled
letters (`gogle` reads as `google` at a glance).

The teacher (`pkg/typo.CharacterOmission`, wrapped by `internal/plugins/variant/co`) drops each
character in turn: at most `L` variants, all equally likely. Real omissions favour one letter of
a double, unstressed vowels, and the second of two consonants; the first letter is rarely
dropped.

Dropping a `.` between domain labels is not this kind; it is `structure.dot_omit` ([do](do.md)),
an edit to the tree, not to a leaf.

## Walkthrough

**Go test case.** `internal/plugins/variant/co/co_test.go`:

```go
// each character dropped in turn.
func TestGeneratesKnownVariants(t *testing.T) {
	got := co.Spec().Gen("abcd")
	want := []string{"bcd", "acd", "abd", "abc"}
```

`co.Spec()` takes no fixture. `varianttest.Missing` makes it a subset check, though here the
`want` list is the whole space. The file also requires: never return the input, no duplicates,
empty input gives nothing.

**Parse.**

```
abcd              python-dateutil (Package, PyPI)
NAME              NAME
└─ CORE  abcd     └─ CORE_PHRASE
                     ├─ AFFIX_ECO  python
                     └─ CORE (head)
                        ├─ WORD  date
                        └─ WORD  util   ─compound→ date
```

**Typo direction.** On `abcd` the four `want` strings are the typo targets. On
`python-dateutil` the editor samples (log-probs illustrative):

```
python-dateutl    i dropped in WORD util     −1.2
python-dateuil    t dropped in WORD util     −1.9
pyton-dateutil    h dropped in AFFIX_ECO     −2.6   (role-aware: affix slips rank lower)
ython-dateutil    first letter dropped       −5.1   (the teacher ranks it equal)
```

**Correction direction.** `acd` → `<edit.omit> abcd`. On detect, `python-dateutl` is decoded
through the PyPI protected-name trie: `<edit.omit> python-dateutil`, −0.2.

**Detect** (illustrative):

```
candidate  python-dateutl                target   python-dateutil (PyPI)
kind       edit.omit
tree diff  edit leaf WORD "util" (in CORE "dateutil"): omit i at 2
correct    −0.2     forward  −1.2        intent   0.22 (accidental; metadata may raise it)
```

## The network

The class editor at `models/class/<class>/editor`, at **leaf level**: its encoder is the class
trunk (characters with leaf role, tree path and separator), its decoder emits a direction token,
the kind token, then characters. No lexical expert is involved; omission is not tied to a
keyboard, language or script. `[B, L] → [B, L, d]` in, `[B, N, T]` tokens and `[B, N]` log-probs
out.

**Typo direction.** `P(variant | name, edit.omit, context)`. The kind token steers the decoder to
drop one character. A sample that turns out to be another edit is kept with the kind the
correction direction assigns to it.

**Correction direction.** `P(kind, intended | observed, context)`. Given `gogle`, the decoder
emits `edit.omit`, then `google`, restoring the likeliest missing letter.

**Decoding.** Open, masked by the class charset. Class rules are in the mask: an omission that
leaves an empty or too-short name where the registry forbids it is never emitted.

**Context.** `ecosystem / registry` picks the class and its rules. `language / script` conditions
which letters people drop (silent `e` in English). **Resolution** is by class only.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `CORE`, `WORD` and `AFFIX_*` spans, so an omission is located by role.
- **Slot:** Open.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Rank and download gap of the matched target.
- **Adds back:** Confirmed squats as existence entries.

## Training data

- **L0 teacher.** `rust/corpus/co/_any/<class>.jsonl`, low weight. Each pair is a typo example
  and, flipped, a correction example.
- **L0b observed.** Mined typo → fix pairs that align to one deletion. Correction examples
  natively, typo examples flipped. Upweighted: most of the signal is here.
- **Negatives.** Deletions that give a different, established name in the same registry: real
  omissions, but not squats. They train the intent head and the hard-negative set.

## In the DAG

Generate: canonicalise (**D**) → split (**D**) → tokenize + tag (**NN**) → structure permute
(**NN**) → class editor, typo direction, `edit.omit` on the selected leaves (**NN**) → class
mask (**D**) → reassemble (**D**) → merge, dedupe, registry-identity filter (**D**) → intent head
(**NN**) → emit (**D**).

This kind is **lexical**: it edits leaves of the templates the structure model samples
([tokenizer.md](../tokenizer.md#tag-permutations-generating-at-the-structure-level)).

Detect: canonicalise (**D**) → split (**D**) → tokenize + tag (**NN**) → class editor correction
beam over the protected-name trie (**NN**) → backstop: ANN retrieval (**NN**) and exact
structural keys (**D**) → forward check, typo direction (**NN**) → tree diff (**D**) → intent
head (**NN**) → score, apply-policy, emit (**D**).

## Detection

The correction beam returns `(target, edit.omit, log-prob)`; the ANN backstop adds what it
missed. A correction to a name the [lexicon](../lexicon.md) does not know is discarded, and
generated variants carry a registered / unregistered flag from it. The forward check scores
`P(candidate | target, edit.omit, context)`. The finding carries the target, the tree diff
(leaf, role, position, dropped character), and both log-probs. If the dropped character was one
of a doubled pair, the evidence says so: that is the most accidental-looking case. An omission
in a long, rarely typed name rates lower than one in a short, often typed name; the intent head
learns that from popularity in `Context`. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`ss → s`, character level).

## Evaluation

- **Typo hit-rate@N** on held-out observed pairs; must beat the uniform teacher.
- **Teacher-variant recovery:** the teacher's `L` variants in the top N (near 1 for N ≥ L).
- **Correction top-1 / top-5** on observed pairs and known squats, with kind `edit.omit`.
- **Beam vs backstop recall:** found by the trie beam alone versus only through ANN.
- **Precision on hard negatives:** popular-legit pairs one deletion apart.

## Limits and open questions

- For short leaves the space is tiny and the teacher's set is exact. The network earns its place
  by ranking; the teacher set stays the oracle for recovery.
- Omission and misspelling overlap (`definately` vs `definitly`). Correction emits both kind
  tokens with probabilities, and the intent head decides.

## See also

- [README.md](README.md) — directions, decoding modes, families.
- [cr.md](cr.md), [cs.md](cs.md) — the other character edits.
- [do.md](do.md) — dot omission.
- [../networks.md](../networks.md) — the editor and its levels.
- [../tokenizer.md](../tokenizer.md) — name tree, roles, structure permutation.
- [../lexicon.md](../lexicon.md) — protected names and existence checks.
- [../detection.md](../detection.md) — correct-then-match and findings.
- [../data.md](../data.md) — teacher corpus and observed pairs.
