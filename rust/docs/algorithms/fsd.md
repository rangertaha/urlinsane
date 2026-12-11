# fsd — Delegated Subdomain

## Summary

- **Family:** Domain structure.
- **Mode:** Constrained.
- **Rust kind:** `domain.delegated`.
- **Intent prior:** intentional.
- **Classes:** `Domain` only.
- **Networks:** the `Domain` trunk's parse heads build the name tree (PSL private rules on); the
  `Domain` **editor** grafts the target under a provider at the structure level and decodes the
  provider through the trie `models/class/Domain/vocab/domain.delegated` (the PSL private section).
  Both directions.

## What it captures

The target placed under a host that hands out subdomains to anyone: `paypal.com` →
`paypal.duckdns.org`, `paypal.com.duckdns.org`, `paypal.github.io`, `paypal-login.vercel.app`
(with [cb](cb.md), multi-label). Providers include dynamic DNS (`duckdns.org`, `ddns.net`), static
hosting (`github.io`, `netlify.app`, `pages.dev`), and platforms (`herokuapp.com`,
`azurewebsites.net`, `blogspot.com`).

The distinction from [tld](tld.md) is **cost and trace**, not shape. A tld swap needs a registrar,
money and a WHOIS record. A delegated subdomain costs nothing, takes a minute, often comes with an
automatic TLS certificate, and leaves no registration at all.

`fsd` builds a new host name. `identity.mirror` ([coverage.md](../coverage.md#new-levels-identity-and-generative))
keeps the name and changes where it is served from (an image or package on another host).

Two forms catch different readers: the core alone (`paypal.duckdns.org`) for someone skimming the
leftmost label, and the whole name (`paypal.com.duckdns.org`) for someone checking that the address
contains `paypal.com`.

The Go teacher (`internal/plugins/variant/fsd`) uses the private section of the public suffix list
(about 3k entries, `datasets/domains/private.lst`), drops wildcard and exception rules, and emits
both forms per provider, skipping the provider the name is already under.

## Walkthrough

**Go test case.** From `internal/plugins/variant/fsd/fsd_test.go`:

```go
// the name re-hosted under a provider that delegates subdomains.
func TestGeneratesKnownVariants(t *testing.T) {
	got := fsd.Spec([]string{"github.io"}).Gen("example.com")
	want := []string{"example.github.io", "example.com.github.io"}
```

A subset check (`varianttest.Missing`); with one inline provider (no fixture) Go emits exactly the
two forms. The other tests are rules Rust keeps: never the input, no duplicates, nothing for an empty
name.

**Parse.** The test input and a realistic squat, parsed with private rules on:

```
example.com                     paypal.com.duckdns.org
HOST                            HOST
└─ REGISTRABLE                  ├─ target subtree
   ├─ LABEL                     │  ├─ CORE  paypal
   │  └─ CORE  example          │  └─ label  com
   └─ SUFFIX                    └─ SUFFIX  duckdns.org   (provider, private section)
      └─ TLD  com
```

**Typo direction.** The structure level grafts the target under a provider and picks the form
(`core` | `whole`); the leaf level decodes the provider through the private-section trie. With the
one-entry test trie the Go `want` outputs are the only outputs and both are training targets. For
`paypal.com` (illustrative log-probs):

```
paypal.com.duckdns.org    −1.3   whole form, free dynamic DNS
paypal-login.vercel.app   −1.6   core form + KEYWORD insert
paypal.github.io          −2.1   core form; label is a GitHub username
paypal.blogspot.com       −2.9
paypal.s3-website-eu-west-1.amazonaws.com   −3.4   S3 bucket names are first come
```

**Correction direction.** `example.github.io` → `<domain.delegated> example.com`: the structure level
lifts the target out from under the provider, and the suffix is decoded through the protected-name
trie. For the squat, `paypal.com.duckdns.org` → `<domain.delegated> paypal.com`.

**Detect** (illustrative):

```
candidate   paypal.com.duckdns.org
target      paypal.com            kind domain.delegated   form whole
tree diff   graft REGISTRABLE "paypal.com" under SUFFIX "duckdns.org" (private)
log-probs   correct −0.2   forward −1.3
intent      0.93 (free provider, automatic TLS; report to provider, not registrar)
```

## The network

**Parse.** With the PSL **private** rules on, the provider is the `SUFFIX`. Under ICANN rules alone
`paypal.duckdns.org` is a subdomain of `duckdns.org` and looks like [si](si.md). In the
[name tree](../tokenizer.md#the-name-tree) this kind re-roots the host: the target's `CORE` (core
form) or whole tree (whole form) is grafted under the provider.

**Structure level.** The `Domain` editor proposes the **graft** and the form. It can combine it with a
`KEYWORD` insert or a `CORE` leaf edit in the same template. In the correction direction it lifts the
target back out.

**Leaf level.** Typo direction, `P(variant | name, domain.delegated, context)`: the editor copies the
target part and decodes the provider through the private-section trie. It learns which providers fit
which target: a developer brand on `github.io` or `pages.dev`, a bank on free web and dynamic DNS
hosts, regional providers for regional audiences. Correction direction: kind token first, then the
intended name through the protected-name trie.

**Vocabulary.** The PSL private section (maintained by the providers, so current without curation),
wildcards and exceptions dropped, frozen into the bundle. Not every entry lets a stranger choose a
label (`githubusercontent.com`); provider facts mark which do, and the network learns to rank the
rest low. `exhaustive` walks every provider in both
forms (≈6k) with network scores.
The trie is a query over the [lexicon](../lexicon.md) (`SUFFIX where fact.section = 'private'`), and its
result hash is frozen into the bundle. Each generated variant is also checked against the lexicon's
existence roles (`DOMAIN`) and marked `registered` or `unregistered`; a correction to a name that
does not exist is discarded.

**Context.** Target embedding, language and script. **Provider facts** are lexicon facts joined into
`Context`
per trie entry: cost and friction (free, email-only, card, identity), automatic TLS, custom content
allowed, namespace shape (on `github.io` the label is a GitHub username, a `Username`-class
question; on `duckdns.org` it is first come), abuse rate and takedown latency; later (L5) whether the
label is taken, and by whom.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `SUFFIX` (private section) and `CORE`.
- **Slot:** Constrained: `SUFFIX where fact.section = 'private'` (delegating providers such as `github.io` or `duckdns.org`).
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Whether the provider hands out names for free and without verification, and its abuse rate.
- **Adds back:** Taken provider subdomains as `DOMAIN` entries with an abuse fact; new providers as `SUFFIX` entries.

## Training data

- **L0 teacher.** `rust/corpus/fsd/_any/domain.jsonl`. Typo, correction (flipped) and structure
  pairs. Uniform over providers, low weight.
- **Whole-host rows.** `--whole-host` rows (`"scope": "host"`) graft hosts that carry a subdomain
  (`login.paypal.com.duckdns.org`).
- **Real positives** (`source = real`): phishing and malware hosts under private-section suffixes
  that carry a protected name. Plentiful compared with the registered kinds, because they are cheap.
- **Negatives.** The target's own pages on shared hosts (docs on `readthedocs.io`, a status page,
  its GitHub Pages site), identified by links from the target's site or verified org ownership.
- **Feedback.** L5 lookups; provider abuse counts refresh on each retrain.
- **Splits.** By target and by time.

## In the DAG

Generate: canonicalise (**D**) → PSL split (**D**) → parse heads (**NN**) → editor, structure level:
graft under a provider (**NN**) → join provider facts (**D**) → editor, leaf level, provider through
the private-section trie (**NN**) → reassemble, registry-identity filter, dedupe (**D**) → intent
head (**NN**) → emit (**D**).

Detect: canonicalise (**D**) → PSL split with private rules on (**D**) → parse heads (**NN**) →
editor correction beam over the protected-name trie (**NN**) → backstop: ANN retrieval over the
labels left of the provider (**NN**) and PSL private parse plus label sequence (**D**) → editor
forward check (**NN**) → tree diff, provider facts, ownership and lookup join (**D**) → intent head
(**NN**) → merge, score, apply-policy, emit (**D**).

## Detection

The correction beam returns `(target, kind, log-prob)`. The backstop parses with the **PSL private**
rules and checks whether the labels left of the provider equal a protected core or registrable name
(**label sequence**). Lookalike labels add the character or combo kind token.

Evidence: target, provider, form, provider facts (free, TLS, namespace shape, abuse rate), the tree
diff, correction and forward log-probs, and after L5 the label's owner and first-seen time.
Remediation is an abuse report to the provider, not a registrar complaint, so the provider goes in
the evidence prominently. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (a brand grafted under `github.io`, structure level).

## Evaluation

- **Typo hit-rate@N** (N = 10, 50) of real delegated phishing hosts, time-split. Primary.
- **Correction top-1** with kind `domain.delegated`, and confusion against `domain.level_squat` and
  `domain.subdomain_insert`.
- **Oracle coverage:** the top N covers the providers of known phishing hosts; `exhaustive` equals
  the teacher's set for the same PSL version (a test).
- **Teacher rules as tests:** never the input, never the current provider, no duplicates.
- **Precision on owner pages** on shared hosts.
- Gold-set cases: `paypal.duckdns.org`, `paypal.com.duckdns.org`, `paypal-login.vercel.app` (with
  combo); negative: the target's own GitHub Pages site.

## Limits and open questions

- Wildcard private entries (`*.compute.amazonaws.com`) are dropped; cloud hosts that hand out
  generated names cannot carry a chosen label, but some allow aliases. Model them?
- Provider facts (cost, friction, takedown speed) are curated by hand today; which can a collector
  measure?
- On `github.io` and similar, fsd and the `Username` class overlap: share the label check with that
  class's editor.

## See also

- [README.md](README.md): the two directions, decoding modes and families.
- [tld](tld.md), [sld](sld.md), [si](si.md), [tli](tli.md): the other domain structure kinds.
- [../tokenizer.md](../tokenizer.md): the name tree, grafting, structure permutations.
- [../lexicon.md](../lexicon.md): the tag database the tries and facts are queries over.
- [../networks.md](../networks.md): the trunk and its heads, the editor, trie decoding.
- [../data.md](../data.md): teacher corpus, whole-host mode, lookups.
- [../kernel.md](../kernel.md): the generate and detect DAGs, shared canonicalisation.
- [../detection.md](../detection.md): correct-then-match and findings.
- [../orchestration.md](../orchestration.md): collectors and the feedback loop.
