# co — Character Omission

## Summary

- **Family:** Character edit.
- **Mode:** Learned.
- **Rust kind:** `edit.omit`.
- **Intent prior:** accidental.
- **Classes:** all text classes.
- **Networks:** L4 class seq2seq (generate), edit-op tagger (label), char LM (rank); layout-free.

One character of the intended name is left out.

## What it captures

`google` → `gogle`, `requests` → `reqests`, `kubernetes` → `kubernets`, `github` → `githb`.
Omission is the most common real typo: a key is pressed too lightly, or one of two fast strokes
is dropped. It fools people because the reader's eye fills in the missing letter, most of all in
long names and in doubled letters (`gogle` reads as `google` at a glance).

The teacher (`pkg/typo.CharacterOmission`, wrapped by `internal/plugins/variant/co`) drops each
character in turn, so a span of length `L` gives at most `L` variants, deduped, all equally
likely. Real omissions are far from uniform: one letter of a doubled pair, unstressed vowels,
and the second of two consonants are dropped much more often than the first letter of a word.

Dot omission in a domain is not this kind. The kernel splits a name into spans before any
algorithm runs, so `co` sees label spans; dropping a `.` between labels is
`structure.dot_omit` ([do](do.md)).

## The network

There are no `models/algo/` weights for this kind. It is produced by the class's own networks
at `models/class/<class>/<arch>`.

- **Class seq2seq (generate).** Input: the span `[B, L]` chars → `[B, L, d]`, with a
  `Context` embedding `[B, d_c]` and a **requested-kind** embedding for `edit.omit` as prefix
  tokens. The decoder samples N variants per span: `[B, N, T]` tokens and `[B, N]` log-probs.
  The kind token steers it; it does not hard-constrain it.
- **Edit-op tagger (label).** Each sampled variant is aligned against the span and tagged:
  `[B, L'] → [B, L', |ops|]`. A sample whose edit path is exactly one `delete` keeps the
  `edit.omit` label. A sample that turns out to be another kind is re-labelled to that kind
  rather than discarded.
- **Char LM (rank).** `[B, T] → [B]` length-normalised log-prob; it ranks the merged set and
  drops implausible strings.

`Algorithm::propose(span, &Context)` for `co` is a thin L3 adapter: it calls the class seq2seq
with the `edit.omit` kind token and returns the tagged `Rewrite`s.

**Context.** `ecosystem / registry` picks the class model and its rules (an omission that
leaves an empty or one-character name in a registry that forbids it is masked).
`language / script` conditions which letters people tend to drop (silent `e` in English, a
vowel of a diphthong in German). `co-occurring dependencies` have no effect here.

**Resolution.** By class only. There is no language or layout key, because omission is not
tied to a board or a language model of its own.

## Training data

- **L0 teacher.** `rust/corpus/co/_any/<class>.jsonl`. The teacher is language-independent,
  so the path uses `_any`; the input list's language travels in each row's `language` field.
  It gives coverage of every position, at low weight.
- **L0b observed.** Mined pairs that align to a single deletion, upweighted, carrying the real
  positional distribution. Most of the signal for this kind comes from here.
- **Negatives.** Deletions that produce a different, established name in the same registry
  (the omission is real, but the result is not a squat), used for the intent head and for
  hard-negative precision. Deletions of the first character get lower target weight in the
  seq2seq, as observed data shows they are rare.

## In the DAG

Generate: canonicalise (**D**) → split (**D**) → class seq2seq with `edit.omit` (**NN**) →
edit-op tagger relabel (**NN**) → class rules / charset mask (**D**) → merge with other kinds,
dedupe (**D**) → char LM rank (**NN**) → intent head annotate (**NN**) → emit (**D**).

Detect: canonicalise (**D**) → split (**D**) → encode (**NN**) → ANN retrieval plus edit
distance / n-gram prefilter (**NN** + **D**) → edit-op tagger + kind head (**NN**) → class
seq2seq scores `P(candidate | target, context)` (**NN**) → intent head (**NN**) → merge, score,
apply-policy, emit (**D**).

## Detection

The tagger finds one `delete`; the kind head raises `edit.omit`. The finding carries the
target, the edit path (position and the dropped character), the seq2seq log-prob, and the kind
label. If the dropped character was one of a doubled pair, the evidence says so: that case is
the most accidental-looking of all. A name that differs from a popular one by an omission in a
long, rarely typed name rates lower than one in a short, often typed name, which the intent head
learns from the target's popularity in `Context`.

## Evaluation

- **Teacher-variant recovery:** share of the teacher's `L` variants in the top N (should be
  near 1 for N ≥ L, because the space is tiny).
- **Hit-rate@N on observed pairs:** the real measure; the learned ranking must put the true
  omission higher than the uniform teacher would.
- **Observed-pair recall (detect)** for `edit.omit`.
- **Precision on hard negatives:** popular-legit pairs one deletion apart (a name and its
  shorter sibling) in the gold set.

## Limits and open questions

- For short spans the space is so small that a D enumerator would be exact. Learned mode is
  justified by ranking, not by coverage. Should short spans switch to enumerate-and-rank?
- The requested-kind token is not yet part of the seq2seq input defined in
  [networks.md](../networks.md); it needs to be added there or carried inside `Context`.
- Omission and misspelling overlap (`definately` vs `definitly`); the kind head keeps both
  labels and lets the intent head decide.

## See also

- [README.md](README.md) — the families, modes and the kind head.
- [cr.md](cr.md), [cs.md](cs.md) — the other character edits.
- [do.md](do.md) — dot omission.
- [../networks.md](../networks.md) — the class seq2seq, tagger and char LM.
- [../kernel.md](../kernel.md) — the DAG operators.
- [../data.md](../data.md) — teacher corpus and observed pairs.
- [../detection.md](../detection.md) — evidence and findings.
