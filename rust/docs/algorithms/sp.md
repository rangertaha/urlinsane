# sp — Singular Pluralise

## Summary

- **Family:** Orthography & sound.
- **Mode:** Learned.
- **Rust kind:** `misspelling.number`.
- **Intent prior:** mixed.
- **Classes:** `Package` and `Repository` first (where singular/plural siblings are common and
  dangerous), then `Domain`, `ContainerImage`, `Username`, `Entity`.

## What it captures

A word in the name switched between singular and plural: `request` ↔ `requests`, `util` ↔ `utils`,
`color` ↔ `colors`, `type` ↔ `types`, `example` → `examples`, `child` → `children`, `analysis` →
`analyses`, German `Buch` → `Bücher`, French `cheval` → `chevaux`. A user who remembers the name's
meaning but not its exact form types the other number; a reader sees the word they expect.

**Intent is genuinely mixed.** In package registries a singular/plural pair is often two legitimate,
unrelated projects (npm `request` and `requests`, PyPI `requests` and `request`, many `util` /
`utils`). It is also one of the oldest squat shapes, precisely because the sibling looks so natural.
Generation is easy; telling the legit sibling from the squat is the hard part, so this page puts its
weight on hard negatives and context.

The Go teacher (`internal/plugins/variant/sp`) runs the whole name through an English inflection rule
set (`pkg/nlp`: plural, singular, irregular and uncountable rules) and emits the other number. It
applies English rules to every name regardless of language, inflects only the whole token (not a word
inside `python-dateutil`), and knows no other language's morphology.

## The network

**Lives in `misspelling/<lang>`**, with the kind token `<misspelling.number>`. Number inflection is
orthographic morphology in one language, the same level as [cm](cm.md) and [vs](vs.md), and the per-
language seq2seq already models the language's spelling. A separate morphology network per language
would duplicate the encoder for one small task.

- **Input:** word span chars `[B, L]` (L ≤ 64) from the class segmenter, kind token, `Context`
  `[B, d_ctx]`. Inflecting the last content word of a compound is the common case
  (`python-dateutil` → `python-dateutils`), so the span is a word, not the name.
- **Output:** N rewrites with log-probs `[B, N]`, default N = 4 (most words have one or two other
  forms; irregulars and doublets like `indexes` / `indices` add a third).
- **Auxiliary head:** a per-span number classifier `[B, 3]` (singular, plural, uncountable) on the
  encoder output; uncountables (`news`, `mail`, `media`) produce nothing.
- **Context fields that matter:** `language` (picks the morphology), `ecosystem` (plural package
  names are a convention in some registries, such as `*-utils` on npm, and not in others).

`(misspelling, lang)` resolves to `models/algo/misspelling/<lang>` or `models/algo/misspelling/_multi`.

## Training data

- **L0 teacher:** `rust/corpus/sp/en/<class>.jsonl`. English only; weight 0.5. Because the teacher
  applied English rules to all names, its output for non-English names is not used as positives.
- **Inflection tables:** UniMorph (open, many languages) and Wiktionary inflection tables for
  `(singular, plural)` pairs per language. Weight 1.0. This is what gives non-English languages a
  model at all.
- **L0b observed:** mined corrections where the edit is a number change (rare in typo corpora; useful
  mainly as a check).
- **Hard negatives (the important set):** registry pairs where both forms exist, both are old, both
  have independent maintainers and substantial downloads, mined from the L1 `package` table. These
  train the **intent head** as non-intentional, with registry metadata in `Context`. Known squats of
  the plural/singular shape (from advisories and takedown lists) are its positives.

## In the DAG

Generate path: **D** canonicalise → **D** split → **D** resolve `(misspelling, lang)` → **NN**
`misspelling/<lang>` number classifier → **NN** seq2seq, `<misspelling.number>`, on countable spans
→ **D** splice → **NN** class char LM rank → **D** merge → **D** dedupe → emit.

Detect path: **D** canonicalise → **NN** confusability encoder → **NN** ANN retrieval → **NN**
edit-op tagger → **NN** kind head → **NN** `misspelling/<lang>` teacher-forced score that the
candidate span is the other number of the target span → **D** registry metadata join (age,
maintainers, downloads of both names) → **NN** intent head → **D** score / merge → **D** apply-policy
→ **D** emit.

## Detection

The tagger shows a suffix edit (`+s`, `+es`, `y → ies`) or a stem change for irregulars, at a word
end; the kind head names `misspelling.number`; the seq2seq score confirms the pair are two numbers of
one word. That part is reliable. The finding's weight comes from the **intent head** reading the
metadata: a plural published last week by a new maintainer, with an install script, next to a popular
singular, scores high; two decade-old siblings with separate communities score low and normally fall
below policy thresholds. Evidence: target, the inflected word and its two forms, kind probability,
seq2seq log-prob, number labels, the metadata comparison, intent score, language, resolved model id.

## Evaluation

- **Hit-rate@N** (N = 1, 4) on held-out inflection pairs per language.
- **Teacher-variant recovery** on English test names.
- **Observed-pair recall** on detect for known number-shaped squats.
- **Precision on hard negatives** is the gating metric here: the legit-sibling set must not be
  flagged above `low` severity under the default policy.
- Gold-set cases: hard negatives `request` / `requests`, `util` / `utils`, `color` / `colors`;
  positives from known number-shaped package squats in the advisory feeds.

## Limits and open questions

- Which word in a compound to inflect: the last content word is the default, but `types-requests` /
  `type-requests` inflects the first. Learn it from registry data or enumerate all word spans?
- Languages without number inflection on nouns (ja, zh) produce nothing; that is correct, not a gap.
- Agglutinative languages (tr, fi, hu) inflect for case and number together; a plural-only edit is
  well defined but other suffixes are near-misses. Keep them out of this kind?
- The legit-sibling set drifts as registries grow; it should be re-mined at each `db sync`, not frozen.

## See also

- [README.md](README.md): the index, modes and kind head.
- [cm](cm.md): the shared `misspelling/<lang>` network.
- [../networks.md](../networks.md#the-intent-classifier-head): the intent head this kind leans on.
- [../detection.md](../detection.md): metadata signals and the gold set.
- [../kernel.md](../kernel.md), [../data.md](../data.md).
