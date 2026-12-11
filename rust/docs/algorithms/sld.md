# sld — Wrong Second-Level Domain

## Summary

- **Family:** Domain structure.
- **Mode:** Hybrid.
- **Rust kind:** `domain.sld_swap`.
- **Intent prior:** intentional.
- **Classes:** `Domain` only, and only names whose public suffix has two labels.

## What it captures

Under a ccTLD that delegates a second level, the registrable name sits one label deeper:
`bbc.co.uk`, not `bbc.uk`. Those second-level labels are a small, semantically loaded set: `co`,
`org`, `me`, `ltd`, `net`, `ac`, `gov`, `nhs`, `sch` under `uk`; `com`, `net`, `org`, `edu`, `gov`,
`asn`, `id` under `au`; `co`, `ne`, `or`, `ac`, `go` under `jp`. The kind swaps one for a sibling
under the **same** ccTLD: `bbc.co.uk` → `bbc.org.uk`, `bbc.me.uk`; `nab.com.au` → `nab.net.au`;
`ox.ac.uk` → `ox.co.uk`, `ox.org.uk`.

It keeps the country and changes the category. A reader checking "is this the UK site?" sees
`.uk` and the brand and stops there. [tld](tld.md) cannot produce these: it replaces the whole
suffix, so `example.co.uk` becomes `example.com` or `example.de`, a different country.

The Go teacher (`internal/plugins/variant/sld`) indexes the two-label PSL entries by their final
label and swaps in every sibling. Names with a one-label suffix produce nothing; inventing a
second level for `example.com` is [tli](tli.md)'s job.

## The network

**Enumerator (D).** From the PSL ICANN section, a map `ccTLD → [two-label suffixes]`, built once
per PSL version. For a name whose suffix is `x.cc`, it emits the core under every `y.cc`, y ≠ x.
Sibling sets are small (a handful to a few dozen). Enumeration is exact and complete; there is
nothing to learn about which siblings exist.

**Ranker (NN).** The shared Domain ranker (see [tld](tld.md)) with kind `domain.sld_swap`.
Inputs: target `[B, d]`, candidates `[B, K, d]` (K ≤ 64), kind id, features `[B, K, f]`,
`Context` `[B, d_ctx]`; output `[B, K]` softmaxed: `P(variant | target, context)`. What carries
signal here is **category semantics**:

- the source and destination categories as learned embeddings, so the ranker learns the
  transition matrix per ccTLD (`ac.uk` → `co.uk` and `org.uk` likely; `co.uk` → `gov.uk` unlikely);
- eligibility: restricted categories (`gov`, `ac`, `nhs`, `police`, `edu.au`) need proof of
  status, so a stranger cannot register there; open ones (`co`, `org`, `me`, `net`) are cheap;
- the target's own category, read from its suffix, and its embedding (a university, a charity,
  a company);
- sibling popularity and observed abuse from feeds, later L5 lookups.

**Context fields that matter:** target embedding (what kind of organisation it is); language and
script (weakly, since the country is fixed by the target). Ecosystem is `dns`.

## Training data

- **L0 teacher:** `rust/corpus/sld/_any/domain.jsonl`. Kind-head labels and enumerator parity.
  Uniform over siblings.
- **Real positives** (`source = real`): lookalikes under sibling second levels from CT logs and
  phishing feeds. Scarcer than for tld; the per-ccTLD transition embeddings share strength across
  ccTLDs with similar category sets.
- **Hard negatives:** the same organisation holding several siblings (a company on both `co.uk`
  and `org.uk`), and unrelated organisations that happen to share a label across categories
  (`abc.co.uk` and `abc.org.uk` owned by different, legitimate parties).
- **Feedback:** L5 lookups via the lookup collector, as in [tld](tld.md).
- **Splits:** by target and by time.

## In the DAG

Generate: **D** canonicalise → **D** split (PSL parse) → **D** guard (suffix has two labels) →
**D** sibling enumerate → **D** join suffix facts → **NN** Domain ranker (kind `domain.sld_swap`)
→ **NN** intent head → **D** merge → **D** dedupe → **D** emit.

Detect: **D** canonicalise → **D** split → **D** sibling lookup (same core, same ccTLD, different
second label, against protected names) in parallel with **NN** confusability encoder → **NN** ANN
retrieval → **NN** edit-op tagger → **NN** kind head → **NN** Domain ranker → **NN** intent head →
**D** ownership and lookup join → **D** apply-policy → **D** emit.

## Detection

`domain.sld_swap` fires when the candidate and a protected name share core and ccTLD and differ
only in the second label. A candidate under the bare ccTLD (`bbc.uk` for `bbc.co.uk`) is a
[tld](tld.md) swap, not this kind. Evidence: target, both second-level labels and their
categories, eligibility (open or restricted), the ranker probability and, after L5, registrant
match and resolution. A match into a restricted category raises a separate flag: it should not be
registrable, so it suggests a lookalike hosted elsewhere or a compromise.

## Evaluation

- **Recall@k** (k = 3, 10) of real sibling lookalikes; counts, since the set is small.
- **Transition calibration:** reliability of the predicted category transitions per ccTLD.
- **Enumerator parity** with the teacher for the same PSL version.
- **Kind-head F1**, and confusion against `domain.suffix_swap`.
- Gold-set cases: `bbc.org.uk` for `bbc.co.uk`, `ox.co.uk` for `ox.ac.uk`, `nab.net.au` for
  `nab.com.au`; negatives where one organisation holds both siblings.

## Limits and open questions

- Category semantics are not in the PSL. The category label for each second level (commercial,
  academic, government, personal) must be curated data; who maintains it?
- Some ccTLDs have dozens of geographic second levels (`.jp` prefectures, `.br` cities) that are
  not categories at all. Treat them as one "geographic" category?
- `_any` corpus segment and `ranker` naming as raised in [afx](afx.md).

## See also

- [README.md](README.md): the index, modes and kind head.
- [tld](tld.md), [si](si.md), [tli](tli.md), [fsd](fsd.md): the other domain structure kinds.
- [../networks.md](../networks.md): confusability encoder, intent head.
- [../data.md](../data.md): teacher corpus, the variant graph, lookups.
- [../kernel.md](../kernel.md): the generate and detect DAGs.
- [../detection.md](../detection.md): how kind and intent become a finding.
