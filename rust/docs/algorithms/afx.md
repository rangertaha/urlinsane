# afx — Affix Squatting

## Summary

- **Family:** Namespace & affix.
- **Mode:** Constrained.
- **Rust kind:** `namespace.affix`.
- **Intent prior:** intentional.
- **Classes:** every class, each with its own learned affix vocabulary. The affix attaches to the
  class's **core**, never to a qualified key: `npm:lodash` has core `lodash` (`py-npm:lodash` is not
  a name any registry holds), and `paypal.com` has core `paypal`, suffix kept.
- **Networks:** the class trunk's parse heads build the name tree; the class **editor** inserts an
  `AFFIX_*` role at the structure level and fills it at the leaf level through the trie
  `models/class/<class>/vocab/namespace.affix`. Both directions. The vocabulary is learned offline by
  the editor in language-model mode (`affix_lm`).

## What it captures

A protected name bracketed by a short ecosystem or role token. What counts as an affix depends on
the class:

- `Package`: `lodash` → `lodash-js`, `node-lodash`, `lodash-utils`; `requests` → `py-requests`,
  `python-requests`; `python-dateutil` → `python3-dateutil`; `axios` → `axios-sdk`.
- `Domain`: `paypal.com` → `paypal-secure.com`, `paypal-support.com`, `mypaypal.com`.
- `Username`: `stripe` → `realstripe`, `stripe_official`, `thestripe`.

It fools people because real names are built exactly this way (`node-fetch`, `lodash-es`,
`@types/*`, a brand's `-support` handle). A bracketed name reads as an official companion of the
target, and nothing in the core is misspelled.

A **brand-adjacent** name from the editor's generative mode ([coverage.md](../coverage.md#new-levels-identity-and-generative))
can look the same. A name one inserted affix away from a protected name is `afx`; the generative
kind owns names with no single protected source.

The Go teacher (`internal/plugins/variant/afx`) binds to `Package`, `Repository` and `Username` and
uses one hard-coded list for all of them: 10 prefixes (`py`, `py-`, `python-`, `node-`, `js-`,
`go-`, `lib`, `lib-`, `the-`, `get-`) and 18 suffixes (`2`, `3`, `js`, `-js`, `py`, `-py`,
`-python`, `-cli`, `-dev`, `-core`, `-utils`, `-api`, `-sdk`, `-lib`, `.js`, `-ng`, `-master`,
`-official`): 28 candidates per name, the same on npm as on crates.io.

## Walkthrough

**Go test case.** From `internal/plugins/variant/afx/afx_test.go`:

```go
// prefix and suffix words glued to the name.
func TestGeneratesKnownVariants(t *testing.T) {
	got := afx.Spec().Gen("example")
	want := []string{"libexample", "example2", "the-example"}
```

It is a subset check (`varianttest.Missing`): Go emits all 28, and these three must be among them.
The other tests state rules Rust keeps: `TestNeverReturnsItsInput` (the registry-identity filter),
`TestReturnsNoDuplicates` (dedupe), and `TestEmptyInputIsQuiet` (an empty core yields nothing).
`afx.Spec()` takes no fixture; the list is built in.

**Parse.** The test input and a realistic PyPI name:

```
example                         pypi:requests
NAME                            NAME (Package)
└─ CORE_PHRASE                  ├─ REGISTRY  pypi
   └─ CORE  example             └─ CORE_PHRASE
                                   └─ CORE  requests
```

**Typo direction.** The editor first inserts a role at the structure level (`AFFIX_ROLE` before
`CORE` gives `lib|example`, `the-|example`; a `VERSION` leaf after `CORE` gives `example|2`, which
the teacher labels an affix), then fills the slot through the trie. All three Go `want` outputs are
teacher pairs, so they are training targets. For `requests` on PyPI (illustrative log-probs):

```
python-requests   −1.1   AFFIX_ECO before CORE
requests-py       −1.6   AFFIX_ECO after CORE
py-requests       −1.9
requests3         −2.4   VERSION after CORE
librequests       −6.8   (teacher: uniform; network: rare on PyPI)
```

The teacher gives all 28 equal weight. The editor ranks by registry and topic, and the trie means
it can only emit entries in the PyPI vocabulary.

**Correction direction.** `the-example` → `<namespace.affix> example`: the structure level deletes
the `AFFIX_ROLE` leaf. For a squat, `python-requests` → `<namespace.affix> requests`, with the
intended name decoded through the protected-name trie, so only a protected package can come out.

**Detect** (illustrative):

```
candidate   pypi:python-requests
target      pypi:requests         kind namespace.affix
tree diff   insert leaf AFFIX_ECO "python-" attaches_to CORE "requests"
log-probs   correct −0.2   forward −1.1
intent      0.91 (intentional prior; new publisher, no maintainer overlap)
```

## The network

**Parse.** The class trunk's parse heads (the tokenizer, see [../tokenizer.md](../tokenizer.md)) tag
each token with a role and build the [name tree](../tokenizer.md#the-name-tree): `pythondateutil`
→ `python` (`AFFIX_ECO`) · `date` · `util` (`CORE`). An affix is a leaf tagged `AFFIX_ECO` or
`AFFIX_ROLE` that `attaches_to` the `CORE` node, so this kind is one tree edit.

**Structure level.** The class editor (`models/class/<class>/editor`) samples
[structure permutations](../tokenizer.md#tag-permutations-generating-at-the-structure-level) that
**insert an `AFFIX_ECO` or `AFFIX_ROLE` role** before or after `CORE`: `AFFIX_ECO(?) · CORE(lodash)`.
It learns per class where affixes go (for packages, ecosystem markers first and role markers last).
In the correction direction it deletes the affix leaf.

**Leaf level, typo direction.** `P(variant | name, namespace.affix, context)`. The editor fills the
open slot through the vocabulary trie and copies the core, then the registry's separator rules apply
(PyPI PEP 503 collapses `-`, `_`, `.`; npm keeps them). It cannot invent an affix; its probabilities
decide which affixes a target is likely to get (a CLI tool takes `-cli`, a bank `-secure`). A leaf
edit in `CORE` can ride on the same template, so `lodahs-js` is affix plus transposition, with the
slip routed to the keyboard expert as usual.

**Leaf level, correction direction.** `P(kind, intended | observed, context)`. The decoder emits the
kind token first, then the intended name. The affix and its position come from the tree diff (D).

**Vocabulary.** The editor in language-model mode over token sequences (`affix_lm`,
`models/class/<class>/editor`) runs offline in the lifecycle pipeline. It learns from tokens the
parse heads tag `AFFIX_ECO` or `AFFIX_ROLE` in registry names and known squats, conditioned on class,
registry and position, and keeps the productive ones: npm `-ts`, `-esm`, `-plugin`; crates.io `-rs`,
`rust-`, `-sys`; `Domain` `-login`, `-secure`, `my`; `Username` `real`, `_official`, `the`. The top
V per class and registry (V ≈ 200, the teacher's 28 as a seed) goes to `vocab/namespace.affix`,
frozen into the bundle. The `exhaustive` option walks the whole vocabulary with network scores.
The trie is a query over the [lexicon](../lexicon.md) (`AFFIX_ECO`/`AFFIX_ROLE where class = <class>
and registry = <registry>`), and its result hash is frozen into the bundle. Each generated variant
is also checked against the lexicon's existence roles (`PACKAGE`) and marked `registered` or
`unregistered`; a correction to a name that does not exist is discarded.

**Context.** Ecosystem / registry first (it selects the vocabulary and separator rules); the target
embedding; co-occurring names (a project full of `react-*` makes a `react-` prefix unremarkable);
per-affix facts (frequency in the registry, share of squats) as data. Language matters little.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `AFFIX_ECO`, `AFFIX_ROLE` and `CORE`.
- **Slot:** Constrained: `AFFIX_* where class = <class> and registry = <registry>`, ranked by frequency.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Affix frequency per registry; the target's rank and download gap.
- **Adds back:** New affixes found by the affix LM in registry names and known squats, as `AFFIX_*` entries (taught entries go through promote).

## Training data

- **L0 teacher.** `rust/corpus/afx/_any/<class>.jsonl` for `Package`, `Repository`, `Username`. Each
  pair is a typo example, flipped a correction example, and parsed on both sides a structure pair.
  Uniform, so low weight. `Domain` has no teacher rows (see open questions).
- **Mined vocabulary.** The parse heads tag `db sync <registry>` names; a token tagged `AFFIX_*` next
  to a `CORE` that is itself registered is one affix observation. Counts train `affix_lm`.
- **Real positives** (`source = real`): affix squats from advisories, registry takedowns, phishing
  feeds and impersonation reports. Both directions, upweighted; for `Domain` they are the only data.
- **Negatives.** Legitimate companions by the target's own maintainers or org (`lodash-es`,
  `react-dom`), or long-standing ecosystem companions (`@types/node`, `requests-oauthlib`): unlikelihood targets and intent-head negatives.
- **Splits.** By target core; real positives also by publish date to measure drift.

## In the DAG

Generate: canonicalise (**D**) → split, strip qualifier (**D**) → parse heads (**NN**) → editor,
structure level: insert `AFFIX_*` (**NN**) → per template: editor, leaf level, slot through the
`vocab/namespace.affix` trie (**NN**) → reassemble, re-qualify, registry-identity filter, drop
maintainer-owned names, dedupe (**D**) → intent head (**NN**) → emit (**D**).

Detect: canonicalise (**D**) → split (**D**) → parse heads (**NN**) → editor correction beam over the
protected-name trie (**NN**) → backstop: ANN retrieval on the confusability head (**NN**) and affix
strip (**D**) → editor typo-direction forward check (**NN**) → alignment head (**NN**) → tree diff,
metadata join (**D**) → intent head (**NN**) → merge, score, apply-policy, emit (**D**).

## Detection

The correction beam returns `(target, kind, log-prob)`. The backstop adds what the beam missed: ANN
retrieval, and the **affix strip** key (drop tokens tagged `AFFIX_*` or `KEYWORD`, then exact lookup
of the remainder in the protected set). A long affix pushes a whole-string embedding away from the
target, so the strip catches cases ANN ranks low. The forward check scores the pair in the typo
direction. A core that is also edited (`lodahs-js`) gets two kind tokens.

Evidence: target, affix and its role, position, separator, seed or mined, the tree diff, correction
and forward log-probs, maintainer overlap and download gap. In SARIF these go in `properties`. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`+ -js` on npm, structure level).

## Evaluation

- **Typo hit-rate@N** (N = 10, 28): held-out real affix squats in the top N. It must beat the
  uniform teacher.
- **Correction top-1 / top-5:** real squats corrected to the right target with kind
  `namespace.affix`.
- **Oracle coverage:** the top N includes every known-positive affix of the vocabulary for the
  target; a miss is a recall bug. The mined vocabulary covers a strict superset of the teacher's 28.
- **Teacher rules as tests:** never the input, no duplicates, nothing for an empty core.
- **Beam vs backstop recall**, and **precision on hard negatives** at the policy threshold.
- Gold-set cases: `python3-dateutil`, `lodash-js`, `node-lodash`, `paypal-secure.com`,
  `stripe_official`; negatives `lodash-es`, `react-dom`, `node-fetch`, `@types/node`.

## Limits and open questions

- `Domain` has no afx teacher rows, because Go does not bind afx to domains. Should the exporter
  emit them, or is real data plus the [cb](cb.md) overlap enough?
- Registries are full of legitimate affixed names; precision rests on maintainer overlap and
  popularity more than on the string.
- Mining from synced names also mines attacker affixes: useful, but names later taken down must be
  labelled, not learned as normal.
- The boundary with [cb](cb.md) is a role-head decision (`AFFIX_ROLE` `-utils` versus `KEYWORD`
  `-secure`); `2`/`3` are tagged `VERSION` but labelled afx by the teacher. How stable is that?

## See also

- [README.md](README.md): the two directions, decoding modes and families.
- [cb](cb.md), [nsc](nsc.md): the other namespace and affix kinds.
- [../tokenizer.md](../tokenizer.md): roles, the name tree and structure permutations.
- [../lexicon.md](../lexicon.md): the tag database the tries and facts are queries over.
- [../networks.md](../networks.md): the trunk and its heads, the editor, LM mode.
- [../data.md](../data.md): teacher corpus, registry sync, the variant graph.
- [../kernel.md](../kernel.md): the generate and detect DAGs.
- [../detection.md](../detection.md): correct-then-match and findings.
- [../orchestration.md](../orchestration.md): the lifecycle pipeline that refreshes the vocabulary.
