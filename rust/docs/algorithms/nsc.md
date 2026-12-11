# nsc — Namespace Confusion

## Summary

- **Family:** Namespace & affix.
- **Mode:** Constrained.
- **Rust kind:** `namespace.scope`.
- **Intent prior:** intentional.
- **Classes:** namespaced classes: `Package`, `Repository`, `ContainerImage` and the like (`CiAction`
  `owner/action`). The transform applies to the **core** (`@acme/tool`), not the registry-qualified
  key (`npm:@acme/tool`); splitting the whole key on its first `/` would treat half the qualifier
  as an org.
- **Networks:** the class trunk's parse heads build the name tree; the class **editor** re-attaches
  or deletes the `SCOPE` at the structure level and renders it through the template trie
  `models/class/<class>/vocab/namespace.scope`. Both directions.

## What it captures

A name moved between the namespacing conventions registries and forges use:

- npm scope `@org/pkg` → `pkg`, `org-pkg`, `org/pkg`, `orgpkg`;
- forge path `org/pkg` → `pkg`, `org-pkg`, `@org/pkg`;
- flat `org-pkg` → `@org/pkg`, `org/pkg`;
- container `org/image` → `image`, `org-image`, `library/image`.

Examples: `@acme/billing` → `acme-billing`, `billing`; `vercel/next.js` → `@vercel/next.js`;
`babel-core` → `@babel/core`.

It is the string-level shape of **dependency confusion**. An internal `@acme/billing` is served from a private
registry; an attacker publishes `acme-billing` or `billing` on the public one, and a misconfigured
client or a developer typing from memory resolves the public name. Every character of the target
survives; only the convention changed, which a reader does not check.

`nsc` changes the string. When the string stays the same and only the entity changes (the same
`@acme/billing` resolved from a public registry, or its scope re-owned), the kind is
`identity.registry` or `identity.scope` ([coverage.md](../coverage.md#new-levels-identity-and-generative)),
confirmed by the lexicon's registry-presence and ownership facts.

The Go teacher (`internal/plugins/variant/nsc`) binds to `Package` and `Repository`, hard-codes the
first three conventions above (not the container one), and splits a flat name on its **first**
hyphen only.

## Walkthrough

**Go test case.** From `internal/plugins/variant/nsc/nsc_test.go`:

```go
// a scoped package name confused for an unscoped one.
func TestGeneratesKnownVariants(t *testing.T) {
	got := nsc.Spec().Gen("scope/pkg")
	want := []string{"pkg", "scope-pkg", "@scope/pkg"}
```

A subset check (`varianttest.Missing`); for a forge path Go emits exactly these three. No fixture.
The other tests are rules Rust keeps: never return the input, no duplicates, nothing for an empty
name. Go also returns nothing for a name with no `@`, `/` or `-` (such as `example`), though no test
asserts it.

**Parse.** The test input and a realistic scoped npm package:

```
scope/pkg                       npm:@acme/billing
NAME                            NAME (Package)
├─ NAMESPACE                    ├─ REGISTRY  npm
│  └─ SCOPE  scope/             ├─ NAMESPACE
└─ CORE_PHRASE                  │  └─ SCOPE  @acme
   └─ CORE  pkg                 └─ CORE_PHRASE
                                   └─ CORE  billing
```

**Typo direction.** The editor's structure level deletes the `SCOPE` (`pkg`), flattens it into the
core with a separator (`scope-pkg`), or re-renders it under another convention (`@scope/pkg`). These
are exactly the three Go `want` outputs, so they are training targets. For `@acme/billing` on npm
(illustrative log-probs):

```
acme-billing     −0.6   SCOPE flattened, "-"
billing          −1.0   SCOPE deleted
acmebilling      −2.7   SCOPE flattened, no separator
acme/billing     −3.5   (a forge path; npm cannot publish it)
```

The teacher has no notion of who can publish. The editor ranks the forms a stranger can register on
the public registry first.

**Correction direction.** `scope-pkg` → `<namespace.scope> scope/pkg`: the structure level lifts
`scope` back into the `SCOPE`. For the squat, `acme-billing` → `<namespace.scope> @acme/billing`
through the protected-name trie.

**Detect** (illustrative):

```
candidate   npm:acme-billing
target      npm:@acme/billing     kind namespace.scope
tree diff   move NAMESPACE "@acme" → flat token "acme" modifies CORE "billing" (sep "-")
log-probs   correct −0.2   forward −0.6
intent      0.96 (project uses @acme/*; .npmrc maps @acme to a private registry)
```

## The network

**Parse.** The deterministic `split` yields the `REGISTRY` and `SCOPE` tokens of a scoped or pathed
name. For a flat name (`acme-billing`) the role head decides whether `acme` is an org token or part
of the `CORE`. In the [name tree](../tokenizer.md#the-name-tree) this kind moves the `NAMESPACE`
subtree.

**Structure level.** The class editor (`models/class/<class>/editor`) samples templates that
**re-attach or delete `SCOPE`**: drop it, flatten it into the core with a separator, or lift a flat
token into a scope (`babel-core` → `@babel/core`). For a flat name it may lift at any hyphen
(`react-native-maps` → `@react/native-maps` or `@react-native/maps`); unlike the teacher it is not
tied to the first cut, and it learns which cut is real. In the correction direction it puts the
`SCOPE` back.

**Leaf level.** The editor renders the template through the trie of the registry's convention
templates and copies the tokens. Typo direction: `P(variant | name, namespace.scope, context)`.
Correction direction: kind token first, then the intended name; which convention changed comes from
the tree diff (D).

**Vocabulary.** A per-registry table of convention templates, held as data: npm `@{org}/{pkg}`,
forge `{owner}/{repo}`, flat names (PyPI, crates.io), Go module paths (`github.com/{org}/{pkg}`),
Maven `{groupId}:{artifactId}`, container `{namespace}/{image}`. It is `vocab/namespace.scope`,
frozen into the bundle. The set is a handful per name, so `exhaustive` (every template, every cut)
is cheap and is the default for `scan`.
The trie is a query over the [lexicon](../lexicon.md) (`SCOPE` and the registry's convention
templates), and its result hash is frozen into the bundle. Each generated variant is also checked
against the lexicon's existence roles (`PACKAGE`, `REPOSITORY` or `IMAGE`) and marked `registered`
or `unregistered`; a correction to a name that does not exist is discarded.

**Context.** Ecosystem / registry above all (it selects the templates); co-occurring names (several
`@acme/*` deps make an unscoped `acme-*` far more suspicious); private-registry configuration when
the scan sees it. Registry facts enter as data: **registrability by a stranger** (an npm scope is
owned, a flat name is first come), whether the sibling exists and who publishes it, whether the
scope is claimed.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `SCOPE` and `CORE`; the `REGISTRY` token comes from `split`, not the lexicon.
- **Slot:** Constrained: the registry's namespace conventions, and `SCOPE where registry = <registry>`.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Whether the scope is claimed (an org that owns it) and whether the unscoped name exists.
- **Adds back:** Unclaimed scopes that impersonate known orgs, as `SCOPE` entries with an abuse fact.

## Training data

- **L0 teacher.** `rust/corpus/nsc/_any/<class>.jsonl`. Typo, correction (flipped) and structure
  pairs for the three teacher conventions. Uniform, low weight.
- **Registry sync.** Scope and org ownership, publishers, and pairs of real names that differ only
  by convention. Most are legitimate migrations, which makes them the hard negatives.
- **Real positives** (`source = real`): dependency-confusion advisories and malicious packages or
  images that shadow a scoped or internal name. Upweighted.
- **Negatives.** Same-maintainer migrations: `babel-core` / `@babel/core`, `angular` /
  `@angular/core`, `aws-sdk` / `@aws-sdk/client-s3`, `vue-cli` / `@vue/cli`.
- **Splits.** By org, so no org's names appear on both sides.

## In the DAG

Generate: canonicalise (**D**) → split, strip qualifier (**D**) → parse heads (**NN**) → editor,
structure level: re-attach or delete `SCOPE` (**NN**) → per template: editor, leaf level, through
the template trie (**NN**) → reassemble, re-qualify, registry-identity filter, drop names held by
the same publisher, dedupe (**D**) → intent head (**NN**) → emit (**D**).

Detect: canonicalise (**D**) → split (**D**) → parse heads (**NN**) → editor correction beam over the
protected-name trie (**NN**) → backstop: ANN retrieval (**NN**) and the convention-free `(org, pkg)`
key (**D**) → editor forward check (**NN**) → tree diff, metadata join: publisher, scope ownership,
private-registry mapping (**D**) → intent head (**NN**) → merge, score, apply-policy, emit (**D**).

## Detection

The correction beam returns `(target, kind, log-prob)`. The variants differ by punctuation the
encoder treats as small, so the backstop's **convention-free key** matters most here: normalise to
`(org, pkg)` from the `SCOPE` and `CORE` roles (or `pkg` with the org dropped) and look it up exactly
against protected keys. The forward check scores the pair in the typo direction.

The finding is strongest when the target is internal or scoped and the candidate lives where a
stranger can publish. Evidence: target, both conventions, the `(org, pkg)` key, the tree diff, the
registry each side resolves to, scope ownership, publisher overlap, the co-occurring scoped
dependencies, and the correction and forward log-probs. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`@scope/pkg → scope-pkg` on npm, structure level).

## Evaluation

- **Typo hit-rate@N** on held-out dependency-confusion positives; the set is small, so counts.
- **Correction top-1** to the scoped target with kind `namespace.scope`.
- **Oracle coverage:** exhaustive output equals the template table applied to every cut (a test),
  and the top N covers the known-positive conventions.
- **Teacher rules as tests:** never the input, no duplicates, nothing for an empty name; nothing
  for a name with no namespace separator.
- **Cut accuracy**, and **precision on migrations** (same-maintainer pairs not flagged).
- Gold-set cases: `@acme/billing` shadowed by `acme-billing` and `billing` in a project that uses
  `@acme/*`; negatives `babel-core`, `vue-cli`, `@angular/core`.

## Limits and open questions

- Internal names are mostly invisible to us. Without private-registry config the strongest context
  is missing; should `scan` read `.npmrc`, `pip.conf` and similar by default?
- Cross-registry confusion with the same name (`pypi:tool` versus `npm:tool`) is
  `identity.registry` or `identity.mirror`, not nsc. With a changed convention as well
  (`github:acme/tool` versus `npm:tool`) it is both kinds in one edit script; how to weight the two is
  open.
- Convention tables change (registries add namespaces). They are data, but who owns the update?

## See also

- [README.md](README.md): the two directions, decoding modes and families.
- [afx](afx.md), [cb](cb.md): the other namespace and affix kinds.
- [../tokenizer.md](../tokenizer.md): `SCOPE` and `REGISTRY` roles, the name tree, permutations.
- [../lexicon.md](../lexicon.md): the tag database the tries and facts are queries over.
- [../networks.md](../networks.md): the trunk and its heads, the editor.
- [../data.md](../data.md): registry sync and the variant graph.
- [../kernel.md](../kernel.md): the generate and detect DAGs.
- [../detection.md](../detection.md): correct-then-match, metadata signals and evidence.
