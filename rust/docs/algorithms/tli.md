# tli — TLD Insertion

## Summary

- **Family:** Domain structure.
- **Mode:** Hybrid.
- **Rust kind:** `domain.level_squat`.
- **Intent prior:** intentional.
- **Classes:** `Domain` only.

## What it captures

Levelsquatting: the whole target, suffix included, becomes the leading labels of a name under
another suffix. `example.com` → `example.com.br`, `example.com.de`, `paypal.com.co`. Nothing is
misspelled or substituted, so there is no character edit to catch. The name the reader checks for
is present in full, spelled correctly, and it defeats the check most people make: "does the address
contain the name I expect". A truncating address bar, common on phones, shows the leftmost part
first.

It differs from [si](si.md), where a label goes in front of a name the target still owns. Here the
target owns nothing.

The PSL parse of the result splits the shape in two, and that difference matters:

- `example.com.br`: `com.br` is itself a public suffix, so this is a direct registration of
  `example` under `com.br`. One registration per target.
- `example.com.de`: `com.de` is not a suffix, so the registrable name is `com.de` and `example` is a
  subdomain of it. Whoever holds `com.de` can mint `paypal.com.de`, `bank.com.de` and every other
  target at no extra cost.

The Go teacher (`internal/plugins/variant/tli`) appends every ICANN suffix to the whole name,
skipping its own (`example.com.com` is a repetition).

## The network

**Enumerator (D).** Appends each ICANN suffix (about 6.9k) to the canonicalised name and re-parses
the result with the PSL to record its registrable name and depth. Exact and complete.

**Ranker (NN).** The shared Domain ranker (see [tld](tld.md)) with kind `domain.level_squat`.
Inputs: target `[B, d]`, candidates `[B, K, d]`, kind id, features `[B, K, f]`, `Context`
`[B, d_ctx]`; output `[B, K]`, top N kept (default 100). Features beyond the shared suffix facts:

- **registrable-at:** direct registration (`com.br` case) or a subdomain of a host name
  (`com.de` case);
- whether the host name (`com.de`) is already registered, and how many targets it already hosts
  (from CT logs, later L5): a known level-squat host is a strong prior;
- whether `<target-suffix>.<new-suffix>` reads naturally (`.com.au`, `.com.br` are real second
  levels; `.com.ru` is not, but looks it);
- suffix popularity and abuse rate.

**Context fields that matter:** target embedding, language and script (the audience's country).
Ecosystem is `dns`.

## Training data

- **L0 teacher:** `rust/corpus/tli/_any/domain.jsonl`. Kind-head labels and enumerator parity.
  Uniform.
- **Real positives** (`source = real`): hosts in CT logs and phishing feeds whose leftmost labels
  contain a protected registrable name followed by another suffix. Level-squat hosts are clustered
  (one host, many targets), so positives are weighted per host to stop a single host dominating.
- **Hard negatives:** legitimate country sites that happen to have this shape and are owned by the
  target (`example.com.br` held by Example's Brazilian subsidiary), found by registrant or
  redirect.
- **Feedback:** L5 lookups through the lookup collector; level-squat host registrations are a
  valuable signal to collect proactively.
- **Splits:** by target and by time; also by host, so one host's targets do not span splits.

## In the DAG

Generate: **D** canonicalise → **D** split (PSL parse) → **D** suffix append and re-parse → **D**
join suffix and host facts → **NN** Domain ranker (kind `domain.level_squat`) → **D** top-N →
**NN** intent head → **D** merge → **D** dedupe → **D** emit.

Detect: **D** canonicalise → **D** split into labels → **D** label-sequence lookup (any leading
label run equal to a protected registrable name, followed by at least one more label) in parallel
with **NN** confusability encoder → **NN** ANN retrieval → **NN** edit-op tagger → **NN** kind head
→ **NN** Domain ranker → **NN** intent head → **D** ownership and lookup join → **D** apply-policy
→ **D** emit.

The label-sequence lookup is D and runs first because a whole-string embedding sees
`paypal.com.de` as a long string with a foreign tail and understates the match. Exact label
alignment is the signal.

## Detection

`domain.level_squat` fires when the candidate's leading labels are a protected registrable name,
suffix included, and more labels follow. If the result is also a valid suffix swap
(`example.com.br`, suffix `com.br`), `domain.suffix_swap` fires too; both go in the evidence. A
lookalike inside the leading labels (`paypa1.com.de`) adds the character kind.

Evidence: target, appended suffix, registrable-at (direct or hosted), the host name and how many
other protected targets it hosts, the ranker probability and, after L5, resolution, host registrant
and certificate.

## Evaluation

- **Recall@N** (N = 20, 100) of real level-squat hosts, on the time and host split.
- **Host clustering:** share of known level-squat hosts that rank in the top N for every target
  they impersonate.
- **Kind-head F1**, and confusion against `domain.suffix_swap` and `domain.delegated`.
- Gold-set cases: `paypal.com.de` (hosted), `paypal.com.co` (direct), `paypa1.com.de`
  (with homoglyph); negative: a target-owned `example.com.br`.

## Limits and open questions

- The two shapes may deserve two kinds: direct registration and hosted subdomain carry different
  costs and remediations (registrar complaint versus host takedown).
- `tli` and `tld` share outputs wherever `<suffix>.<cc>` is a PSL entry; multi-label works, but
  should the generate path dedupe to one kind?
- Appending private-section suffixes is [fsd](fsd.md); the boundary is the PSL section.
- `_any` corpus segment and `ranker` naming as raised in [afx](afx.md).

## See also

- [README.md](README.md): the index, modes and kind head.
- [tld](tld.md), [sld](sld.md), [si](si.md), [fsd](fsd.md): the other domain structure kinds.
- [../networks.md](../networks.md): confusability encoder, intent head.
- [../data.md](../data.md): teacher corpus, the variant graph, lookups.
- [../kernel.md](../kernel.md): the generate and detect DAGs.
- [../detection.md](../detection.md): how kind and intent become a finding.
