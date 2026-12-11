# afx — Affix Squatting

## Summary

- **Family:** Namespace & affix.
- **Mode:** Hybrid.
- **Rust kind:** `namespace.affix`.
- **Intent prior:** intentional.
- **Classes:** `Package`, `Repository`. The affix attaches to the **core name**, never to the
  registry-qualified key: `npm:lodash` has core `lodash`, and `py-npm:lodash` is not a name any
  registry holds. The split operator strips the qualifier before enumeration and puts it back after.

## What it captures

A protected name bracketed by an ecosystem or role token: `lodash` → `lodash-js`, `node-lodash`,
`lodash-utils`; `requests` → `py-requests`, `requests-py`, `python-requests`; `colors` →
`colors-cli`; `axios` → `axios-sdk`, `axios-core`; `python-dateutil` → `python3-dateutil`.

It fools people because real ecosystems name ports, bindings and companions exactly this way
(`node-fetch`, `lodash-es`, `requests-oauthlib`, `@types/*`). A bracketed name reads as an official
companion of the target rather than as a different package, and nothing in the core is misspelled.

The Go teacher (`internal/plugins/variant/afx`) uses one hard-coded list for every registry: 10
prefixes (`py`, `py-`, `python-`, `node-`, `js-`, `go-`, `lib`, `lib-`, `the-`, `get-`) and 18
suffixes (`2`, `3`, `js`, `-js`, `py`, `-py`, `-python`, `-cli`, `-dev`, `-core`, `-utils`, `-api`,
`-sdk`, `-lib`, `.js`, `-ng`, `-master`, `-official`). That gives exactly 28 candidates per name,
the same on npm as on crates.io.

## The network

Two parts, one deterministic and two learned.

**Enumerator (D).** Brackets the core with every affix in the registry's vocabulary snapshot,
applies the registry's separator rules (PyPI PEP 503 collapses `-`, `_`, `.`; npm keeps them
distinct) and drops results that canonicalise to the input. The set is closed and small; a network
that learned to emit `lodash-js` would only add misses and hallucinated affixes.

**Affix LM (NN, offline).** A char LM instance over affix strings, conditioned on `Context`
(ecosystem/registry) and a position token (`<prefix>` | `<suffix>`): `P(affix | registry,
position)`. Input affix chars `[B, A]` (A ≤ 16) plus position `[B, 1]` and `Context` `[B, d_ctx]`;
output a length-normalised log-prob `[B]`. It is what lets the vocabulary **grow from data per
ecosystem** instead of staying a hard-coded list: it scores the affixes mined from registry names
(see Training data) and keeps the productive ones, so crates.io gets `-rs`, `rust-`, `-sys`, npm gets
`-ts`, `-esm` and `-plugin`, PyPI gets `py`, `-python`, `3`. The LM runs in the
lifecycle pipeline, not per request: its output is a versioned vocabulary of the top V affixes per
registry (V ≈ 200, plus the teacher's 28 as a seed), stored in L1 and frozen into the bundle so
generation stays deterministic per bundle. Weights: `models/class/<class>/affix_lm`.

**Ranker (NN).** A two-layer MLP scoring head on the class confusability encoder. Inputs: target
embedding `[B, d]` (d = 256, read from L1), candidate embeddings `[B, K, d]`, structural features
`[B, K, f]` (f ≈ 16: affix LM score, position, separator, affix length, whether the variant already
exists in the registry, whether it is published by the target's maintainers, target popularity),
and `Context` `[B, d_ctx]`. Output logits `[B, K]`, softmaxed over the enumerated set:
`P(variant | target, context)`. Weights: `models/class/<class>/ranker`.

**Context fields that matter:** ecosystem/registry first (it picks the vocabulary and separator
rules); target embedding (a CLI tool takes `-cli`, a web framework takes `-js`); co-occurring
dependencies (a project full of `react-*` makes a `react-` prefix unremarkable). Language matters
little.

## Training data

- **L0 teacher:** `rust/corpus/afx/_any/package.jsonl` and `repository.jsonl`. Used for kind-head
  labels (`namespace.affix`, free from the path), for the edit-op tagger's insert spans, and as a
  parity oracle for the enumerator's seed list. It carries no ranking signal: all 28 are uniform.
- **Mined vocabulary:** from `db sync <registry>` names. The class segmenter splits each name; when
  a name is `A + core` (or `core + A`) and `core` is itself a registered name, `A` is one affix
  observation for that registry. Counts per registry train the affix LM.
- **Real positives** (`source = real`): known malicious affix squats from public malicious-package
  advisories and registry takedowns. Ranker and intent-head positives, weight 1.0.
- **Hard negatives:** legitimate companions published by the target's own maintainers or org
  (`lodash-es`, `react-dom`, `@types/node`, `requests-oauthlib`). Heavy weight for the intent head.
- **Splits:** by target core, so test targets never appear in training; real positives also split
  by publish date to measure drift.

## In the DAG

Generate: **D** canonicalise → **D** split (strip registry qualifier) → **D** affix enumerate
(registry vocabulary snapshot) → **NN** ranker → **D** re-qualify, drop identities and
maintainer-owned names → **NN** intent head → **D** merge with other kinds → **D** dedupe → **D** emit.

Detect: **D** canonicalise → **D** split → **D** affix strip (longest match against the registry
vocabulary, then exact lookup of the remainder in the protected set) in parallel with **NN**
confusability encoder → **NN** ANN retrieval → **NN** edit-op tagger → **NN** kind head → **NN**
ranker (score the candidate within its target's enumerated set) → **NN** intent head → **D**
metadata join → **D** apply-policy → **D** emit.

The affix strip is a D lookup because a long affix pushes the whole-string embedding away from the
target; exact core recovery catches `lodash-utils` that ANN alone ranks low.

## Detection

The kind head fires `namespace.affix` when the tagger's path is one contiguous insert at the start
or end of the core, the inserted span is a vocabulary affix (or scores high under the affix LM),
and the remaining core matches a protected target. A core that is also edited
(`lodahs-js`) yields `namespace.affix` plus the character kind, multi-label.

Evidence on the finding: target, affix string, position, separator, whether the affix came from
the seed or the mined vocabulary, its affix LM score for the registry, the ranker probability,
maintainer overlap with the target, and the download gap. In SARIF these go in `properties`.

## Evaluation

- **Recall@k** (k = 10, 28) of held-out real affix squats in the ranked set. Primary metric.
- **Vocabulary coverage:** share of real affix squats whose affix is in the mined vocabulary versus
  the teacher's fixed 28. The mined vocabulary must cover a strict superset.
- **Kind-head F1** for `namespace.affix`, and confusion against `namespace.combo` and
  `structure.hyphen_insert`.
- **Precision on hard negatives** at the policy threshold.
- Gold-set cases: `python3-dateutil` for `python-dateutil`, `lodash-js`, `node-lodash`,
  `requests-py`; negatives `lodash-es`, `react-dom`, `node-fetch`, `@types/node`.

## Limits and open questions

- Registries are full of legitimate affixed names; precision rests on the maintainer-overlap and
  popularity features more than on the string. Ownership data per registry varies in quality.
- Mining from synced names also mines attacker affixes. That is useful signal, but the miner must
  not learn from names later taken down without labelling them.
- Where is the boundary with `cb`? `-utils` is a role affix, `-secure` a lure keyword. A
  clustering rule on the mined tokens or a shared vocabulary with a learned type tag?
- The Go teacher also applies afx to `Username`. Does the Rust `Username` class get this kind?
- `_any` as the corpus path segment for layout- and language-free kinds needs to be agreed in
  [README.md](README.md). `affix_lm` and `ranker` are new names under `models/class/<class>/`; they
  should be confirmed in [../networks.md](../networks.md).

## See also

- [README.md](README.md): the index, modes and kind head.
- [cb](cb.md), [nsc](nsc.md): the other namespace and affix kinds.
- [../networks.md](../networks.md): char LM, confusability encoder, intent head.
- [../data.md](../data.md): teacher corpus, registry sync, the variant graph.
- [../kernel.md](../kernel.md): the generate and detect DAGs.
- [../detection.md](../detection.md): how kind and intent become a finding.
- [../orchestration.md](../orchestration.md): the lifecycle pipeline that refreshes the vocabulary.
