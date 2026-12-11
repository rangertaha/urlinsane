# cb — Combo Squatting

## Summary

- **Family:** Namespace & affix.
- **Mode:** Hybrid.
- **Rust kind:** `namespace.combo`.
- **Intent prior:** intentional.
- **Classes:** `Package`, `Repository`. Like [afx](afx.md), the keyword attaches to the **core
  name**, not the registry-qualified key; the split operator strips and restores the qualifier.

## What it captures

A protected name joined to a meaningful word that suggests a function, a trust level or an action:
`stripe` → `stripe-payments`, `stripepay`; `axios` → `axios-secure`, `secure-axios`; `web3` →
`web3-wallet`; `discord.js` → `discord-selfbot`; `ethers` → `ethers-provider-update`.

It differs from an affix in what the added token *means*. An affix (`-js`, `py-`, `-cli`) says
"this is the same thing for another ecosystem or role". A combo keyword says "this is the
target plus a feature you want": security, login, payment, wallet, update, helper. The target is
spelled perfectly and the keyword is plausible for the target's users, so nothing looks wrong.

The Go teacher (`internal/plugins/variant/cb`) crosses the name with a keyword vocabulary in four
join forms: `name-kw`, `namekw`, `kw-name`, `kwname`. It skips a keyword equal to the name (that
is a repetition) and leaves dotted forms to `si`. The vocabulary is the English synonym word list
from `datasets/` (263 words, about 1k variants per name); the teacher deliberately does not widen
it to all languages (about 26k per name), because a keyword only works when it reads as plausible
to the target's audience.

## The network

**Enumerator (D).** Crosses the core with the vocabulary snapshot for `(registry, language)` in
the four join forms, applies the registry's separator rules (PyPI collapses `-`/`_`/`.`, so two of
the four forms can merge) and drops identities. K = 4·V before dedupe. The cross-product itself is
exact; a network asked to emit it would drop and invent joins.

**Keyword LM (NN, offline).** A char LM instance over keyword strings, conditioned on `Context`
(ecosystem/registry, language) and a position token: `P(keyword | registry, language, position)`.
Same shapes as the affix LM in [afx](afx.md) (`[B, A]` chars, A ≤ 24, `[B, d_ctx]` context, `[B]`
log-prob). Learning matters more here than for afx because the vocabulary is open and depends on
the audience: npm squats lean on `wallet`, `token`, `discord`, `selfbot`; PyPI on `auth`, `utils`,
`setup`; a Japanese brand's users read Japanese keywords. The LM scores tokens mined from registry
names and keeps the top V per registry and language (V ≈ 1–2k, plus the teacher's synonym list as
a seed). The result is a versioned vocabulary in L1, frozen into the bundle. Weights:
`models/class/<class>/affix_lm` (shared with afx; a kind token selects affix or keyword).

**Ranker (NN).** The class ranker head (see [afx](afx.md)) with one addition: a keyword embedding
table `[V, d_k]` (d_k = 64) whose dot product with the target embedding scores *topical fit*, so a
crypto library ranks `wallet` and `key` above `login`, an HTTP client ranks `proxy` and `retry`.
Inputs: target `[B, d]`, candidates `[B, K, d]`, keyword ids `[B, K]`, features `[B, K, f]` (join
form, position, keyword LM score, keyword frequency in the registry, whether the variant exists,
maintainer overlap), `Context` `[B, d_ctx]`. Output `[B, K]` softmaxed over the set:
`P(variant | target, context)`. Generation keeps the top N (default 64) of roughly 1–8k.

**Context fields that matter:** ecosystem/registry and language (they pick the vocabulary);
target embedding (topical fit); co-occurring dependencies (a web3 project makes `wallet` combos of
`ethers` likelier lures).

## Training data

- **L0 teacher:** `rust/corpus/cb/<lang>/package.jsonl` and `repository.jsonl`, one file per
  vocabulary language. Kind-head labels and enumerator parity. Uniform, so no ranking signal.
- **Mined vocabulary:** the class segmenter splits synced registry names; a token adjacent to a
  registered core is a keyword observation for that registry. Separates from afx by token shape
  (whole dictionary word versus short ecosystem token) and by the LM's kind token.
- **Real positives** (`source = real`): known malicious combo packages from public advisories and
  takedowns. Ranker and intent-head positives.
- **Hard negatives:** legitimate plugin and integration packages that combine a popular name with a
  word by design (`jest-junit`, `eslint-plugin-react`, `stripe-mock`, `express-session`), weighted
  by popularity and maintainer reputation.
- **Splits:** by target core; real positives also by publish date.

## In the DAG

Generate: **D** canonicalise → **D** split → **D** resolve vocabulary `(registry, lang)` → **D**
keyword enumerate (four joins) → **NN** ranker → **D** re-qualify, drop identities and
maintainer-owned names → **NN** intent head → **D** merge → **D** dedupe → **D** emit.

Detect: **D** canonicalise → **D** split → **NN** class segmenter → **D** token match (any token
run equal to a protected core, the rest a vocabulary keyword) in parallel with **NN** confusability
encoder → **NN** ANN retrieval → **NN** edit-op tagger → **NN** kind head → **NN** ranker → **NN**
intent head → **D** metadata join → **D** apply-policy → **D** emit.

## Detection

`namespace.combo` fires when the tagger shows one contiguous insertion at a token boundary (or a
run-together join) whose inserted span is a whole word, and the rest is a protected core. An
inserted word outside the vocabulary still fires, at lower confidence, scored by the keyword LM.
Edits inside the core (`stirpe-payments`) add the character kind, multi-label.

Evidence: target, keyword, join form, position, vocabulary source (seed or mined), keyword LM
score, topical-fit score, ranker probability, maintainer overlap, download gap.

## Evaluation

- **Recall@N** (N = 32, 64) of held-out real combo squats in the ranked set. Primary metric.
- **Vocabulary coverage** of real combo keywords, mined versus the teacher's synonym list.
- **Kind-head F1**, and confusion against `namespace.affix` and `structure.token_order`.
- **Precision on hard negatives** at the policy threshold.
- Gold-set cases: `discord-selfbot` for `discord.js`, `web3-wallet`, `stripe-payments`; negatives
  `eslint-plugin-react`, `express-session`, `jest-junit`.

## Limits and open questions

- Plugin ecosystems (`eslint-plugin-*`, `babel-plugin-*`) are combos by convention; the ranker
  must learn the convention per registry or the policy needs a per-registry allowlist pattern.
- The Go teacher binds cb to every class, including `Domain` (`paypal-login.com`, suffix kept).
  This page scopes it to `Package` and `Repository`; does the `Domain` class take
  `namespace.combo` too, or does its seq2seq cover combos?
- How to choose the vocabulary language for a target without a language hint: the target's
  registry metadata, the project's README language, or both?
- Shared `affix_lm` with a kind token versus separate afx and cb LMs.

## See also

- [README.md](README.md): the index, modes and kind head.
- [afx](afx.md), [nsc](nsc.md): the other namespace and affix kinds.
- [../networks.md](../networks.md): char LM, confusability encoder, intent head.
- [../data.md](../data.md): teacher corpus, registry sync, the variant graph.
- [../kernel.md](../kernel.md): the generate and detect DAGs.
- [../detection.md](../detection.md): how kind and intent become a finding.
- [../orchestration.md](../orchestration.md): the lifecycle pipeline that refreshes the vocabulary.
