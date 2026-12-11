# cm — Common Misspellings

## Summary

- **Family:** Orthography & sound.
- **Mode:** Open.
- **Rust kind:** `misspelling.word`.
- **Intent prior:** accidental.
- **Classes:** every class whose names contain natural-language words: `Domain`, `Package`,
  `Repository`, `ContainerImage`, `Username`, `Email`, and brand and organisation names (class `Unclassed`). Weak on classes made of opaque
  identifiers (hashes, version strings), where there is no word to misspell.
- **Network:** lexical expert `misspelling/<lang>`, leaf level, both directions, `_multi`
  fallback.

This is the strongest observed-data kind in the system. Most kinds learn from the teacher and are
checked against reality; `cm` learns from reality first, and its observed pairs are correction data
natively.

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
`datasets/languages/<lang>/misspelling.lst`, a list of `misspelled correct` pairs (en 4256, es
20276, de 1349, fr 159, ja 51, ...). It only fires when the exact listed word appears in the name,
so it knows nothing about `accomodation` unless `accomodation` is listed. The network has to
generalise from the listed pairs to the pattern.

## Walkthrough

**Go test case.** From `internal/plugins/variant/cm/cm_test.go`:

```go
// a habitual misspelling exchanged for its correct form.
func TestGeneratesKnownVariants(t *testing.T) {
	got := cm.Spec(varianttest.Langs()).Gen("seperate")
	want := []string{"separate"}
	...
```

`varianttest.Langs()` is one fixture language, `xx`, whose only misspelling group is
`{seperate, separate}`. The check is a subset (`varianttest.Missing`), so Go may emit more. Go swaps
group members both ways, which is why the misspelled input yields the correct form. The other tests
state rules Rust keeps: a variant never equals its input, no duplicates, and empty input gives
nothing.

**Parse.** The test input, and a realistic `Domain`:

```
seperate                     accommodation-finder.com
NAME                         HOST (Domain)
└─ CORE                      └─ REGISTRABLE
   └─ WORD  seperate            ├─ LABEL
                                │  └─ CORE
                                │     ├─ WORD  accommodation
                                │     └─ WORD  finder   ─compound(-)→ accommodation
                                └─ SUFFIX
                                   └─ TLD  com
```

**Typo direction.** The Go pair gives two training targets: `separate` → `seperate` (typo) and
`seperate` → `separate` (correction). For the realistic name, the structure model keeps the tree and
selects the `WORD` leaf `accommodation`; the `misspelling/<lang>` expert samples (illustrative):

```
<typo> <misspelling.word> accommodation → accomodation −0.9 · acommodation −1.7 · accommadation −2.6
```

The teacher emits a word only if it is listed; the network generalises the doubled-consonant pattern
to words it never saw misspelled, and ranks them.

**Correction direction.** `<correct> seperate` → `<misspelling.word> separate`, the Go `want`. On
detect, `accomodation-finder.com` decodes through the protected-name trie to
`<misspelling.word> accommodation-finder.com`.

**Detect** (illustrative):

```
candidate  accomodation-finder.com
target     accommodation-finder.com
kind       misspelling.word
tree diff  edit leaf WORD "accommodation": omit "m" at 4
log-prob   correct −0.2 · forward −0.9
intent     0.15 (accidental prior; metadata such as a week-old registration raises risk, not intent)
```

## The network

The class **editor** (see [networks.md](../networks.md#architecture-2-the-editor)) makes this a
**leaf-level** edit, and its kind token `<misspelling.word>` routes the leaf to the
**`misspelling/<lang>` lexical expert**: a small editor (encoder–decoder) shared by the three
`misspelling.*` kinds, [vs](vs.md) and [sp](sp.md) being the others. One expert per language keeps
the language's orthography in one place.

- **Typo direction** (`<typo>`, kind token `<misspelling.word>`): word span → N sampled misspellings
  with log-probs. `accommodation` → `accomodation`, `acommodation`, ...
- **Correction direction** (`<correct>`): observed span → the decoder emits a kind token first, then
  the intended span. `seperate` → `<misspelling.word> separate`. Because the network serves all
  three `misspelling.*` kinds, the first token also tells a word misspelling from a vowel swap or a
  number change.
- **Input:** direction token, kind token (typo only), span chars `[B, L]` (L ≤ 64, graphemes mapped
  to a per-language vocabulary plus a shared byte fallback), `Context` `[B, d_ctx]` added to every
  encoder position and to the decoder's start state.
- **Encoder:** `[B, L] → [B, L, d]`, d = 256, 4 layers.
- **Output:** N sequences (default N = 32, beam or nucleus) with length-normalised log-probs `[B,
  N]`.
- **Decoding:** Open, masked only by the class charset.
- **Context fields that matter:** `language` and `script` above all; then `ecosystem` (package names
  are spelled by developers, domains by the public).

`(misspelling, lang)` resolves through the `ModelStore` to `models/algo/misspelling/<lang>`, or to
`models/algo/misspelling/_multi` when the language has no model (fewer than ~500 pairs is the
proposed cut-off). `_multi` is trained on all languages with a language tag token.

The span comes from the shared [tokenizer and part-of-string tagger](../tokenizer.md): `cm` rewrites
one `WORD` or `CORE` token at a time (`accommodation` in `best-accommodation-deals`), never the
whole name. Word boundaries matter most in unseparated names such as `pythondateutil`, where the
tagger finds `python` and `dateutil` with no separator to help.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `WORD` per language, to find the misspelled word inside a name; `CORE`.
- **Slot:** Open; the `misspelling/<lang>` expert generates.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Word frequency per language.
- **Adds back:** Observed misspelling pairs feed training, not the lexicon; confirmed squats become existence entries.

## Training data

- **The lists:** `datasets/languages/<lang>/misspelling.lst` pairs are real human data. Each pair is
  a typo example (`correct → misspelled`) and a correction example (`misspelled → correct`). Weight
  1.0.
- **L0 teacher:** `rust/corpus/cm/<lang>/<class>.jsonl`. Embeds listed misspellings into real class
  names; mostly useful for class conditioning. Weight 0.5, both directions.
- **L0b observed:** mined `typo → fix` pairs from Wikipedia / Wiktionary revisions and the GitHub
  Typo Corpus, tagged `source = observed` (Birkbeck is held out, see Splits). Only pairs the
  alignment head (edit-op tagger) labels as non-keyboard are kept for this kind; the rest go to
  the keyboard and character-edit kinds. They train correction natively and typo flipped. Weight 1.0, frequency as a sampling
  weight.
- **Negatives:** in the correction direction, correct words map to themselves (no-edit target), so
  the decoder learns not to "fix" real words; pairs of other kinds teach it to emit their kind
  token.
- **Splits:** by correct word, not by pair. Birkbeck is held out whole for evaluation.

## In the DAG

Generate path: **D** canonicalise → **D** split → **NN** tokenize and tag → **NN** structure permute
(tag tree; selects the `WORD` / `CORE` leaves to edit) → **D** resolve `(misspelling, lang)` →
**NN** `misspelling/<lang>`, `<typo>` `<misspelling.word>`, N samples per selected leaf → **D**
reassemble → **D** drop identities and exact targets → **D** merge → **D** dedupe → **D** existence
check ([lexicon](../lexicon.md): registered or unregistered) → **NN** intent head → **D** emit.

Detect path: **D** canonicalise → **D** split → **NN** tokenize and tag → **NN**
`misspelling/<lang>`, `<correct>`, beam constrained to the protected-name trie → **NN** backstop (ANN
retrieval) → **NN** forward check, `<typo>` score of the observed span given each target → **D** tree diff → **NN** intent head with metadata → **D** score / merge → **D** apply-policy → **D** emit.

## Detection

The correction beam, walking the protected-name trie, turns `accomodation-deals` into
`(accommodation-deals, misspelling.word, log-prob)`. Only protected names can come out. ANN
retrieval over the confusability embedding is the backstop for targets the beam missed; this kind
has no exact structural key. The forward check scores `log P(observed | target, misspelling.word)`:
a pair both directions rate highly is a spelling real people produce.

Evidence: target, aligned word span and its token role (`WORD` or `CORE`), kind with its correction
log-prob, forward log-prob, the resolved model id (to show whether `_multi` was used), and the
language. Because the prior is accidental, a lone `cm` match scores lower than an intentional kind
at the same distance; metadata signals (new package, install scripts) lift it. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`mm → m` in `accommodation`, character level).

## Evaluation

- **Typo hit-rate@N** (N = 10, 32): share of held-out observed misspellings of a word that appear in
  the top N samples. Primary typo metric.
- **Teacher-variant recovery:** share of the teacher's listed variants for test-split words that the
  network reproduces in top N. The floor.
- **Correction top-1 / top-5** on held-out observed pairs (Birkbeck, GitHub Typo) with open
  decoding, and on known misspelling squats with the protected trie; kind token must be
  `misspelling.word`.
- **Beam vs backstop recall:** share of detected targets found by the beam, by ANN only, by both.
- **Precision on hard negatives:** real distinct words that look like misspellings (`affect` /
  `effect`, `principal` / `principle`, `lose` / `loose`) and popular legit siblings in registries.
- Gold-set cases: `accomodation` for `accommodation`, `seperate`, `recieve`, `acceuil`, `abaco`.

## Limits and open questions

- Observed data is heavily English; many languages have only a few dozen pairs and live on `_multi`.
  What per-language pair count justifies a dedicated model?
- Wikipedia revision mining labels some vandalism and style edits as corrections; a filter is
  needed.
- Some lists mix transliteration into misspelling (`semyon` / `semen` in ru). Keep it here or route
  it to the transliteration channel (`translit/<from>-<to>`, [coverage.md](../coverage.md#new-channels))?
- Autocorrect that swaps a name for a real word (`lodash` → `lavish`) is the touch channel's
  `touch/<layout>` expert, not `cm`: the writer did not misspell, the device replaced.
- Developer misspellings (`recieve` in identifiers) may differ from the public's; is `ecosystem`
  conditioning enough or does `Package` need its own fine-tune?

## See also

- [README.md](README.md): the index, directions and modes.
- [vs](vs.md), [sp](sp.md): the other kinds served by `misspelling/<lang>`.
- [../lexicon.md](../lexicon.md): known tokens per role, existence checks.
- [../tokenizer.md](../tokenizer.md): the tokens and roles `cm` acts on.
- [../networks.md](../networks.md): the editor, lexical experts and the intent head.
- [../data.md](../data.md): L0 teacher corpus and L0b observed pairs.
- [../kernel.md](../kernel.md): the generate and detect DAGs.
- [../detection.md](../detection.md): correct-then-match and how a finding is built.
