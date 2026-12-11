# The lexicon: a database of tags

The tokenizer gives every part of a name a **role** (`SUBDOMAIN`, `SUFFIX`, `CORE`, `AFFIX_ECO`,
`KEYWORD`, …; see [tokenizer.md](tokenizer.md)). The **lexicon** is the database of known tokens for
each role: which subdomain labels exist, which suffixes are public, which domains and package names
are real, which affixes and keywords people use, which words are given names. It lives in L1
(SurrealDB), and the rest of the engine reads it.

It answers four questions:

1. **What is this token?** A gazetteer feature for the tagger: `secure` is a known `KEYWORD`, `py`
   a known `AFFIX_ECO`, `co.uk` a known `SUFFIX`.
2. **What may go in this slot?** The source of every constraint trie: the suffixes a `tld` edit may
   use, or the labels an `si` edit may insert.
3. **What is protected?** The protected names, whose trie `detect` corrects into.
4. **Does this name exist?** Whether a generated or observed name is registered, so `generate` can
   rank unregistered squats for pre-registration and `detect` can tell a real package from a typo.

## Roles and their sources

| Role | Entries | Seed in `datasets/` today | Kept fresh by (collector) |
|---|---|---|---|
| `SUFFIX` | public suffixes, ICANN and private sections | `domains/suffix.lst` (~6.9k), `domains/private.lst` (~3k) | the PSL, versioned |
| `SLD` | second-level labels under ccTLDs (`co`, `org`, `ac`) | derived from the PSL | the PSL |
| `SUBDOMAIN` | common host labels (`www`, `mail`, `login`, `api`) | `datasets/subdomains.go`, `domains/prefix.lst` (~5k) | CT logs, passive DNS (later) |
| `DOMAIN` (registrable) | known registered domains, with rank | `domains/domain.lst` (~28.6k) | top-site lists, zone files where licensed |
| `PACKAGE` | **every valid published name** per registry, not only popular ones | `packages/*.lst` (small samples) | registry indexes: crates.io index, npm, PyPI simple index, RubyGems, Go proxy, Maven Central |
| `REPOSITORY` | owner/name of known repos | `sources/repos.lst` | forge APIs |
| `IMAGE`, `CI_ACTION` | container images, CI actions (`owner/action`) | — | Docker Hub, GitHub Marketplace |
| `EXTENSION` | editor and browser extensions (`publisher.name`) | — | VS Code Marketplace, Open VSX, JetBrains, Chrome Web Store, Firefox add-ons |
| `MODEL`, `DATASET` | AI models, datasets and Spaces (`owner/name`) | — | Hugging Face, Ollama |
| `MCP_SERVER` | MCP servers, agent plugins and skills | — | MCP registries, plugin marketplaces |
| `CHART`, `MODULE` | Helm charts; Terraform modules and providers, Ansible and Puppet content | — | Artifact Hub, Terraform Registry, Ansible Galaxy, Puppet Forge |
| `BUCKET` | cloud bucket names and cloud-hosted subdomains | — | existence probes, CT logs |
| `MAINTAINER` | maintainer and publisher handles per registry | derived from `PACKAGE` facts | registry indexes |
| `USERNAME`, `EMAIL` | known handles and mail domains | `sources/usernames.lst`, `sources/email.lst` | per scenario |
| `SCOPE` | npm scopes, GitHub orgs, Maven groups | derived from `PACKAGE` | registry indexes |
| `AFFIX_ECO`, `AFFIX_ROLE` | `py`, `node-`, `-js`, `-cli`, `-sdk`, … | the teacher's affix list | the affix LM, mining registry names |
| `KEYWORD` | `login`, `secure`, `support`, `official`, … | the teacher's combo vocabulary | the affix LM, known squats, threat feeds |
| `WORD` | dictionary words per language | `languages/<lang>/word.lst`, `stopword.lst` | Wiktionary |
| `NUMWORD` | number words, ordinals per language | `languages/<lang>/numeral.lst`, `ordinal.lst` (new) | CLDR, Wiktionary |
| `PERSON_GIVEN`, `PERSON_FAMILY` | names | `entities/male.lst`, `female.lst`, `family.lst`, `names.lst` | open name lists |
| `CORE` | protected names per scenario | the scenario's protected set | registry popularity, allowlists |
| `HALLUCINATED` | package names LLMs invent, per registry | — | LLM harvesting ([coverage.md](coverage.md#new-channels)) |
| `MODIFIER`, `KEY`, `CHORD`, `ACTION` | shortcut parts and the actions chords trigger, per program and OS | — | programs' default keybinding files, published shortcut lists ([keymap views](#keymap-views-for-shortcuts)) |

`CORE` is not a list of all brands. It is the **protected set** of the active scenario. Any token
can be a core; the lexicon only records which cores are protected.

## Scoped by class

![The lexicon's class layers](diagrams/lexicon.svg)

A lexicon is **relative to the name class**. Every lookup is made for a class (and, where it
applies, a registry and a language), and resolves through layers, most specific first:

```
registry layer   PACKAGE@pypi, SCOPE@npm, AFFIX_ECO@npm ("node-", "-js")
class layer      KEYWORD@Domain ("-login", "-secure"), KEYWORD@Username ("_official", "real")
language layer   WORD@en, NUMWORD@de, PERSON_GIVEN@fr
shared base      entries with no class, registry or language
```

- **Class-only roles** exist in one class: `PACKAGE` and `SCOPE` per registry; `IMAGE` for
  `ContainerImage`; `CI_ACTION` for `CiAction`; `EXTENSION`, `MODEL`, `DATASET`, `MCP_SERVER`,
  `CHART`, `MODULE` and `BUCKET` for their classes; `MODIFIER`, `KEY`, `CHORD` and `ACTION` for
  `Shortcut`; `SUFFIX`, `SLD` and `SUBDOMAIN` for `Domain`, and
  for the domain part of `Email` and `Repository` hosts.
- **Per-class roles** have the same meaning everywhere but a different vocabulary per class:
  `KEYWORD` and `AFFIX_*`. A `-cli` affix is normal for a `Package`, and a `-login` keyword is a lure
  for a `Domain`.
- **Shared roles** are scoped by language, not class: `WORD`, `NUMWORD`, `PERSON_*`. Their **facts**
  can still differ per class, for example how often a word is a `CORE` in package names versus
  domains.

The tagger, the tries, the protected set and the existence checks always query the class's view,
so a `Domain` model never sees npm scopes, and a `Package` model never treats `-login` as an
ordinary affix.

## Existence by class

Each class checks existence against one role, in its own view, matched on the registry's
identity key:

| Class | Existence role |
|---|---|
| `Package@<registry>` | `PACKAGE@<registry>` |
| `Domain`, and the domain part of `Email` | `DOMAIN` (a ranked subset; absent is `unknown`) |
| `Repository` | `REPOSITORY` |
| `ContainerImage` | `IMAGE` |
| `CiAction` | `CI_ACTION` |
| `Extension` | `EXTENSION` |
| `Model`, `Dataset` | `MODEL`, `DATASET` |
| `McpServer` | `MCP_SERVER` |
| `Chart`, `Module` | `CHART`, `MODULE` |
| `Bucket` | `BUCKET` |
| `Username@<platform>`, `Email` | `USERNAME`, `EMAIL` (per scenario) |
| `Shortcut@<program>/<os>` | `CHORD` in the keymap view: bound (with its action) or unbound |
| `PersonName`, `ProfileName`, `Id`, `Unclassed` | none: variants are not marked `registered` |

A generated variant is marked `registered` or `unregistered` against that role, and a correction
to a name that does not exist is discarded where the role is complete; against a ranked subset
(`DOMAIN`) absence is `unknown`, and the correction is kept. A class with no existence role, or no collector for
it yet, reports `unknown` ([new classes](#new-classes-bring-their-view-and-collector)).

## Schema

One table of entries and one of facts, so a new role is data, not a schema change.

- **`lex`**: `{ role, value, class?, registry?, language?, script?, source, first_seen, last_seen,
  version }`, unique on `(role, value, class, registry, language)`. An empty `class`, `registry` or
  `language` puts the entry in a broader layer. Existence entries also store the registry's
  **identity key** (PEP 503 normalised for PyPI, case and `-`/`_` folded for crates.io, the name
  as published for npm), and existence lookups match on it, so `My_Lib` is found as the PyPI name `my-lib`.
- **`lex_view`**: one saved query per class (and registry) that resolves the layers. This is what the
  networks, tries and bundles read.
- **`lex_fact`**: per-entry facts as typed values, each with its source and the time it was
  observed. For example, rank and download count for a
  `PACKAGE`; the PSL section (`icann` or `private`), registration cost, open or restricted
  registration, and abuse rate for a `SUFFIX`; frequency for a `KEYWORD`; `numeral_type` (`cardinal` | `ordinal`)
  for a `NUMWORD`; maintainers and first-published date for a `PACKAGE`.
- **Relations.** `scenario ->protects-> lex` (a scenario's protected entry), `lex ->part_of-> lex` (`co.uk`
  under `uk`), and `name ->has_token-> lex` linking parsed name trees to the entries their tokens
  match.
- **Indexes.** `(class, role, value)` for exact lookup; a prefix index for trie builds; the existing vector
  index on names for similarity.

The existing `package` table (registry metadata) becomes the `PACKAGE` role plus its facts. There
are no separate vocabulary tables: every vocabulary is a view over `lex`.

## Relations between entries

Some kinds read pairs of entries rather than single ones. These are relations between `WORD` (and
`NUMWORD`) entries, per language, seeded from `datasets/` and extended by agents and review:

| Relation | Joins | Seeded from | Read and extended by |
|---|---|---|---|
| `homophone` | words that sound alike, within a language or, tagged, across two | `phonetics/homophone.lst` and its language-tagged sibling | [hs](algorithms/hs.md), [xhs](algorithms/xhs.md) |
| `inflection` | singular and plural forms | `languages/<lang>/inflection.lst` (new) | [sp](algorithms/sp.md) |
| `transliteration` | a word and its romanisation in another script | ICU and national romanisation tables | the translit expert |
| `synonym` | words with the same meaning, and abbreviations | `languages/<lang>/synonym.lst` | the semantic expert |

They are stored as `lex ->homophone-> lex` and so on, each with its source and language, and they
are where a kind's "adds back" goes when it confirms a new pair.

## How the engine uses it

- **The tagger.** Each character gets **gazetteer features**: for each role, whether the span it is
  in matches a lexicon entry (begin, inside, end). This is the standard NER technique, and it is
  what lets the tagger call `secure` a `KEYWORD` and `dateutil` a `CORE`. The weak labels that train
  the tagger come from the same matches ([tokenizer.md](tokenizer.md#training-data)).
- **Constraint tries.** A trie is a **query over the lexicon**, like a training set. A query
  filters on the entry's columns and on its `lex_fact` values, written `fact.<name>`: for example,
  `SUFFIX where fact.section = 'icann'`, or `KEYWORD where class = 'Domain' and fact.freq > k`. The
  trie and the query's result hash are frozen into the bundle ([algorithms/](algorithms/README.md)).
- **The protected-name trie.** Built from `CORE` entries the scenario protects, per registry.
- **Existence.** Every generated candidate and every corrected target is checked against its
  class's existence role ([existence by class](#existence-by-class)):
  - `generate` marks each variant `registered` or `unregistered`. Unregistered likely squats are the
    pre-registration list.
  - `detect` uses it both ways. A dependency that exists and corrects to a different, protected name
    is a squat candidate. A correction to a name that does not exist is discarded where the role is
    complete, and kept as `unknown` against a ranked subset such as `DOMAIN`.
  - The **identity filter** drops variants that the registry treats as the same name (PyPI
    `my_lib` = `my-lib`).
- **Context.** Facts about the matched entries (a suffix's cost, a package's age, its download gap
  against the target) join `Context` and the metadata signals in `detect`.
- **Analysis.** Queries such as "new `PACKAGE` entries this week whose tokens include a protected
  `CORE` and a `KEYWORD`" are graph queries over the lexicon and the name trees. They power `watch`.

## Keymap views for shortcuts

The `Shortcut@<program>/<os>` class ([keyboard.md](keyboard.md#shortcuts-chord-typos-and-suggestions))
reads four class-scoped roles: `MODIFIER` (`Ctrl`, `Alt`/`Option`, `Cmd`/`Super`, `Fn`, `Shift`),
`KEY`, `CHORD` (a modifier set plus a key) and `ACTION` (what the program does, such as
`close_tab`). Its view is a **keymap view** per `(program, OS, version)`; the layout is applied at query time,
not stored. It is built from `keymap`
records, with a `CHORD ->triggers-> ACTION` relation. Facts on a binding include whether it binds
by character or by key position, whether it is a **default** or **user-bound**, and the action's
category. Whether an action counts as destructive is policy, not a lexicon fact
([decisions](decisions.md) #10).

Default keymaps are public data. A **user's own keybindings** are private: they live in the
scenario-scoped layer ([provenance and safety](#provenance-and-safety), [decisions](decisions.md)
#35), and never enter a shared view or a training set.

## New classes bring their view and collector

Each class added for coverage ([coverage.md](coverage.md#new-classes)) brings two things with it:
its **lexicon view** (the roles it reads, per registry) and its **existence collector** (the index
that fills its existence role and facts). A class without an existence collector can generate, but
cannot mark variants `registered`, and `detect` cannot discard corrections to names that do not
exist. So the collector ships with the class, not later.

## Facts for identity kinds

Identity-level kinds ([detection.md](detection.md#identity-level-checks)) keep the string and change
the entity. They are confirmed by facts, so the lexicon records them as `lex_fact` rows on the
existence entries:

| Fact | On | Read by |
|---|---|---|
| **registry presence**: which registries and hosts hold the name, public or private, first seen on each; for a protected name, its expected host | `PACKAGE`, `IMAGE`, `EXTENSION`, … | `identity.registry` (dependency confusion), `identity.mirror` |
| **ownership history**: owner renames, deletions, transfers, re-registrations, and the owner account's creation date | `REPOSITORY`, `SCOPE`, `CI_ACTION`, `MODEL` | `identity.owner_rename` (repojacking), `identity.scope` |
| **ref history**: tags and where they pointed, when they moved, digests | `CI_ACTION`, `IMAGE`, `MODEL` | `identity.ref` |
| **link facts**: repository and homepage links, and whether the repository links back | `PACKAGE`, `EXTENSION`, `MODEL` | `identity.link` (starjacking) |
| **maintainers and publishers**, with verification status | `PACKAGE`, `EXTENSION`, `MODEL`, `MCP_SERVER` | `identity.maintainer`, `identity.scope` |
| **domain expiry**: registration and expiry of namespace and maintainer email domains | `DOMAIN`, `SCOPE` (Maven `groupId`) | `identity.expired_domain` |
| **hallucination frequency**: how many models invented the name, for which task descriptions, and whether the name existed when it was harvested | `HALLUCINATED` | the hallucination check |

Facts are time-stamped, so a check can ask what was true when a dependency was first pinned, but
only from the time a collector first observed the entry. Some registries do not expose history;
then the fact is absent, and the check reports `unknown`. Where history is missing, a weaker fact
that every forge exposes can still confirm a check, and the finding says which was used: for
example, an owner account (or a namespace domain) **created after** the dependency was first
pinned is evidence of re-registration without any rename history.

## Scale and bundles

Some roles are large: npm alone has millions of names, and registered domains run to hundreds of
millions. So the lexicon is tiered:

- **In the daemon:** the full lexicon in SurrealDB, updated incrementally by collectors with a
  per-source watermark ([orchestration.md](orchestration.md)).
- **In a detection bundle:** compact, read-only snapshots of the scenario's class views. An **FST** (finite-state transducer, for
  example the `fst` crate) holds each existence role and its rank, and the tries hold the
  constraint vocabularies and protected names. The bundle also carries the kind-catalogue
  snapshot, the identity facts its confirm queries read, the exact-key maps and the ANN index over
  the protected names. A bundle checks existence with no database, and the
  snapshot version is part of the bundle version, so results stay deterministic. Existence in a
  bundle is as of the snapshot date, which every finding carries. A name published after it is
  absent, so checks that need fresh facts (a new public publish of an internal name, a new
  hallucination match) run against the daemon or a recently built bundle.
- **Domains** are kept to a ranked subset (top lists plus the scenario's own), not full zone files,
  unless the operator supplies licensed zone data. A domain absent from a subset is `unknown`, not
  `unregistered`.

## Provenance and safety

Every entry records its source and when it was first and last seen. A taught entry (an agent adding
a `KEYWORD` through MCP `propose`) is tagged as taught and held as a proposal until a reviewer
approves it; it reaches a detection bundle only through `promote`
([tokenizer.md](tokenizer.md#human-input), [mcp.md](mcp.md)). The lexicon never stores credentials or personal account data. The
`PERSON_*` roles hold only public name lists.

Names from a private registry, internal allowlists and the protected set are scenario data. They
live in a scenario-scoped layer that is never part of a shared view or another scenario's bundle,
and they are readable only with that scenario's capability. Existence and presence checks against
public registries use the local index or FST, never a per-name query to the public registry, so
checking an internal name does not disclose it.

A training query that reads the lexicon, like every training query
([data.md](data.md#a-training-set-is-a-query)), excludes the gold-set names (`gold_case`), the
held-out Birkbeck pairs and every scenario-scoped entry ([decisions](decisions.md) #35).

## Open questions

- Which registries to index in full first, and the refresh cadence for each.
- Licensing for zone files, top-site lists and CT-derived labels.
- Whether `KEYWORD` and `AFFIX_*` entries learned by the affix LM need human review before promotion.
- FST size budget per bundle, and whether bundles carry full existence roles or only a ranked
  top-N with a Bloom filter for the rest. A Bloom hit is only "maybe present", so it must read as
  `unknown`, never `registered`, or a real squat would drop off the pre-registration list.
- Where to get ownership and ref history for registries that do not expose it, and how often to
  refresh it.

## Related data

The tokenizer reads four more data tables beside the lexicon: split grammars, the role catalogue,
labelling rules and annotated parses. See
[extending the tokenizer with data](tokenizer.md#extending-the-tokenizer-with-data-and-human-input).

## See also

- [tokenizer.md](tokenizer.md): the roles the lexicon is organised by.
- [data.md](data.md): the rest of the L1 schema.
- [algorithms/](algorithms/README.md): the constraint tries built from it.
- [orchestration.md](orchestration.md): the collectors that keep it fresh.
- [detection.md](detection.md): existence checks and facts in `detect`.
