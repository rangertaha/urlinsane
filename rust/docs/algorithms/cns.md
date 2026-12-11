# cns — Cardinal Substitution

## Summary

- **Family:** Orthography & sound.
- **Mode:** Constrained (the numeral slot decodes through the language's numeral-word / digit trie).
- **Rust kind:** `numeral.cardinal`.
- **Intent prior:** intentional-leaning.
- **Classes:** `Domain` first, then `Package`, `Repository`, `Username`, brand and organisation names (class `Unclassed`), `ContainerImage`.
  Only names with a `NUM` or `NUMWORD` token produce anything.
- **Network:** the class editor picks the `NUM` / `NUMWORD` leaf at the structure level; the
  `numeral/<lang>` expert rewrites it at the leaf level through the language's numeral trie. Both
  directions, `_multi` fallback.
## What it captures

A cardinal number written as digits instead of a word, or the reverse: `file2` → `filetwo`,
`onetwothree` → `123`, `7eleven` → `seveneleven`, `fiveguys` → `5guys`, `3m` → `threem`,
`twentyfour7` → `247`, German `einsundeins` → `1und1`, French `troissuisses` → `3suisses`. Both
forms read and sound the same, so a user who heard the name, or remembers its meaning, cannot tell
which one is real.

It is intentional-leaning: the swap is a deliberate construction and rarely a slip. The accidental
route exists (a user hears "seven eleven" and types the words), so the intent head decides from
context.

The Go teacher (`internal/plugins/variant/cns`) walks `datasets/languages/<lang>/numeral.lst` (lines
like `1 one first`, 111 languages; English covers 0–24, the tens, hundred, thousand, million,
billion) in both directions, chaining swaps so `onetwothree` reaches `123`. It matches substrings
anywhere, so it also emits `kitten` → `kit10` and `money` → `m1y`.

## Walkthrough

**Go test case.** From `internal/plugins/variant/cns/cns_test.go`:

```go
// digits and their cardinal words swapped both ways.
func TestGeneratesKnownVariants(t *testing.T) {
	got := cns.Spec(varianttest.Langs()).Gen("one2three")
	want := []string{"12three", "onetwothree"}
	...
```

`varianttest.Langs()` is one fixture language, `xx`, whose numeral table is `1 → one, first` and
`2 → two, second`; `three` is not in it, so it never changes. The check is a subset
(`varianttest.Missing`). The other tests state rules Rust keeps: never return the input, no
duplicates, empty input gives nothing.

**Parse.** The test input, and a realistic `Domain`:

```
one2three                    7eleven.com
NAME                         HOST (Domain)
└─ CORE_PHRASE               └─ REGISTRABLE
   └─ CORE                      ├─ LABEL
      ├─ NUMWORD  one           │  └─ CORE
      ├─ NUM      2             │     ├─ NUM      7
      └─ NUMWORD  three         │     └─ NUMWORD  eleven
                                └─ SUFFIX
                                   └─ TLD  com
```

**Typo direction.** The structure model picks a same-role substitution of one numeral leaf; the
`numeral/<lang>` expert decodes it through the language's numeral trie. With the fixture table,
`one` → `1` gives `12three` and `2` → `two` gives `onetwothree`: both Go `want` values are trie
paths and training targets. For the realistic name (illustrative):

```
<typo> <numeral.cardinal> NUM 7        →  seven  −0.3            (seveneleven.com)
<typo> <numeral.cardinal> NUMWORD eleven  →  11   −1.4            (711.com, both leaves: 7-11)
```

The trie guarantees only real numeral forms come out; the network ranks which ones people register.

**Correction direction.** `<correct> onetwothree` → `<numeral.cardinal> one2three`, undoing a Go
`want`. On detect, `seveneleven.com` decodes through the protected-name trie to
`<numeral.cardinal> 7eleven.com`. The numerals-to-digits key (`seveneleven` → `711`, `7eleven` →
`711`) would find the same pair if the beam missed it.

**Detect** (illustrative):

```
candidate  seveneleven.com
target     7eleven.com
kind       numeral.cardinal
tree diff  replace leaf NUM "7" → NUMWORD "seven"  (table entry 7 ↔ seven, en)
log-prob   correct −0.3 · forward −0.3   found by: beam and numerals-to-digits key
intent     0.7 (intentional-leaning prior)
```

## The network

A numeral swap is a **same-role substitution of a `NUM` or `NUMWORD` leaf** in the tag tree of the
[tokenizer](../tokenizer.md): the tagger finds `seven` in `seveneleven` as `NUMWORD`, `7` in
`7eleven` as `NUM`, and does not tag `ten` inside `kitten`. That removes the teacher's mid-word
nonsense at the source.

The class editor's structure level chooses the substitution; the kind token routes the new leaf to
the **`numeral/<lang>` lexical expert**, a small editor (d = 128, 2 layers) that serves both numeral
kinds, with its output slot **constrained**:

- **Constraint trie:** a query over the `NUMWORD` role of the [lexicon](../lexicon.md) (loaded from
  `numeral.lst`) for the language: the digit strings and cardinal words, plus compositions the
  language's numeral grammar allows (`twenty` + `four` ↔ `24`). Stored at
  `models/class/<class>/vocab/numeral.cardinal`, keyed by language. The decoder cannot emit a
  numeral outside it.
- **Typo direction** (`<typo>`, `<numeral.cardinal>`): leaf `[B, L]` (L ≤ 32) + neighbouring leaves
  and roles + `Context` `[B, d_ctx]` → N numeral forms with log-probs `[B, N]`, default N = 4. The
  network's probabilities rank the trie entries: `7eleven` → `seveneleven` far above `sevenelevan`
  (not in the trie) or `VII` (not a cardinal form here).
- **Correction direction** (`<correct>`): observed leaf → kind token, then the intended form,
  through the same trie: `5` in `5guys` → `<numeral.cardinal> five`.
- **`exhaustive` option:** walks every trie entry that is a form of the leaf's value and scores
  each, for pre-registration sweeps.
- **Context fields that matter:** `language` (which table and model), `ecosystem` (digits are common
  in package names, `log4j`, `web3`, less so in brand domains), `script` (Arabic-Indic and
  Devanagari digits are distinct code points; canonicalisation decides whether they count).

`(numeral, lang)` resolves to `models/algo/numeral/<lang>` or `models/algo/numeral/_multi`. The trie
always comes from the language's own table, so `_multi` only changes ranking, never what can be
emitted.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `NUMWORD` spans; `NUM` spans come from the tokenizer's patterns, not the lexicon.
- **Slot:** Constrained: `NUMWORD where fact.numeral_type = 'cardinal' and language = <lang>`, plus digits. The loader sets `numeral_type = 'cardinal'` on the second column of `numeral.lst` (`1 one first`).
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Word frequency per language.
- **Adds back:** New numeral spellings per language, as `NUMWORD` entries.

## Training data

- **L0 teacher:** `rust/corpus/cns/<lang>/<class>.jsonl`, filtered to swaps on `NUM` / `NUMWORD`
  leaves. Weight 0.5, both directions. Its full output is also the oracle set for evaluation.
- **Labels from the world:** a variant is a strong positive when it is registered next to its
  target (L1 `name` and `package` rows, zone data for domains), or appears in known-squat lists and
  advisories. Up-weighted by target popularity; both directions.
- **Hard negatives:** mid-word matches the tagger should not produce (`kit10`, `m1y`, `of10` from
  `often`) train the tagger, not this network; legit pairs where both forms are independent products
  go to the intent head.
- **L0b observed:** almost none; people rarely produce this kind by accident in text.

## In the DAG

Generate path: **D** canonicalise → **D** split → **NN** tokenize and tag → **NN** structure permute
(same-role substitution of a `NUM` / `NUMWORD` leaf) → **NN** `numeral/<lang>`, `<typo>`
`<numeral.cardinal>`, trie-constrained decode of the leaf → **D** reassemble → **D** merge → **D** dedupe, registry-identity filter → **D** existence check ([lexicon](../lexicon.md): registered or unregistered) → **NN** intent head → **D** emit.

Detect path: **D** canonicalise → **D** split → **NN** tokenize and tag → **NN** `numeral/<lang>`,
`<correct>`, on each numeral leaf through the numeral trie → **NN** class editor, `<correct>`, beam
over the protected-name trie → **D** numerals-to-digits key ∥ **NN** ANN retrieval (backstop) → **NN**
forward check, `<typo>` → **D** tree diff → **NN** intent head → **D** score / merge → **D** apply-policy → **D**
emit.

## Detection

Correction recovers `(7eleven, numeral.cardinal, log-prob)` from `seveneleven`. The two are far
apart by edit distance, so the backstop matters more here than for most kinds: the
**numerals-to-digits key** rewrites every numeral leaf to digits and exact-matches against protected
names normalised the same way. It is a deterministic lookup only; it never generates. ANN retrieval
covers the rest. The forward check scores `P(observed | target, numeral.cardinal)`;
`numeral.cardinal` and [`numeral.ordinal`](ons.md) are separated by the kind token, which follows
the trie column matched.

Evidence: target, each swapped leaf with its role and table entry (`7 ↔ seven`, language `en`),
direction, correction and forward log-probs, which path found it (beam or key), intent score,
resolved model id. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`seven → 7`, token level).

## Evaluation

- **Typo hit-rate@N** (N = 1, 4) of real registered numeral variants.
- **Teacher-variant recovery / oracle:** with `exhaustive`, the trie must reproduce 100 % of the
  teacher's valid variants (a **D** test); report which teacher outputs are dropped by design
  (mid-word, runaway chains). Without it, top N must cover the known-positive entries.
- **Correction top-1 / top-5** on known numeral squats against the protected trie.
- **Beam vs backstop recall:** share found by the beam, by the numerals-to-digits key, by ANN.
- **Precision on hard negatives:** legit digit/word sibling brands; mid-word strings must not be
  tagged as numerals.
- Gold-set cases: `seveneleven` for `7eleven`, `5guys` for `fiveguys`, hard negative `kit10`.

## Limits and open questions

- Compositional numbers beyond the table (`hundredandone`): how far the trie composes per language
  grammar before it grows too large.
- Leetspeak and sound-alike digits (`4` for `for`, `2` for `to`, `gr8`) are not cardinals; they
  belong to [hs](hs.md) or a separate kind.
- Native digit systems (Arabic-Indic, Devanagari, CJK `一二三`): which the canonicaliser folds into
  ASCII decides whether they are this kind or [hr](hr.md).
- Positives from co-registration are biased towards domains; packages have few labelled examples.

## See also

- [README.md](README.md): the index, directions and the Constrained mode.
- [ons](ons.md): the ordinal counterpart on the same network and key.
- [../lexicon.md](../lexicon.md): known tokens per role, existence checks.
- [../tokenizer.md](../tokenizer.md): `NUM` / `NUMWORD` tags and the structure model.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
