# cs — Character Swapping

## Summary

- **Family:** Character edit.
- **Mode:** Learned.
- **Rust kind:** `edit.transpose`.
- **Intent prior:** accidental.
- **Classes:** all text classes.
- **Networks:** L4 class seq2seq (generate), edit-op tagger (label), char LM (rank); layout-free.

Two adjacent characters of the intended name are typed in the wrong order.

## What it captures

`google` → `goolge`, `django` → `djnago`, `numpy` → `nupmy`, `jquery` → `jqeury`. The two
keystrokes race each other and the second lands first. It fools people because every letter is
present and the word's first and last letters are in place; readers recognise words with
interior letters scrambled.

The teacher (`pkg/typo.CharacterSwapping`, wrapped by `internal/plugins/variant/cs`) swaps each
adjacent pair in turn, so a span of length `L` gives at most `L-1` variants (a swap of two equal
letters changes nothing and is dropped). All pairs are equally likely in the teacher. Real
transpositions are not: they happen most at bigrams typed by alternating hands, where two
fingers move at once, and least at the start of a word.

## The network

There are no `models/algo/` weights. The class networks at `models/class/<class>/<arch>`
produce it.

- **Class seq2seq.** `[B, L]` chars → `[B, L, d]`, with `Context` `[B, d_c]` and the
  `edit.transpose` requested-kind embedding as prefix tokens; samples `[B, N, T]` with
  `[B, N]` log-probs.
- **Edit-op tagger.** The tagger has a dedicated `transpose` label, so a swap is one edit, not a
  substitute pair. `[B, L'] → [B, L', |ops|]`. Samples that are not one transpose are
  re-labelled.
- **Char LM.** `[B, T] → [B]` ranks the merged set.

`Algorithm::propose(span, &Context)` for `cs` is a thin L3 adapter over the class seq2seq.

The family is layout-free, so the seq2seq has no key geometry. It learns the bigram effect
from observed data: in most corpora the hand-alternating bigrams are the same common bigrams of
the language, so `language / script` in `Context` carries most of that signal.

**Context.** `language / script` conditions which bigrams are swapped. `ecosystem / registry`
masks swaps that break class rules (a `-` or `.` swapped to the start or end of a label, a
digit swapped to the front of a name where the registry forbids it).

**Resolution.** By class only.

## Training data

- **L0 teacher.** `rust/corpus/cs/_any/<class>.jsonl`, low weight, full coverage of pairs.
- **L0b observed.** Mined pairs that align to a single adjacent transposition, upweighted.
  These are common in the GitHub Typo Corpus (`teh`, `adn`), so this kind has more observed data
  than most.
- **Negatives.** Swaps that produce an established, different name, and non-adjacent swaps
  (which belong to `structure.token_order` ([tos](tos.md)) at the token level, or are not a
  typo shape at all).

## In the DAG

Generate: canonicalise (**D**) → split (**D**) → class seq2seq with `edit.transpose` (**NN**)
→ edit-op tagger relabel (**NN**) → class mask (**D**) → merge, dedupe (**D**) → char LM rank
(**NN**) → intent head annotate (**NN**) → emit (**D**).

Detect: canonicalise (**D**) → split (**D**) → encode (**NN**) → ANN retrieval plus edit
distance prefilter (**NN** + **D**) → edit-op tagger + kind head (**NN**) → class seq2seq
scores the pair (**NN**) → intent head (**NN**) → merge, score, apply-policy, emit (**D**).

The prefilter must use a distance that counts a transposition as one edit (Damerau), or this
kind is retrieved at distance 2 and may be cut.

## Detection

The tagger marks one `transpose` at positions *i, i+1*; the kind head raises `edit.transpose`.
The finding carries the target, the edit path (the positions and the two characters, `lg` for
`gl`), the seq2seq log-prob and the kind label. A transposition that also forms a real word or
a known affix is flagged in the evidence, because a crafted swap tends to produce a readable
result and an accidental one usually does not.

## Evaluation

- **Teacher-variant recovery** in the top N (near 1 for N ≥ L-1).
- **Hit-rate@N on observed pairs**, the headline metric given the larger observed set.
- **Observed-pair recall (detect)** for `edit.transpose`, including pairs that a plain
  Levenshtein prefilter would put at distance 2.
- **Precision on hard negatives:** popular-legit names that are anagrams at one adjacent swap.

## Limits and open questions

- Hand alternation is a keyboard property. Should the class seq2seq take an optional layout
  feature from the keyboard network, or should a `keyboard.transpose` kind exist?
- Swaps across a span boundary (`exampl.ecom`) are outside this kind; the split decides that.
- A swap next to a lookalike pair can change the visual reading (`modern` → `modren` breaks
  the `rn` that reads as `m`). Whether the kind head should also raise [hr](hr.md) there is
  open.

## See also

- [README.md](README.md) — the families, modes and the kind head.
- [co.md](co.md), [cr.md](cr.md) — the other character edits.
- [tos.md](tos.md) — token order swap.
- [../networks.md](../networks.md) — class seq2seq, tagger and char LM.
- [../kernel.md](../kernel.md) — the DAG operators.
- [../data.md](../data.md) — teacher corpus and observed pairs.
- [../detection.md](../detection.md) — evidence and findings.
