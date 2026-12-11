# cb — Combo Squatting

## Summary

- **Family:** Namespace & affix.
- **Mode:** Constrained.
- **Rust kind:** `namespace.combo`.
- **Intent prior:** intentional.
- **Classes:** every class, each with its own learned keyword vocabulary. Like [afx](afx.md), the
  keyword attaches to the class's **core**: the name without its registry qualifier, or the
  registrable label of a domain with its suffix kept.
- **Networks:** the class trunk's parse heads build the name tree; the class **editor** inserts a
  `KEYWORD` role at the structure level and fills it at the leaf level through the trie
  `models/class/<class>/vocab/namespace.combo`. Both directions. The vocabulary is learned offline
  by the editor in language-model mode (`affix_lm`).

## What it captures

A protected name joined to a meaningful word that suggests a function, a trust level or an action:

- `Package`: `stripe` → `stripe-payments`; `axios` → `axios-secure`; `web3` → `web3-wallet`;
  `discord.js` → `discord-selfbot`; `ethers` → `ethers-provider-update`.
- `Domain`: `paypal.com` → `paypal-login.com`, `paypalverify.com`, `account-paypal.com`.
- `Username`: `coinbase` → `coinbase_support`, `coinbasehelp`.

It differs from an affix in what the added token *means*. An affix (`-js`, `py-`, `-cli`) says "the
same thing for another ecosystem or role". A combo keyword says "the target plus a feature you
want": security, login, payment, wallet, update, help. The target is spelled perfectly and the
keyword is plausible for the target's users, so nothing looks wrong.

A **brand-adjacent** name invented by the editor's generative mode ([coverage.md](../coverage.md#new-levels-identity-and-generative))
can look the same. A name one inserted keyword away from a protected name is `cb`; the generative
kind owns names with no single protected source.

The Go teacher (`internal/plugins/variant/cb`) declares no class restriction, so it runs on every
class. It crosses the name with a keyword list in four join forms: `name-kw`, `namekw`, `kw-name`,
`kwname`. It skips a keyword equal to the name and leaves dotted forms to [si](si.md). The list is
the English synonym words from `datasets/` (263 words, about 1k variants per name); the teacher does
not widen it to all languages, because a keyword only works when it reads as plausible to the
target's audience.

## Walkthrough

**Go test case.** From `internal/plugins/variant/cb/cb_test.go`:

```go
// a brand plus a lure keyword, joined both ways and both orders.
func TestGeneratesKnownVariants(t *testing.T) {
	got := cb.Spec([]string{"login", "secure"}).Gen("example")
	want := []string{"example-login", "loginexample", "example-secure"}
```

A subset check (`varianttest.Missing`): with two keywords Go emits eight names, and these three must
be among them. The keyword list is passed inline; no fixture. The file's other tests are rules Rust
keeps: never return the input, no duplicates, nothing for an empty name.

**Parse.** The test input and a realistic domain:

```
example                         paypal.com
NAME                            HOST (Domain)
└─ CORE_PHRASE                  └─ REGISTRABLE
   └─ CORE  example                ├─ LABEL
                                   │  └─ CORE  paypal
                                   └─ SUFFIX  com
```

**Typo direction.** The editor inserts a `KEYWORD` role with a join (`-` or none) before or after
`CORE`, then fills it through the trie. The four Go joins over `login` and `secure` are teacher
pairs, so `example-login`, `loginexample` and `example-secure` are training targets. For
`paypal.com` (illustrative log-probs):

```
paypal-login.com     −0.9   KEYWORD after CORE, "-"
paypal-verify.com    −1.3
paypalsecure.com     −1.8   KEYWORD after CORE, no separator
account-paypal.com   −2.2   KEYWORD before CORE
paypal-wallet.com    −4.9   (fits crypto targets, not this one)
```

Unlike the teacher's uniform cross product, the editor ranks by topical fit and audience, and can
only emit keywords in the `Domain` vocabulary.

**Correction direction.** `loginexample` → `<namespace.combo> example`: the structure level deletes
the `KEYWORD` leaf. For a squat, `paypal-login.com` → `<namespace.combo> paypal.com`, the intended
name decoded through the protected-name trie.

**Detect** (illustrative):

```
candidate   paypal-login.com
target      paypal.com            kind namespace.combo
tree diff   insert leaf KEYWORD "login" modifies CORE "paypal"  (sep "-")
log-probs   correct −0.3   forward −0.9
intent      0.94 (intentional prior; registered 3 days ago, registrant differs)
```

## The network

**Parse.** The class trunk's parse heads (see [../tokenizer.md](../tokenizer.md)) tag roles and build
the [name tree](../tokenizer.md#the-name-tree). A combo keyword is a `KEYWORD` leaf that `modifies`
the `CORE` node (`paypalsecure` → `paypal` `CORE` · `secure` `KEYWORD`).

**Structure level.** The class editor (`models/class/<class>/editor`) samples templates that
**insert a `KEYWORD` role** with a join before or after `CORE`. It learns where keywords go per class
(for domains a keyword usually follows the core) and can also substitute an existing `KEYWORD` with
another (`login` → `signin`). In the correction direction it deletes the keyword leaf.

**Leaf level, typo direction.** `P(variant | name, namespace.combo, context)`. The editor fills the
slot through the keyword trie and copies the core; the registry's separator rules then apply (PyPI
collapses `-`/`_`/`.`, so two joins can merge). It learns *topical fit*: a crypto library gets
`wallet` and `key`, an HTTP client `proxy` and `retry`, a bank `secure` and `verify`. A leaf edit in
`CORE` can ride on the same template (`stirpe-payments`).

**Leaf level, correction direction.** `P(kind, intended | observed, context)`: kind token first, then
the intended name. The keyword and join form come from the tree diff (D).

**Vocabulary.** `affix_lm` (the editor in language-model mode, `models/class/<class>/editor`,
shared with afx; a type token selects affix or keyword) learns from tokens the parse heads tag
`KEYWORD` in registry names and known squats, conditioned on class, registry, language and position.
It keeps the top V per class, registry and language (V ≈ 1–2k, the teacher's synonym list as a
seed): npm `wallet`, `token`, `selfbot`; PyPI `auth`, `setup`; `Domain` `login`, `verify`,
`account`; Japanese keywords for a Japanese brand. The list is `vocab/namespace.combo`, frozen into
the bundle. `exhaustive` walks all V keywords in all four joins with network scores.
The trie is a query over the [lexicon](../lexicon.md) (`KEYWORD where class = <class> and registry = <registry>
and language = <lang>`), and its result hash is frozen into the bundle. Each generated variant is also checked
against the lexicon's existence roles (`PACKAGE`, `DOMAIN` or `USERNAME`) and marked `registered` or
`unregistered`; a correction to a name that does not exist is discarded.

**Context.** Ecosystem / registry and language (they select the vocabulary); the target embedding
(topical fit); co-occurring names (a web3 project makes `wallet` combos of `ethers` likelier);
keyword facts (frequency in the registry, share of squats) as lexicon facts.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `KEYWORD` and `CORE`.
- **Slot:** Constrained: `KEYWORD where class = <class>`, per registry and language (for example `-login` and `-secure` for `Domain`, `_official` for `Username`), ranked by frequency and abuse.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Keyword abuse rate from known squats and threat feeds.
- **Adds back:** New keywords from known squats, as `KEYWORD` entries.

## Training data

- **L0 teacher.** `rust/corpus/cb/<lang>/<class>.jsonl`, one file per vocabulary language. Typo,
  correction (flipped) and structure pairs. Uniform, low weight.
- **Whole-host rows.** Not needed for the fused form: the default label scope already gives
  `login-paypal.com` from `paypal.com`. Turning `login.paypal.com` into `login-paypal.com` is a
  [dhs](dhs.md) edit, taught by its `--whole-host` rows; correction may return both kinds.
- **Mined vocabulary.** A token tagged `KEYWORD` next to a registered `CORE` in synced names is a
  keyword observation. The role head, not token shape, separates it from afx.
- **Real positives** (`source = real`): malicious combo packages from advisories and takedowns;
  combo domains from phishing feeds and CT logs. Both directions, upweighted.
- **Negatives.** Plugin and integration names that combine a popular name with a word by design
  (`jest-junit`, `eslint-plugin-react`, `stripe-mock`, `express-session`), and a brand's own
  `-support` domains and handles: unlikelihood targets and intent-head negatives.
- **Splits.** By target core; real positives also by publish date.

## In the DAG

Generate: canonicalise (**D**) → split (**D**) → parse heads (**NN**) → editor, structure level:
insert `KEYWORD` (**NN**) → resolve vocabulary `(class, registry, lang)` (**D**) → per template:
editor, leaf level, slot through the keyword trie (**NN**) → reassemble, re-qualify,
registry-identity filter, drop owner-held names, dedupe (**D**) → intent head (**NN**) → emit (**D**).

Detect: canonicalise (**D**) → split (**D**) → parse heads (**NN**) → editor correction beam over the
protected-name trie (**NN**) → backstop: ANN retrieval (**NN**) and affix strip (**D**) → editor
forward check (**NN**) → tree diff, metadata join (**D**) → intent head (**NN**) → merge, score,
apply-policy, emit (**D**).

## Detection

The correction beam returns `(target, kind, log-prob)`. The backstop's **affix strip** drops tokens
tagged `AFFIX_*` or `KEYWORD` (the parse heads find run-together joins such as `paypalverify`) and
looks the remainder up in the protected set; with ANN it catches long keywords that push the
embedding away from the target. The forward check scores the pair in the typo direction. Edits
inside the core add the character kind token.

Evidence: target, keyword and its role, join form, position, seed or mined, the tree diff, correction
and forward log-probs, maintainer or registrant overlap, download gap. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`+ -login` on `Domain`, structure level).

## Evaluation

- **Typo hit-rate@N** (N = 32, 64): held-out real combo squats in the top N sampled variants.
- **Correction top-1 / top-5** with kind `namespace.combo`.
- **Oracle coverage:** the top N covers the known-positive keywords of the enumerated set; mined
  vocabulary coverage of real keywords versus the teacher's synonym list.
- **Teacher rules as tests:** never the input, no duplicates, nothing for an empty name.
- **Beam vs backstop recall**, confusion with `namespace.affix` and `structure.token_order`, and
  **precision on hard negatives**.
- Gold-set cases: `discord-selfbot`, `web3-wallet`, `stripe-payments`, `paypal-login.com`;
  negatives `eslint-plugin-react`, `express-session`, `jest-junit`.

## Limits and open questions

- Plugin ecosystems (`eslint-plugin-*`, `babel-plugin-*`) are combos by convention; the editor must
  learn the convention per registry, or policy needs a per-registry allowlist pattern.
- How to choose the vocabulary language without a language hint: registry metadata, README
  language, the domain's ccTLD, or all three?
- Shared `affix_lm` with a type token versus separate afx and cb vocabularies. The role head already
  separates `AFFIX_*` from `KEYWORD`, which argues for one.

## See also

- [README.md](README.md): the two directions, decoding modes and families.
- [afx](afx.md), [nsc](nsc.md): the other namespace and affix kinds.
- [../tokenizer.md](../tokenizer.md): roles, the name tree and structure permutations.
- [../lexicon.md](../lexicon.md): the tag database the tries and facts are queries over.
- [../networks.md](../networks.md): the trunk and its heads, the editor, LM mode.
- [../data.md](../data.md): teacher corpus, registry sync, the variant graph.
- [../kernel.md](../kernel.md): the generate and detect DAGs.
- [../detection.md](../detection.md): correct-then-match and findings.
- [../orchestration.md](../orchestration.md): the lifecycle pipeline that refreshes the vocabulary.
