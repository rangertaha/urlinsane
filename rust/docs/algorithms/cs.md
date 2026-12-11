# cs — Character Swapping

## Summary

- **Family:** Character edit.
- **Mode:** Open.
- **Rust kind:** `edit.transpose`.
- **Intent prior:** accidental.
- **Classes:** all text classes.
- **Network:** class editor `models/class/<class>/editor`, leaf level, both directions;
  layout-free.

Two adjacent characters of the intended name are typed in the wrong order.

## What it captures

`google` → `goolge`, `django` → `djnago`, `numpy` → `nupmy`, `requests` → `reqeusts`. The two
keystrokes race and the second lands first. Every letter is present and the first and last are
in place, and readers recognise words with interior letters scrambled.

The teacher (`pkg/typo.CharacterSwapping`, wrapped by `internal/plugins/variant/cs`) swaps each
adjacent pair in turn: at most `L-1` variants (a swap of two equal letters is dropped), all
equally likely. Real transpositions happen most at bigrams typed by alternating hands, and least
at the start of a word.

## Walkthrough

**Go test case.** `internal/plugins/variant/cs/cs_test.go`:

```go
// each adjacent pair transposed.
func TestGeneratesKnownVariants(t *testing.T) {
	got := cs.Spec().Gen("abcd")
	want := []string{"bacd", "acbd", "abdc"}
```

`cs.Spec()` takes no fixture. `varianttest.Missing` makes it a subset check; here the `want`
list is the whole space. The file also requires: never return the input, no duplicates, empty
input gives nothing.

**Parse.**

```
abcd              requests (Package, PyPI)
NAME              NAME
└─ CORE  abcd     └─ CORE  requests
```

**Typo direction.** On `abcd` the three `want` strings are the typo targets. On `requests` the
editor samples (log-probs illustrative):

```
reqeusts    ue → eu, hands alternate     −1.0
requetss    st → ts                      −1.4
reuqests    qu → uq                      −2.1
erquests    first pair                   −4.7   (the teacher ranks all of them equally)
```

**Correction direction.** `acbd` → `<edit.transpose> abcd`. On detect, `reqeusts` is decoded
through the PyPI protected-name trie: `<edit.transpose> requests`, −0.07. A transpose is one
edit to the decoder, not two substitutions, because the kind token names it.

**Detect** (illustrative):

```
candidate  reqeusts                      target   requests (PyPI)
kind       edit.transpose
tree diff  edit leaf CORE "requests": transpose e,u at 3
correct    −0.07    forward  −1.0        intent   0.20 (accidental)
```

## The network

The class editor at `models/class/<class>/editor`, at **leaf level**: trunk encoder over
characters with leaf role, tree path and separator ([tokenizer](../tokenizer.md)); decoder emits
direction, kind, then characters. `[B, L] → [B, L, d]` in, `[B, N, T]` and `[B, N]` log-probs
out. No lexical expert is involved.

**Typo direction.** `P(variant | name, edit.transpose, context)`: sample N variants with one
adjacent pair swapped, ranked by how often that bigram is raced.

**Correction direction.** `P(kind, intended | observed, context)`: emit `edit.transpose`, then
the name with the pair restored.

The editor has no key geometry. It learns the bigram effect from observed data: hand-alternating
bigrams are mostly the common bigrams of the language, so `language / script` in `Context`
carries most of that signal.

**Decoding.** Open, masked by the class charset. The mask blocks swaps that break class rules: a
`-` or `.` moved to the start or end of a label, a digit moved to the front where the registry
forbids it. **Resolution** is by class only.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `CORE` and `WORD` spans.
- **Slot:** Open.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Rank and download gap of the matched target.
- **Adds back:** Confirmed squats as existence entries.

## Training data

- **L0 teacher.** `rust/corpus/cs/_any/<class>.jsonl`, low weight. Typo examples as-is,
  correction examples flipped.
- **L0b observed.** Mined typo → fix pairs that align to one adjacent transposition. Correction
  examples natively, typo examples flipped. Common in the GitHub Typo Corpus (`teh`, `adn`), so
  this kind has more observed data than most. Upweighted.
- **Negatives.** Swaps that give an established, different name, and non-adjacent swaps. A swap
  of whole tokens is `structure.token_order` ([tos](tos.md)), a structure-level edit.

## In the DAG

Generate: canonicalise (**D**) → split (**D**) → tokenize + tag (**NN**) → structure permute
(**NN**) → class editor, typo direction, `edit.transpose` on the selected leaves (**NN**) → class
mask (**D**) → reassemble (**D**) → merge, dedupe, registry-identity filter (**D**) → intent head
(**NN**) → emit (**D**).

This kind is **lexical**: it edits leaves of the templates the structure model samples
([tokenizer.md](../tokenizer.md#tag-permutations-generating-at-the-structure-level)).

Detect: canonicalise (**D**) → split (**D**) → tokenize + tag (**NN**) → class editor correction
beam over the protected-name trie (**NN**) → backstop: ANN retrieval (**NN**) and exact
structural keys (**D**) → forward check, typo direction (**NN**) → tree diff (**D**) → intent
head (**NN**) → score, apply-policy, emit (**D**).

The trie beam does not depend on edit distance, so a transposition is not penalised as distance
2. The tree diff must still count it as one edit (Damerau).

## Detection

The correction beam returns `(target, edit.transpose, log-prob)`; the ANN backstop adds what it
missed. A correction to a name the [lexicon](../lexicon.md) does not know is discarded, and
generated variants carry a registered / unregistered flag from it. The forward check scores
`P(candidate | target, edit.transpose, context)`. The finding carries the target, the tree diff
(leaf, role, positions, the two characters), and both log-probs. A swap that also forms a real
word or a known affix is flagged, because a crafted swap tends to give a readable result and an
accidental one usually does not. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`ue → eu`, character level).

## Evaluation

- **Typo hit-rate@N** on held-out observed pairs: the headline metric, given the larger set.
- **Teacher-variant recovery** in the top N (near 1 for N ≥ L-1).
- **Correction top-1 / top-5** on observed pairs and known squats, with kind `edit.transpose`.
- **Beam vs backstop recall:** found by the trie beam alone versus only through ANN, including
  pairs a plain Levenshtein prefilter would have put at distance 2.
- **Precision on hard negatives:** popular-legit names that are one adjacent swap apart.

## Limits and open questions

- Hand alternation is a keyboard property. Should the editor take an optional layout feature
  from the keyboard expert, or should a `keyboard.transpose` kind exist?
- Swaps across a token boundary (`exampl.ecom`) are outside this kind; the tree decides that.
- A swap next to a lookalike pair can change the visual reading (`modern` → `modren` breaks the
  `rn` that reads as `m`). Should correction also emit `visual.homoglyph` ([hr](hr.md)) there?

## See also

- [README.md](README.md) — directions, decoding modes, families.
- [co.md](co.md), [cr.md](cr.md) — the other character edits.
- [tos.md](tos.md) — token order swap.
- [../networks.md](../networks.md) — the editor and its levels.
- [../tokenizer.md](../tokenizer.md) — name tree, roles, structure permutation.
- [../lexicon.md](../lexicon.md) — protected names and existence checks.
- [../detection.md](../detection.md) — correct-then-match and findings.
- [../data.md](../data.md) — teacher corpus and observed pairs.
