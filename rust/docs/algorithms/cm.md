# cm — Common Misspellings

## Summary

- **Family:** Orthography & sound.
- **Mode:** Learned.
- **Rust kind:** `misspelling.word`.
- **Intent prior:** accidental.
- **Classes:** every class whose names contain natural-language words: `Domain`, `Package`,
  `Repository`, `ContainerImage`, `Username`, `Email`, `Entity`. Weak on classes made of opaque
  identifiers (hashes, version strings), where there is no word to misspell.

This is the strongest observed-data kind in the system. Most other kinds learn from rules and are
checked against reality; `cm` learns from reality first.

## What it captures

The misspellings people actually produce when they spell a word from memory: `accommodate` →
`accomodate`, `separate` → `seperate`, `receive` → `recieve`, `abseil` → `absail`, `youtube` →
`youtub`, `accueil` → `acceuil` (fr), `abgekürzt` → `abgekürtzt` (de), `ábaco` → `abaco` (es,
dropped accent), `こんにちは` → `こんにちわ` (ja, particle written as it sounds).

These are not keyboard slips. They are competence errors: the writer believes the wrong spelling is
right. That is why they fool people. A reader who makes the same error does not see it, and a user
typing the name from memory lands on the misspelled registration. They cluster on the same hard
spots in each language (doubled consonants, silent letters, schwa vowels, accents, ie/ei), so the
space is open but strongly non-uniform: a few hundred edit patterns per language cover most of the
mass.

The Go teacher (`internal/plugins/variant/cm`) swaps whole words found in
`datasets/languages/<lang>/misspelling.lst`, a list of `misspelled correct` pairs (en 4256, es 20276,
de 1349, fr 159, ja 51, ...). It only fires when the exact listed word appears in the name, so it
knows nothing about `accomodation` unless `accomodation` is listed. The network has to generalise
from the listed pairs to the pattern.

## The network

`Algorithm` id `misspelling`, network `misspelling/<lang>`: a **char seq2seq** (encoder-decoder
transformer) shared by the three `misspelling.*` kinds. A leading **kind token** selects which kind
to produce: `<misspelling.word>` here, `<misspelling.vowel>` for [vs](vs.md), `<misspelling.number>`
for [sp](sp.md). One network per language keeps the language's orthography in one place; the kind
token keeps the outputs separable.

- **Input:** span chars `[B, L]` (L ≤ 64, UTF-8 graphemes mapped to a per-language vocabulary plus
  a shared byte fallback), kind token `[B, 1]`, `Context` embedding `[B, d_ctx]` added to every
  encoder position and to the decoder's start state.
- **Encoder:** `[B, L] → [B, L, d]`, d = 256, 4 layers.
- **Output:** N sampled rewrites of the span (default N = 32, beam or nucleus sampling) with
  length-normalised log-probs `[B, N]`.
- **Context fields that matter:** `language` and `script` above all (they pick the network and the
  vocabulary); then `ecosystem` (package names are spelled by developers, domains by the public).
  `target embedding` and `co-occurring dependencies` are inputs but matter little for generation.

`(misspelling, lang)` resolves through the `ModelStore` to `models/algo/misspelling/<lang>`, or to
`models/algo/misspelling/_multi` when the language has no model (fewer than ~500 observed pairs is the
proposed cut-off). `_multi` is trained on the union of all languages with a language tag token, so
it still knows the script.

The span comes from the class segmenter: `cm` rewrites one word span at a time (`accommodation` in
`best-accommodation-deals`), never the whole name, so the seq2seq sees words, not URLs.

## Training data

- **L0 teacher:** `rust/corpus/cm/<lang>/<class>.jsonl`. Useful mostly as a format check and for
  class conditioning: it embeds listed misspellings into real class names.
- **The lists themselves:** `datasets/languages/<lang>/misspelling.lst` pairs are real human data,
  not rules. They are read directly as `(correct → misspelled)` training pairs, weight 1.0.
- **L0b observed:** mined `typo → correction` pairs from Wikipedia / Wiktionary revision fixes, the
  GitHub Typo Corpus and Birkbeck, tagged `source = observed`. Only pairs the edit-op tagger labels
  as non-keyboard (not explainable by a single adjacent-key edit) are kept for this kind; the rest
  go to the keyboard and character-edit kinds. Weight 1.0, with frequency as a sampling weight.
- **Negatives:** for the kind head, pairs from other kinds (keyboard slips, homoglyphs) and random
  same-length edits; for the intent head, nothing here is a positive.
- **Splits:** by correct word, not by pair, so the test set holds words the model has never seen
  misspelled. Observed pairs from one source (Birkbeck) are held out whole for evaluation.

## In the DAG

Generate path:

1. **D** canonicalise → **D** split (class segmenter) → **D** resolve `(misspelling, lang)`.
2. **NN** `misspelling/<lang>` seq2seq with `<misspelling.word>`, N samples per word span.
3. **D** splice each rewrite back into the full name, **D** drop identities and exact targets.
4. **NN** class char LM rank → **D** merge with other algorithms' proposals → **D** dedupe → emit.

Detect path: **D** canonicalise → **NN** confusability encoder → **NN** ANN retrieval of protected
targets → **NN** edit-op tagger on the aligned pair → **NN** kind head → **NN** `misspelling/<lang>`
scoring `log P(candidate span | target span, <misspelling.word>)` (teacher-forced, no sampling) →
**NN** intent head → **D** score / merge → **D** apply-policy → **D** emit.

## Detection

The kind head fires `misspelling.word` when the tagged edit path is a short, word-internal edit that
is not a keyboard slip (doubled or undoubled consonant, ie/ei, dropped accent, silent letter). The
seq2seq score confirms it: a high `P(candidate | target)` under the language model means real people
spell it that way. Evidence on the finding: target, aligned word span, edit path from the tagger,
kind `misspelling.word` with its probability, the seq2seq log-prob, the resolved model id (to show
whether `_multi` was used), and the language. In SARIF these go in the result's `properties`.

Because the prior is accidental, a lone `cm` match against a popular target scores lower than an
intentional kind at the same distance; metadata signals (new package, install scripts) are what lift
it.

## Evaluation

- **Hit-rate@N** (N = 10, 32): share of held-out observed misspellings of a word that appear in the
  top N samples. Primary metric.
- **Teacher-variant recovery:** share of the teacher's listed variants for test-split words that the
  network reproduces in top N. Must be high; it is the floor.
- **Observed-pair recall** on detect: held-out Birkbeck / GitHub Typo pairs flagged with kind
  `misspelling.word`.
- **Precision on hard negatives:** real distinct words that look like misspellings (`affect` /
  `effect`, `principal` / `principle`, `lose` / `loose`) and popular legit siblings in registries.
- Gold-set cases: `accomodation` for `accommodation`, `seperate`, `recieve`, `acceuil`, `abaco`.

## Limits and open questions

- Observed data is heavily English; many languages have only a few dozen listed pairs and will live
  on `_multi`. What per-language pair count justifies a dedicated model?
- Wikipedia revision mining labels some vandalism and style edits as corrections; a filter is needed.
- Some lists mix transliteration into misspelling (`semyon` / `semen` in ru). Keep it here or route it
  to a transliteration kind?
- Developer misspellings (`recieve` in identifiers) may differ from the public's; is `ecosystem`
  conditioning enough or does `Package` need its own fine-tune?

## See also

- [README.md](README.md): the index, modes and kind head.
- [vs](vs.md), [sp](sp.md): the other kinds served by `misspelling/<lang>`.
- [../networks.md](../networks.md): char seq2seq, edit-op tagger, intent head.
- [../data.md](../data.md): L0 teacher corpus and L0b observed pairs.
- [../kernel.md](../kernel.md): the generate and detect DAGs.
- [../detection.md](../detection.md): how kind and intent become a finding.
