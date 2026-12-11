# si — Subdomain Insertion

## Summary

- **Family:** Domain structure.
- **Mode:** Hybrid.
- **Rust kind:** `domain.subdomain_insert`.
- **Intent prior:** intentional.
- **Classes:** `Domain` only.

## What it captures

A subdomain label placed in front of the registrable name, replacing any existing prefix:
`paypal.com` → `login.paypal.com`, `secure.paypal.com`, `mail.paypal.com`; `www.bank.example` →
`online.bank.example`. The suffix is kept.

On its own, the variant is a name the target itself owns. Its weight comes from two places:

- **as a building block.** Phishing hosts put a credible label in front of a lookalike:
  `login.paypa1.com`, `secure.paypal-help.com`. The label choice is deliberate, which is why the
  prior is intentional. The kind head names the label, and the character or combo kind names the
  lookalike;
- **as a takeover surface.** A label the target once pointed at a cloud resource and released
  (`status.example.com` CNAME to a deleted bucket) can be claimed by a stranger.

The Go teacher (`internal/plugins/variant/si`) prepends each label from a 5,000-entry common
subdomain list (`datasets/domains/prefix.lst`, from SecLists) to the registrable name.

## The network

**Enumerator (D).** The label list, versioned as data, crossed with the PSL-parsed registrable
name. One label per variant; multi-label prefixes (`secure.login.`) are out of scope. The list is
closed; a network that generated labels would mostly reproduce `www` and `mail` with extra noise.

**Ranker (NN).** The shared Domain ranker (see [tld](tld.md)) with kind
`domain.subdomain_insert`. Inputs: target `[B, d]`, candidates `[B, K, d]` (K ≈ 5k), kind id,
features `[B, K, f]`, `Context` `[B, d_ctx]`; output `[B, K]`, top N kept (default 50). It learns
`P(label | target, context)`:

- a learned label embedding `[L, d_l]` (d_l = 64) dotted with the target embedding, so a bank
  ranks `login`, `secure`, `online`, `ib` high and a SaaS product ranks `app`, `api`, `status`,
  `docs`;
- the label's category (auth, mail, infrastructure, marketing), as data;
- how often the label appears in phishing feeds;
- later, whether the target actually has that subdomain (CT logs and DNS via L5), and whether it
  points at a releasable resource.

**Context fields that matter:** target embedding (sector), language and script (localised labels
such as `konto`, `connexion`). Ecosystem is `dns`.

## Training data

- **L0 teacher:** `rust/corpus/si/_any/domain.jsonl`. Kind-head labels and enumerator parity.
  Uniform over labels.
- **Real positives** (`source = real`): phishing URLs whose host is `<label>.<lookalike>`; the label
  is the ranker's target, the lookalike is explained by other kinds. Also subdomain-takeover
  reports, for the takeover feature.
- **Label prevalence:** labels observed on real targets in CT logs give the base rate per sector;
  a rare label on a phishing host is more telling than `www`.
- **Negatives:** the target's own live subdomains, which are not findings.
- **Splits:** by target and by time.

## In the DAG

Generate: **D** canonicalise → **D** split (PSL parse, drop existing prefix) → **D** label
enumerate → **NN** Domain ranker (kind `domain.subdomain_insert`) → **D** top-N → **NN** intent
head → **D** merge → **D** dedupe → **D** emit.

Detect: **D** canonicalise → **D** split into `(prefix, core, suffix)` → **D** label lookup
(prefix in the label list) → the core goes through the usual retrieval: **NN** confusability
encoder → **NN** ANN retrieval → **NN** edit-op tagger → **NN** kind head → **NN** Domain ranker →
**NN** intent head → **D** ownership and lookup join → **D** apply-policy → **D** emit.

Splitting the prefix off before retrieval is the D step that matters: the label would otherwise
dominate a whole-string embedding and hide the lookalike core.

## Detection

`domain.subdomain_insert` fires when the candidate has a prefix label and its registrable name
matches or nearly matches a protected one. Two outcomes:

- registrable name **equals** the target's: not a typosquat. Policy routes it to a takeover check
  (L5 lookup: dangling CNAME, unclaimed provider resource) and flags only if that check fails;
- registrable name is a **lookalike**: multi-label finding, this kind plus the kinds that explain
  the core. The label raises intent.

Evidence: target, inserted label, label category, ranker probability, the other kinds on the core,
and, after L5, resolution and CNAME target.

## Evaluation

- **Recall@N** (N = 10, 50) of the labels used on real phishing hosts, per sector.
- **Kind-head F1**, and confusion against `structure.dot_insert` (`pay.pal.com`) and
  `namespace.combo` (`login-paypal.com`).
- **Takeover precision:** share of flagged owned subdomains that are genuinely dangling.
- Gold-set cases: `login.paypa1.com` (si + homoglyph), `secure.paypal-help.com` (si + combo);
  negative `www.paypal.com`.

## Limits and open questions

- The label list from SecLists reflects what exists, not what phishers use. Should the vocabulary
  grow from phishing feeds the way afx and cb grow from registries?
- Takeover detection needs live DNS and provider checks; it is an L5 feature, not offline.
- Should multi-label prefixes (`secure.login.`) be a separate kind or a repeat of this one?
- `_any` corpus segment and `ranker` naming as raised in [afx](afx.md).

## See also

- [README.md](README.md): the index, modes and kind head.
- [tld](tld.md), [sld](sld.md), [tli](tli.md), [fsd](fsd.md): the other domain structure kinds.
- [../networks.md](../networks.md): confusability encoder, intent head.
- [../data.md](../data.md): teacher corpus, the variant graph, lookups.
- [../kernel.md](../kernel.md): the generate and detect DAGs.
- [../detection.md](../detection.md): how kind and intent become a finding.
