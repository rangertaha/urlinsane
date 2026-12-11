# si — Subdomain Insertion

## Summary

- **Family:** Domain structure.
- **Mode:** Constrained.
- **Rust kind:** `domain.subdomain_insert`.
- **Intent prior:** intentional.
- **Classes:** `Domain` only.
- **Networks:** the `Domain` trunk's parse heads build the name tree; the `Domain` **editor** inserts
  a `SUBDOMAIN` role at the structure level and decodes the label through the trie
  `models/class/Domain/vocab/domain.subdomain_insert` (the subdomain label list). Both directions.

## What it captures

A subdomain label placed in front of the registrable name, replacing any existing prefix:
`paypal.com` → `login.paypal.com`, `secure.paypal.com`, `mail.paypal.com`; `www.bank.example` →
`online.bank.example`. The suffix is kept.

On its own, the variant is a name the target itself owns. Its weight comes from two places:

- **as a building block.** Phishing hosts put a credible label in front of a lookalike:
  `login.paypa1.com`, `secure.paypal-help.com`. The label choice is deliberate, which is why the
  prior is intentional. Correction names the label with this kind, and the character or combo kind
  names the lookalike;
- **as a takeover surface.** A label the target once pointed at a cloud resource and released
  (`status.example.com` CNAME to a deleted bucket) can be claimed by a stranger.

The Go teacher (`internal/plugins/variant/si`) prepends each label from a 5,000-entry common
subdomain list (`datasets.SUBDOMAINS` in `datasets/subdomains.go`, SecLists' top-5000; the same
labels are in `datasets/domains/prefix.lst`) to the registrable name.

## Walkthrough

**Go test case.** From `internal/plugins/variant/si/si_test.go`:

```go
// a common subdomain label prepended.
func TestGeneratesKnownVariants(t *testing.T) {
	got := si.Spec([]string{"www", "mail"}).Gen("example.com")
	want := []string{"www.example.com", "mail.example.com"}
```

A subset check (`varianttest.Missing`); with this inline label list (no fixture) Go emits exactly
these two. The other tests are rules Rust keeps: never the input (so `www.example.com` must not
yield itself), no duplicates, nothing for an empty name.

**Parse.** The test input and a realistic phishing host:

```
example.com                     login.paypa1.com
HOST                            HOST
└─ REGISTRABLE                  ├─ SUBDOMAIN  login
   ├─ LABEL                     └─ REGISTRABLE
   │  └─ CORE  example             ├─ LABEL
   └─ SUFFIX                       │  └─ CORE  paypa1
      └─ TLD  com                  └─ SUFFIX
                                      └─ TLD  com
```

**Typo direction.** The structure level inserts a `SUBDOMAIN` leaf over `REGISTRABLE`; the leaf level
decodes the label through the label trie. With the test's two-entry trie the Go `want` outputs are
the only outputs and both are training targets. For `paypal.com` (illustrative log-probs), where the
same template also carries a leaf edit in `CORE`:

```
login.paypal.com    −1.1   label only (the target's own namespace)
secure.paypal.com   −1.4
login.paypa1.com    −2.3   + l → 1 in CORE, routed to the visual expert
www.paypal.com      −3.0   (common, but rarely a lure)
```

**Correction direction.** `mail.example.com` → `<domain.subdomain_insert> example.com`: the structure
level deletes the `SUBDOMAIN` leaf. For the phishing host, `login.paypa1.com` →
`<domain.subdomain_insert> <visual.homoglyph> paypal.com` through the protected-name trie.

**Detect** (illustrative):

```
candidate   login.paypa1.com
target      paypal.com            kinds domain.subdomain_insert, visual.homoglyph
tree diff   insert SUBDOMAIN "login" over REGISTRABLE; edit leaf CORE "paypal": l → 1 at 5
log-probs   correct −0.6   forward −2.3
intent      0.97 (auth label on a homoglyph core; registered last week)
```

## The network

**Parse.** The PSL split gives `SUBDOMAIN`, `CORE` and `SUFFIX`. In the
[name tree](../tokenizer.md#the-name-tree) this kind places the target's `REGISTRABLE` under a new
`HOST` with a `SUBDOMAIN` leaf, replacing any existing one.

**Structure level.** The `Domain` editor proposes **inserting a `SUBDOMAIN` role** (or substituting
the existing one). Combined with a leaf edit or keyword in `CORE` from the same template, it yields
the phishing shape directly. In the correction direction it deletes the `SUBDOMAIN` leaf.

**Leaf level.** Typo direction, `P(variant | name, domain.subdomain_insert, context)`: the editor
decodes the label through the label trie and copies the registrable name. It learns which labels fit
which target: a bank gets `login`, `secure`, `online`, `ib`; a SaaS product `app`, `api`, `status`;
localised labels such as `konto`, `connexion` follow the audience's language. Correction direction:
kind tokens first, then the intended name through the protected-name trie.

**Vocabulary.** The SecLists label list as a seed, grown with labels observed on phishing hosts and
in CT logs, versioned and frozen into the bundle. One label per variant. `exhaustive` walks all ≈5k
labels with network scores.
The trie is a query over the [lexicon](../lexicon.md) (`SUBDOMAIN where class = 'Domain'`), and its
result hash is frozen into the bundle. Each generated variant is also checked against the lexicon's
existence roles (`DOMAIN`) and marked `registered` or `unregistered`; a correction to a name that
does not exist is discarded.

**Context.** Target embedding (sector), language and script. **Label facts** are data joined into
`Context` per trie entry: category (auth, mail, infrastructure, marketing), frequency on phishing
hosts, base rate per sector in CT logs; later (L5) whether the target has that subdomain and whether
it points at a releasable resource.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `SUBDOMAIN`, `CORE`, `SUFFIX`.
- **Slot:** Constrained: `SUBDOMAIN where class = 'Domain'`, ranked by frequency in CT logs.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Whether the registrable name belongs to the target (a takeover check) or to a lookalike.
- **Adds back:** New labels seen on lookalike hosts, as `SUBDOMAIN` entries.

## Training data

- **L0 teacher.** `rust/corpus/si/_any/domain.jsonl`. Typo, correction (flipped) and structure pairs.
  Uniform over labels, low weight.
- **Whole-host rows.** `--whole-host` rows (`"scope": "host"`) vary hosts that already carry a
  subdomain (`www.example.com` → `login.example.com`), so substitution has data.
- **Real positives** (`source = real`): phishing URLs whose host is `<label>.<lookalike>`; the label
  trains this kind, the lookalike the others. Also subdomain-takeover reports.
- **Negatives.** The target's own live subdomains, which are not findings.
- **Splits.** By target and by time.

## In the DAG

Generate: canonicalise (**D**) → PSL split, drop existing prefix (**D**) → parse heads (**NN**) →
editor, structure level: insert `SUBDOMAIN` (**NN**) → editor, leaf level, label through the trie
(**NN**) → reassemble, registry-identity filter, dedupe (**D**) → intent head (**NN**) → emit (**D**).

Detect: canonicalise (**D**) → PSL split into `(prefix, core, suffix)` (**D**) → parse heads
(**NN**) → editor correction beam over the protected-name trie (**NN**) → backstop: ANN retrieval
over the registrable name (**NN**) and exact lookup of the registrable name with the prefix dropped
(**D**) → editor forward check (**NN**) → tree diff, ownership and lookup join (**D**) → intent head
(**NN**) → merge, score, apply-policy, emit (**D**).

Splitting the prefix off before retrieval matters: the label would otherwise dominate a whole-string
embedding and hide the lookalike core.

## Detection

The correction beam returns `(target, kind, log-prob)`. Two outcomes:

- registrable name **equals** the target's: not a typosquat. Policy routes it to a takeover check
  (L5: dangling CNAME, unclaimed provider resource) and flags only if that check fails;
- registrable name is a **lookalike**: multi-label finding, this kind plus the kinds that explain the
  core. The label raises intent.

Evidence: target, inserted label and its category, the tree diff, the other kinds on the core,
correction and forward log-probs, and after L5, resolution and CNAME target. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`+ login.` as a subdomain, structure level).

## Evaluation

- **Typo hit-rate@N** (N = 10, 50) of labels used on real phishing hosts, per sector.
- **Correction top-1** with the right kind set, and confusion against `structure.dot_insert`
  (`pay.pal.com`) and `namespace.combo` (`login-paypal.com`).
- **Oracle coverage:** the top N covers the known-positive labels for the sector.
- **Teacher rules as tests:** never the input, no duplicates, nothing for an empty name.
- **Takeover precision:** share of flagged owned subdomains that are genuinely dangling.
- Gold-set cases: `login.paypa1.com` (si + homoglyph), `secure.paypal-help.com` (si + combo);
  negative `www.paypal.com`.

## Limits and open questions

- Takeover detection needs live DNS and provider checks; it is an L5 feature, not offline.
- Should multi-label prefixes (`secure.login.`) be a separate kind or a repeat of this one?
- How fast should phishing-feed labels enter the vocabulary, given that a new bundle is needed?

## See also

- [README.md](README.md): the two directions, decoding modes and families.
- [tld](tld.md), [sld](sld.md), [tli](tli.md), [fsd](fsd.md): the other domain structure kinds.
- [../tokenizer.md](../tokenizer.md): `SUBDOMAIN` role, the name tree, permutations.
- [../lexicon.md](../lexicon.md): the tag database the tries and facts are queries over.
- [../networks.md](../networks.md): the trunk and its heads, the editor, lexical experts.
- [../data.md](../data.md): teacher corpus, whole-host mode, lookups.
- [../kernel.md](../kernel.md): the generate and detect DAGs.
- [../detection.md](../detection.md): correct-then-match and findings.
