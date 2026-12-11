# cr — Character Repetition

## Summary

- **Family:** Character edit.
- **Mode:** Learned.
- **Rust kind:** `edit.repeat`.
- **Intent prior:** accidental.
- **Classes:** all text classes.
- **Networks:** L4 class seq2seq (generate), edit-op tagger (label), char LM (rank); layout-free.

One character of the intended name is typed twice.

## What it captures

`google` → `gooogle`, `express` → `expresss`, `flask` → `fllask`, `axios` → `axxios`. A key
bounces or is held a moment too long, or the typist "knows" a letter is doubled and doubles the
wrong one. It fools people because nothing is missing and nothing is foreign; the name is only
slightly longer, and doubled letters are read as a unit.

The teacher (`pkg/typo.CharacterRepetition`, wrapped by `internal/plugins/variant/cr`) doubles
each character in turn, so a span of length `L` gives at most `L` variants, deduped (doubling
either letter of an existing pair gives the same tripled string). All positions are equally
likely in the teacher. Real repetitions favour letters that are already doubled (tripling),
letters that are often doubled in the language (`l`, `s`, `t`, `p` in English), and the end of
a word.

## The network

There are no `models/algo/` weights. The class networks at `models/class/<class>/<arch>`
produce it.

- **Class seq2seq.** `[B, L]` chars → `[B, L, d]`, with `Context` `[B, d_c]` and the
  `edit.repeat` requested-kind embedding as prefix tokens; samples `[B, N, T]` with `[B, N]`
  log-probs.
- **Edit-op tagger.** Aligns each sample to the span; `[B, L'] → [B, L', |ops|]`. A single
  `insert` whose character equals a neighbour keeps `edit.repeat`; any other edit path is
  re-labelled.
- **Char LM.** `[B, T] → [B]`; ranks and removes implausible strings.

`Algorithm::propose(span, &Context)` for `cr` is a thin L3 adapter over the class seq2seq.

**Context.** `ecosystem / registry` brings class rules that the mask enforces: a doubled `-`
at label positions 3–4 is reserved in DNS (`xn--`), a doubled `.` is not a name, a doubled `_`
or `-` may be normalised away by the registry (PyPI under PEP 503 folds runs of `-_.` to one
`-`, so `my--pkg` is the same name as `my-pkg` and must not be proposed). `language / script`
conditions which letters are plausibly doubled.

**Resolution.** By class only.

## Training data

- **L0 teacher.** `rust/corpus/cr/_any/<class>.jsonl`, low weight, full positional coverage.
- **L0b observed.** Mined pairs that align to a single repeated character, upweighted.
- **Negatives.** Repetitions that normalise to the input under registry rules (they are the
  same name, not a variant), and repetitions that produce an established, different name. The
  first set trains the mask's coverage tests; the second feeds the intent head.

## In the DAG

Generate: canonicalise (**D**) → split (**D**) → class seq2seq with `edit.repeat` (**NN**) →
edit-op tagger relabel (**NN**) → registry normalisation and class mask (**D**) → merge, dedupe
(**D**) → char LM rank (**NN**) → intent head annotate (**NN**) → emit (**D**).

Detect: canonicalise (**D**) → split (**D**) → encode (**NN**) → ANN retrieval plus edit
distance prefilter (**NN** + **D**) → edit-op tagger + kind head (**NN**) → class seq2seq
scores the pair (**NN**) → intent head (**NN**) → merge, score, apply-policy, emit (**D**).

Canonicalisation runs before both paths, so a repetition that the registry folds away
(`my--pkg`) is already equal to the target and is never scored as a finding.

## Detection

The tagger finds one `insert` that duplicates its neighbour; the kind head raises
`edit.repeat`. The finding carries the target, the edit path (position and the repeated
character), the seq2seq log-prob and the kind label. When the repeated character is also a
keyboard neighbour of the other neighbour, `keyboard.insert` ([aci](aci.md)) is raised as well;
both are accidental, so the overlap does not change intent.

## Evaluation

- **Teacher-variant recovery** in the top N (near 1 for N ≥ L).
- **Hit-rate@N on observed pairs.**
- **Observed-pair recall (detect)** for `edit.repeat`.
- **Normalisation correctness:** no proposed variant is equal to its input after registry
  normalisation (a hard gate, checked by test, not a metric to trade).
- **Precision on hard negatives:** popular-legit names that differ by one doubled letter.

## Limits and open questions

- A repeated letter is also a frequent deliberate squat (`gooogle.com` is registered on
  purpose). The accidental prior is right for the slip, but the intent head must use context
  (popularity, registration metadata) to catch the deliberate cases.
- Repeats of more than one extra letter (`goooogle`) are outside the teacher; should the
  seq2seq propose them under this kind?
- Overlap with [rar](rar.md) and [aci](aci.md) on doubled letters needs a clear rule in the
  kind head's labelling for observed pairs.

## See also

- [README.md](README.md) — the families, modes and the kind head.
- [co.md](co.md), [cs.md](cs.md) — the other character edits.
- [aci.md](aci.md) — keyboard insertion, which overlaps on repeats.
- [../networks.md](../networks.md) — class seq2seq, tagger and char LM.
- [../kernel.md](../kernel.md) — the DAG operators and canonicalisation.
- [../data.md](../data.md) — teacher corpus and observed pairs.
- [../detection.md](../detection.md) — evidence and findings.
