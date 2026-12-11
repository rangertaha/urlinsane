# tld — Wrong TLD

## Summary

- **Family:** Domain structure.
- **Mode:** Hybrid.
- **Rust kind:** `domain.suffix_swap`.
- **Intent prior:** intentional.
- **Classes:** `Domain` only.

`tld` is the one kind that replaces the public suffix wholesale. Every character-level kind keeps
the suffix byte for byte; [sld](sld.md) changes only the second label inside the same ccTLD, and
[tli](tli.md) and [fsd](fsd.md) keep the target intact and push it down a level.

## What it captures

The registrable label kept, the suffix replaced, any subdomain prefix kept:
`paypal.com` → `paypal.co`, `paypal.cm`, `paypal.net`, `paypal.de`, `paypal.co.uk`;
`www.bbc.co.uk` → `www.bbc.com`. Nothing in the brand is misspelled. Users remember brands, not
suffixes, and a reader checking the leftmost part of the name sees exactly what they expect. Some
suffixes sit one keystroke from `.com` (`.co`, `.cm`, `.om`), so a few of these are also slips.

The Go teacher (`internal/plugins/variant/tld`) swaps in every entry of the public suffix list
(ICANN section, wildcards dropped, about 6.9k entries in `datasets/domains/suffix.lst`) and drops
the identity. Every suffix gets equal weight.

## The network

**Enumerator (D).** Parses the name with the public suffix list (the kernel's canonicalisation,
punycode included) into `(prefix, core, suffix)` and re-joins the core with every other ICANN
suffix. It is exact and cheap; a network asked to emit suffixes would only invent ones that do not
exist or miss ones that do. The list is versioned data refreshed from the PSL by a collector.

**Ranker (NN).** The **Domain ranker**: one scoring head on the `Domain` confusability encoder,
shared by all five `domain.*` kinds, with the kind as an input embedding. Inputs: target embedding
`[B, d]` (d = 256), candidate embeddings `[B, K, d]`, a kind id `[B]`, per-candidate suffix
features `[B, K, f]` (f ≈ 24), `Context` `[B, d_ctx]`. Output logits `[B, K]`, softmaxed over the
enumerated set: `P(variant | target, context)`. K ≈ 6.9k here, so the head is a two-layer MLP over
cached suffix features; generation keeps the top N (default 100). Weights:
`models/class/Domain/ranker`.

Suffix features come from a per-suffix facts table in L1, joined by a D operator:

- popularity (zone size, share of top-list domains under it);
- registration cost band and whether registration is open or restricted (`.bank`, `.gov`,
  eligibility-only ccTLDs);
- country and script of the suffix, and whether it is an IDN;
- keyboard and visual distance from the target's own suffix (`.cm` from `.com`);
- observed abuse rate from threat feeds; later, from L5 online lookups.

**Context fields that matter:** target embedding (a global brand versus a local business);
language and script (they point at the audience's ccTLDs: a German audience makes `.de` the
likeliest lure). Ecosystem is `dns`; co-occurring dependencies are unused.

## Training data

- **L0 teacher:** `rust/corpus/tld/_any/domain.jsonl`. Kind-head labels and enumerator parity
  (the Rust enumerator must reproduce the teacher's set for the same PSL version). Uniform, so it
  carries no ranking signal.
- **Real positives** (`source = real`): lookalike registrations under other suffixes from
  certificate-transparency logs, zone files where available, and phishing and abuse feeds. These
  are the ranker's labels.
- **Hard negatives:** defensive registrations owned by the target (`google.de`, `bbc.com` for
  `bbc.co.uk`), identified by shared registrant, nameservers, or a redirect to the target.
- **Feedback:** once L5 online lookups exist, the lookup collector writes
  `variant ->checked_by-> lookup` records (resolves, created date, registrant, MX, certificate)
  back to L1; the next retrain uses them as labels and features. Uncertain mid-ranked suffixes are
  scheduled for lookup first (active learning, see [../orchestration.md](../orchestration.md)).
- **Splits:** by target, and by time (train on registrations before T, test after).

## In the DAG

Generate: **D** canonicalise → **D** split (PSL parse) → **D** suffix enumerate (ICANN section) →
**D** join suffix facts → **NN** Domain ranker (kind `domain.suffix_swap`) → **D** top-N → **NN**
intent head → **D** merge → **D** dedupe → **D** emit.

Detect: **D** canonicalise → **D** split → **D** exact lookup of the core against protected cores
under any suffix, in parallel with **NN** confusability encoder over the core → **NN** ANN
retrieval → **NN** edit-op tagger → **NN** kind head → **D** join suffix facts → **NN** Domain
ranker → **NN** intent head → **D** ownership and lookup join → **D** apply-policy → **D** emit.

The core-only lookup is D because the variant is defined by structure: same core, other suffix.

## Detection

`domain.suffix_swap` fires when the candidate's PSL core equals (or, with other kinds, nearly
equals) a protected core and its suffix differs. A different core as well (`paypa1.de`) adds the
character kind, multi-label. Overlap with [tli](tli.md) is real: `example.com.br` is both a swap
to `com.br` and an appended `br`; both labels fire and both go in the evidence.

Evidence: target, both suffixes, suffix facts (cost band, open or restricted, country, abuse
rate), the ranker probability, and, after L5, resolution, registration date, registrant match and
certificate issuance. In SARIF these go in `properties`.

## Evaluation

- **Recall@N** (N = 20, 100) of real lookalike registrations, on the time-split test set. Primary.
- **NDCG@100** against observed abuse counts per suffix.
- **Enumerator parity** with the teacher: set equality on test inputs for the same PSL version.
- **Kind-head F1**, and confusion against `domain.level_squat` and `domain.sld_swap`.
- **False-positive rate** on owner-held defensive registrations.
- Gold-set cases: `paypal.co`, `paypal.cm`, `bbc.com` vs `bbc.co.uk` (negative, same owner),
  `google.de` (negative).

## Limits and open questions

- Ownership is what separates a defence from an attack, and before L5 it is only an allowlist.
- The suffix facts table (prices, abuse rates) is not yet in the [../data.md](../data.md) schema;
  propose a `suffix` table, refreshed by a collector.
- Should a near-suffix that is not a real suffix (`.con`) be dropped, or kept as a typo kind?
- `_any` corpus segment and `ranker` naming as raised in [afx](afx.md).

## See also

- [README.md](README.md): the index, modes and kind head.
- [sld](sld.md), [si](si.md), [tli](tli.md), [fsd](fsd.md): the other domain structure kinds.
- [../networks.md](../networks.md): confusability encoder, intent head.
- [../data.md](../data.md): teacher corpus, the variant graph, lookups.
- [../kernel.md](../kernel.md): the generate and detect DAGs, shared canonicalisation.
- [../detection.md](../detection.md): how kind and intent become a finding.
- [../orchestration.md](../orchestration.md): collectors and the feedback loop.
