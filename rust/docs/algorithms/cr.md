# cr — Character Repetition

## Summary

- **Family:** Character edit.
- **Mode:** Open.
- **Rust kind:** `edit.repeat`.
- **Intent prior:** accidental.
- **Classes:** all text classes.
- **Network:** class editor `models/class/<class>/editor`, leaf level, both directions;
  layout-free.

One character of the intended name is typed twice.

## What it captures

`google` → `gooogle`, `express` → `expresss`, `flask` → `fllask`, `axios` → `axxios`. A key
bounces or is held too long, or the typist "knows" a letter is doubled and doubles the wrong one.
Nothing is missing and nothing is foreign; the name is only slightly longer, and doubled letters
are read as a unit.

The teacher (`pkg/typo.CharacterRepetition`, wrapped by `internal/plugins/variant/cr`) doubles
each character in turn: at most `L` variants, deduped, all equally likely. Real repetitions
favour letters already doubled (tripling), letters often doubled in the language (`l`, `s`, `t`,
`p` in English), and the end of a word.

## Walkthrough

**Go test case.** `internal/plugins/variant/cr/cr_test.go`:

```go
// each character typed twice.
func TestGeneratesKnownVariants(t *testing.T) {
	got := cr.Spec().Gen("abc")
	want := []string{"aabc", "abbc", "abcc"}
```

`cr.Spec()` takes no fixture. `varianttest.Missing` makes it a subset check; here the `want`
list is the whole space. The file also requires: never return the input, no duplicates, empty
input gives nothing.

**Parse.**

```
abc               express (Package, npm)
NAME              NAME
└─ CORE  abc      └─ CORE  express
```

**Typo direction.** On `abc` the three `want` strings are the typo targets. On `express` the
editor samples (log-probs illustrative):

```
expresss    s tripled at the end     −1.3
exppress    p doubled                −2.2
exxpress    x doubled                −3.4
eexpress    first letter doubled     −4.9   (the teacher ranks all four equally)
```

**Correction direction.** `abbc` → `<edit.repeat> abc`. On detect, `expresss` is decoded through
the npm protected-name trie: `<edit.repeat> express`, −0.2. The decoder must not "correct" a
double that belongs to the name: `express` stays `express`.

**Detect** (illustrative):

```
candidate  expresss                      target   express (npm)
kind       edit.repeat
tree diff  edit leaf CORE "express": repeat s at 6
correct    −0.2     forward  −1.3        intent   0.27 (accidental; new package may raise it)
```

## The network

The class editor at `models/class/<class>/editor`, at **leaf level**: trunk encoder over
characters with leaf role, tree path and separator ([tokenizer](../tokenizer.md)); decoder emits
direction, kind, then characters. `[B, L] → [B, L, d]` in, `[B, N, T]` and `[B, N]` log-probs
out. No lexical expert is involved.

**Typo direction.** `P(variant | name, edit.repeat, context)`: sample N variants with one
character doubled, ranked by how often people make that repeat.

**Correction direction.** `P(kind, intended | observed, context)`: emit `edit.repeat`, then the
name with the extra letter removed.

**Decoding.** Open, masked by the class charset. Class rules are in the mask: a doubled `-` at
label positions 3–4 is reserved in DNS (`xn--`), a doubled `.` is not a name.

**Registry identity.** PyPI under PEP 503 folds runs of `-_.` to one `-`, so `my--pkg` is the
same name as `my-pkg`. The registry-identity filter drops such samples in generate, and
canonicalisation folds them before detect, so they never become findings.

**Context.** `ecosystem / registry` brings the class rules and identity. `language / script`
conditions which letters are plausibly doubled. **Resolution** is by class only.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `CORE` and `WORD` spans.
- **Slot:** Open.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Rank and download gap of the matched target.
- **Adds back:** Confirmed squats as existence entries.

## Training data

- **L0 teacher.** `rust/corpus/cr/_any/<class>.jsonl`, low weight. Typo examples as-is,
  correction examples flipped.
- **L0b observed.** Mined typo → fix pairs that align to one repeated character. Correction
  examples natively, typo examples flipped. Upweighted.
- **Negatives.** Repetitions that normalise to the input under registry rules (tests for the
  identity filter), and repetitions that give an established, different name (intent head).

## In the DAG

Generate: canonicalise (**D**) → split (**D**) → tokenize + tag (**NN**) → structure permute
(**NN**) → class editor, typo direction, `edit.repeat` on the selected leaves (**NN**) → class
mask (**D**) → reassemble (**D**) → merge, dedupe, registry-identity filter (**D**) → intent head
(**NN**) → emit (**D**).

This kind is **lexical**: it edits leaves of the templates the structure model samples
([tokenizer.md](../tokenizer.md#tag-permutations-generating-at-the-structure-level)).

Detect: canonicalise (**D**) → split (**D**) → tokenize + tag (**NN**) → class editor correction
beam over the protected-name trie (**NN**) → backstop: ANN retrieval (**NN**) and exact
structural keys (**D**) → forward check, typo direction (**NN**) → tree diff (**D**) → intent
head (**NN**) → score, apply-policy, emit (**D**).

## Detection

The correction beam returns `(target, edit.repeat, log-prob)`; the ANN backstop adds what it
missed. A correction to a name the [lexicon](../lexicon.md) does not know is discarded, and
generated variants carry a registered / unregistered flag from it. The forward check scores
`P(candidate | target, edit.repeat, context)`. The finding carries the target, the tree diff
(leaf, role, position, repeated character), and both log-probs. When the repeated character is
also a keyboard neighbour of the character on its other side (`as` → `ass`), the keyboard
expert's correction returns `keyboard.insert` ([aci](aci.md)) for the same target. Both kinds go
into the evidence; both are accidental, so the overlap does not change intent. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`s → ss`, character level).

## Evaluation

- **Typo hit-rate@N** on held-out observed pairs.
- **Teacher-variant recovery** in the top N (near 1 for N ≥ L).
- **Correction top-1 / top-5** on observed pairs and known squats (`gooogle.com`), with kind
  `edit.repeat`.
- **Beam vs backstop recall:** found by the trie beam alone versus only through ANN.
- **Identity correctness:** no generated variant equals its input after registry normalisation.
  A hard gate, checked by test.
- **Precision on hard negatives:** popular-legit names that differ by one doubled letter.

## Limits and open questions

- A repeat is also a common deliberate squat (`gooogle.com` is registered on purpose). The
  accidental prior is right for the slip; the intent head uses popularity and registration
  metadata to catch the deliberate cases.
- Repeats of more than one extra letter (`goooogle`) are outside the teacher. Generate them?
- Overlap with [rar](rar.md) and [aci](aci.md) on doubled letters needs one labelling rule for
  observed pairs, so the kind token is trained consistently.

## See also

- [README.md](README.md) — directions, decoding modes, families.
- [co.md](co.md), [cs.md](cs.md) — the other character edits.
- [aci.md](aci.md) — keyboard insertion, which overlaps on repeats.
- [sep.md](sep.md) — registry identity for separators.
- [../networks.md](../networks.md) — the editor and its levels.
- [../tokenizer.md](../tokenizer.md) — name tree, roles, structure permutation.
- [../lexicon.md](../lexicon.md) — protected names and existence checks.
- [../detection.md](../detection.md) — correct-then-match and findings.
- [../data.md](../data.md) — teacher corpus and observed pairs.
