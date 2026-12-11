# fsd — Delegated Subdomain

## Summary

- **Family:** Domain structure.
- **Mode:** Hybrid.
- **Rust kind:** `domain.delegated`.
- **Intent prior:** intentional.
- **Classes:** `Domain` only.

## What it captures

The target placed under a host that hands out subdomains to anyone: `paypal.com` →
`paypal.duckdns.org`, `paypal.com.duckdns.org`, `paypal.github.io`, `paypal-login.vercel.app`
(with [cb](cb.md)-style keywords, multi-label). Providers include dynamic DNS (`duckdns.org`,
`ddns.net`), static hosting (`github.io`, `netlify.app`, `pages.dev`), and platforms
(`herokuapp.com`, `azurewebsites.net`, `blogspot.com`).

The distinction from [tld](tld.md) is **cost and trace**, not shape. A tld swap needs a
registrar, money and a WHOIS record. A delegated subdomain costs nothing, takes a minute, often
comes with an automatic TLS certificate, and leaves no registration at all. A scan that wants the
cheap attacks first asks for this kind.

Two forms catch different readers: the core alone (`paypal.duckdns.org`) for someone skimming the
leftmost label, and the whole name (`paypal.com.duckdns.org`) for someone checking that the address
contains `paypal.com`.

The Go teacher (`internal/plugins/variant/fsd`) uses the private section of the public suffix list
(about 3k entries, `datasets/domains/private.lst`), drops wildcard and exception rules, and emits
both forms per provider.

## The network

**Enumerator (D).** Every PSL private-section entry, both forms, skipping the provider the name is
already under. K ≈ 6k. The private section is maintained by the providers themselves, so it stays
current without curation; a network has nothing to add to the list.

**Ranker (NN).** The shared Domain ranker (see [tld](tld.md)) with kind `domain.delegated` and a
form flag (`core` | `whole`). Inputs: target `[B, d]`, candidates `[B, K, d]`, kind id, features
`[B, K, f]`, `Context` `[B, d_ctx]`; output `[B, K]`, top N kept (default 50). Provider facts,
held as data in L1:

- **cost and friction:** free or paid, sign-up needs only an email, a card, or identity;
- automatic TLS; custom content allowed (a static page versus a parked redirect);
- **namespace shape:** on `github.io` the label is a GitHub username, so availability is a
  `Username`-class question; on `duckdns.org` it is first come, first served;
- provider abuse rate from phishing feeds, and takedown latency where known;
- later, from L5: whether the label is already taken, and by whom.

**Context fields that matter:** target embedding (a developer brand is likelier to be imitated on
`github.io` or `pages.dev`, a bank on free web and dynamic DNS hosts); language and script (regional
providers). Ecosystem is `dns`.

## Training data

- **L0 teacher:** `rust/corpus/fsd/_any/domain.jsonl`. Kind-head labels and enumerator parity.
  Uniform over providers.
- **Real positives** (`source = real`): phishing and malware hosts under private-section suffixes
  that carry a protected name, from public feeds. Plentiful compared with the registered kinds,
  because these hosts are cheap.
- **Hard negatives:** the target's own pages on shared hosts (a brand's docs on `readthedocs.io`,
  status page on a status host, its GitHub Pages site), identified by links from the target's
  own site or verified org ownership on the platform.
- **Feedback:** L5 lookups via the lookup collector; provider-level abuse counts are refreshed on
  each retrain.
- **Splits:** by target and by time.

## In the DAG

Generate: **D** canonicalise → **D** split (PSL parse) → **D** provider enumerate (both forms) →
**D** join provider facts → **NN** Domain ranker (kind `domain.delegated`) → **D** top-N → **NN**
intent head → **D** merge → **D** dedupe → **D** emit.

Detect: **D** canonicalise → **D** split with the PSL **private** rules on (the provider becomes
the suffix) → **D** label-sequence lookup (labels left of the provider equal a protected core or
registrable name) in parallel with **NN** confusability encoder over those labels → **NN** ANN
retrieval → **NN** edit-op tagger → **NN** kind head → **NN** Domain ranker → **NN** intent head →
**D** ownership and lookup join → **D** apply-policy → **D** emit.

Parsing with the private section on is the step that makes this kind visible: under ICANN rules
alone, `paypal.duckdns.org` is a subdomain of `duckdns.org` and looks like [si](si.md).

## Detection

`domain.delegated` fires when the candidate's suffix under private rules is a provider and the
labels in front of it carry a protected name, as core or whole. Lookalike labels add the character
or combo kind. Evidence: target, provider, form, provider facts (free, TLS, namespace shape, abuse
rate), the ranker probability, and after L5 the label's owner and first-seen time. Remediation
differs from a registered domain: it is an abuse report to the provider, so the provider goes in the
evidence prominently.

## Evaluation

- **Recall@N** (N = 10, 50) of real delegated phishing hosts, time-split. Primary.
- **Precision on owner pages** on shared hosts.
- **Kind-head F1**, and confusion against `domain.level_squat` and `domain.subdomain_insert`.
- Gold-set cases: `paypal.duckdns.org`, `paypal.com.duckdns.org`, `paypal-login.vercel.app`
  (with combo); negative: the target's own GitHub Pages site.

## Limits and open questions

- Wildcard private entries (`*.compute.amazonaws.com`) are dropped by the teacher; cloud hosts that
  hand out generated names cannot carry a chosen label, but some allow aliases. Model them?
- Provider facts (cost, friction, takedown speed) are curated by hand today; which can a collector
  measure?
- On `github.io` and similar, fsd and the `Username` class overlap: share the label check with
  that class's model.
- `_any` corpus segment and `ranker` naming as raised in [afx](afx.md).

## See also

- [README.md](README.md): the index, modes and kind head.
- [tld](tld.md), [sld](sld.md), [si](si.md), [tli](tli.md): the other domain structure kinds.
- [../networks.md](../networks.md): confusability encoder, intent head.
- [../data.md](../data.md): teacher corpus, the variant graph, lookups.
- [../kernel.md](../kernel.md): the generate and detect DAGs, shared canonicalisation.
- [../detection.md](../detection.md): how kind and intent become a finding.
- [../orchestration.md](../orchestration.md): collectors and the feedback loop.
