# nsc — Namespace Confusion

## Summary

- **Family:** Namespace & affix.
- **Mode:** Hybrid.
- **Rust kind:** `namespace.scope`.
- **Intent prior:** intentional.
- **Classes:** `Package`, `Repository`. The transform applies to the **core**, the part scoping
  belongs to (`@acme/tool`), not the registry-qualified key (`npm:@acme/tool`); splitting the whole
  key on its first `/` would treat half the registry qualifier as an org.

## What it captures

A name moved between the namespacing conventions registries and forges use:

- npm scope `@org/pkg` → `pkg`, `org-pkg`, `org/pkg`, `orgpkg`;
- forge path `org/pkg` → `pkg`, `org-pkg`, `@org/pkg`;
- flat `org-pkg` → `@org/pkg`, `org/pkg`.

Examples: `@acme/billing` → `acme-billing`, `billing`; `vercel/next.js` → `@vercel/next.js`;
`babel-core` → `@babel/core`.

It is the shape of **dependency confusion**. An internal scoped package `@acme/billing` is served
from a private registry; an attacker publishes `acme-billing` or `billing` on the public one, and a
misconfigured client or a developer typing from memory resolves the public name. Every character
of the target survives; only the namespace convention changed, which a reader does not check.

The Go teacher (`internal/plugins/variant/nsc`) hard-codes the three conventions above and splits a
flat name on its **first** hyphen only.

## The network

**Enumerator (D).** A per-registry table of namespace conventions, held as data: npm scopes, forge
`owner/repo`, flat names (PyPI, crates.io have no namespaces), Go module paths
(`github.com/org/pkg`), Maven `groupId:artifactId`, container `namespace/image`. The enumerator
parses the core under its own convention and re-renders it under each sibling. Unlike the teacher
it emits **every** hyphen cut of a flat name (`react-native-maps` → `@react/native-maps` and
`@react-native/maps`), because the right cut is a question of fact, not of rule. The set is a
handful per name; there is nothing here a network should learn to enumerate.

**Ranker (NN).** The class ranker head (see [afx](afx.md)). There is no vocabulary to grow, so all
the learning is in ranking. Inputs: target `[B, d]`, candidates `[B, K, d]` (K ≤ 16), features
`[B, K, f]`, `Context` `[B, d_ctx]`; output `[B, K]` softmaxed: `P(variant | target, context)`.
Features that carry the signal:

- **registrability by a stranger:** an npm scope is owned, so `@acme/x` cannot be published by an
  attacker unless the scope is unclaimed; a flat `acme-x` or bare `x` can. Read from registry sync;
- whether the sibling name already exists, and who publishes it;
- whether the org is a known publisher in the registry;
- the hyphen cut's plausibility (does `@react-native` exist as a scope?).

**Context fields that matter:** ecosystem/registry above all (it picks the convention table);
co-occurring dependencies (a project with several `@acme/*` deps makes an unscoped `acme-*` much
more suspicious); private-registry configuration when the scan sees it (an `.npmrc` scope mapping
marks `@acme` as internal). Target embedding and language matter little.

## Training data

- **L0 teacher:** `rust/corpus/nsc/_any/package.jsonl` and `repository.jsonl`. Kind-head labels and
  enumerator parity for the three teacher conventions. Uniform, no ranking signal.
- **Registry sync:** scope and org ownership, publishers, and pairs of real names that differ only
  by convention. Most such pairs are legitimate (a project that moved to a scope), which makes them
  the hard negatives.
- **Real positives** (`source = real`): public dependency-confusion advisories and malicious
  packages that shadow a scoped or internal name.
- **Hard negatives:** legitimate migrations by the same maintainers: `babel-core` / `@babel/core`,
  `angular` / `@angular/core`, `aws-sdk` / `@aws-sdk/client-s3`, `vue-cli` / `@vue/cli`.
- **Splits:** by org, so no org's names appear on both sides.

## In the DAG

Generate: **D** canonicalise → **D** split (strip registry qualifier) → **D** parse convention →
**D** convention enumerate (all siblings, all hyphen cuts) → **NN** ranker → **D** re-qualify, drop
names owned by the same publisher → **NN** intent head → **D** merge → **D** dedupe → **D** emit.

Detect: **D** canonicalise → **D** split → **D** normalise to a convention-free key (`org`, `pkg`)
and exact lookup against protected keys in parallel with **NN** confusability encoder → **NN** ANN
retrieval → **NN** edit-op tagger → **NN** kind head → **NN** ranker → **NN** intent head → **D**
metadata join (publisher, scope ownership, private-registry mapping) → **D** apply-policy → **D** emit.

The convention-free key is a D operator because the variants differ by punctuation the encoder
treats as small but meaningful; exact key equality is the strongest signal this kind has.

## Detection

`namespace.scope` fires when the candidate and a protected target share the same `(org, pkg)`
key, or the same `pkg` with the org dropped, under different conventions, and the tagger shows
only the separator and scope marker changing. The finding is strongest when the target is
internal or scoped and the candidate lives where a stranger can publish.

Evidence: target, both conventions, the `(org, pkg)` key, which registry each side resolves to,
scope ownership, whether the candidate's publisher overlaps the target's, and the co-occurring
scoped dependencies that made it suspicious.

## Evaluation

- **Recall** on held-out dependency-confusion positives; the set is small, so report counts.
- **Precision on migrations:** the share of same-maintainer convention pairs not flagged.
- **Kind-head F1**, and confusion against `structure.separator` and `structure.hyphen_omit`.
- **Cut accuracy:** how often the top-ranked hyphen cut matches the real scope.
- Gold-set cases: `@acme/billing` shadowed by `acme-billing` and `billing` in a project that uses
  `@acme/*`; negatives `babel-core`, `vue-cli`, `@angular/core`.

## Limits and open questions

- Internal names are mostly invisible to us. Without the scan seeing private-registry config, the
  strongest context is missing; should `scan` read `.npmrc`, `pip.conf` and similar by default?
- Cross-registry confusion (`github:acme/tool` versus `npm:tool`) is the same shape across classes;
  is that nsc, or a separate cross-class kind?
- Convention tables change (registries add namespaces). They are data, but who owns the update?
- `_any` corpus segment and `models/class/<class>/ranker` naming as in [afx](afx.md).

## See also

- [README.md](README.md): the index, modes and kind head.
- [afx](afx.md), [cb](cb.md): the other namespace and affix kinds.
- [../networks.md](../networks.md): confusability encoder, intent head, per-registry structure.
- [../data.md](../data.md): registry sync and the variant graph.
- [../kernel.md](../kernel.md): the generate and detect DAGs.
- [../detection.md](../detection.md): scan, metadata signals and evidence.
