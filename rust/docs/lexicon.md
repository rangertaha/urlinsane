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
  `CHART`, `MODULE` and `BUCKET` for their classes; `SUFFIX`, `SLD` and `SUBDOMAIN` for `Domain`, and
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

## Schema

One table of entries and one of facts, so a new role is data, not a schema change.

- **`lex`**: `{ role, value, class?, registry?, language?, script?, source, first_seen, last_seen,
  version }`, unique on `(role, value, class, registry, language)`. An empty `class`, `registry` or
  `language` puts the entry in a broader layer.
- **`lex_view`**: one saved query per class (and registry) that resolves the layers. This is what the
  networks, tries and bundles read.
- **`lex_fact`**: per-entry facts as typed values. For example, rank and download count for a
  `PACKAGE`; registration cost, open or restricted registration, and abuse rate for a `SUFFIX`;
  frequency for a `KEYWORD`; maintainers and first-published date for a `PACKAGE`.
- **Relations.** `lex ->protects-> lex` (a scenario's protected entry), `lex ->part_of-> lex` (`co.uk`
  under `uk`), and `name ->has_token-> lex` linking parsed name trees to the entries their tokens
  match.
- **Indexes.** `(class, role, value)` for exact lookup; a prefix index for trie builds; the existing vector
  index on names for similarity.

The existing `package` table (registry metadata) becomes the `PACKAGE` role plus its facts. There
are no separate vocabulary tables: every vocabulary is a view over `lex`.

## How the engine uses it

- **The tagger.** Each character gets **gazetteer features**: for each role, whether the span it is
  in matches a lexicon entry (begin, inside, end). This is the standard NER technique, and it is
  what lets the tagger call `secure` a `KEYWORD` and `dateutil` a `CORE`. The weak labels that train
  the tagger come from the same matches ([tokenizer.md](tokenizer.md#training-data)).
- **Constraint tries.** A trie is a **query over the lexicon**, like a training set: for example,
  `SUFFIX where section = 'icann'`, or `KEYWORD where class = 'Domain' and freq > k`. The trie and
  the query's result hash are frozen into the bundle ([algorithms/](algorithms/README.md)).
- **The protected-name trie.** Built from `CORE` entries the scenario protects, per registry.
- **Existence.** Every generated candidate and every corrected target is checked against `PACKAGE`,
  `DOMAIN`, `IMAGE`, `EXTENSION`, `MODEL` and the other existence roles:
  - `generate` marks each variant `registered` or `unregistered`. Unregistered likely squats are the
    pre-registration list.
  - `detect` uses it both ways. A dependency that exists and corrects to a different, protected name
    is a squat candidate. A correction to a name that does not exist is discarded.
  - The **identity filter** drops variants that the registry treats as the same name (PyPI
    `my_lib` = `my-lib`).
- **Context.** Facts about the matched entries (a suffix's cost, a package's age, its download gap
  against the target) join `Context` and the metadata signals in `detect`.
- **Analysis.** Queries such as "new `PACKAGE` entries this week whose tokens include a protected
  `CORE` and a `KEYWORD`" are graph queries over the lexicon and the name trees. They power `watch`.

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
| **registry presence**: which registries hold the name, public or private, first seen on each | `PACKAGE`, `IMAGE`, `EXTENSION`, … | `identity.registry` (dependency confusion), `identity.mirror` |
| **ownership history**: owner renames, deletions, transfers, re-registrations | `REPOSITORY`, `SCOPE`, `CI_ACTION`, `MODEL` | `identity.owner_rename` (repojacking), `identity.scope` |
| **ref history**: tags and where they pointed, when they moved, digests | `CI_ACTION`, `IMAGE`, `MODEL` | `identity.ref` |
| **link facts**: repository and homepage links, and whether the repository links back | `PACKAGE`, `EXTENSION`, `MODEL` | `identity.link` (starjacking) |
| **maintainers and publishers**, with verification status | `PACKAGE`, `EXTENSION`, `MODEL`, `MCP_SERVER` | `identity.maintainer` |
| **domain expiry**: registration and expiry of namespace and maintainer email domains | `DOMAIN`, `SCOPE` (Maven `groupId`) | `identity.expired_domain` |
| **hallucination frequency**: how many models invented the name, for which task descriptions | the per-ecosystem hallucination view | the hallucination check |

Facts are time-stamped, so a check can ask what was true when a dependency was first pinned. Some
registries do not expose history; then the fact is absent, and the check reports `unknown`.

## Scale and bundles

Some roles are large: npm alone has millions of names, and registered domains run to hundreds of
millions. So the lexicon is tiered:

- **In the daemon:** the full lexicon in SurrealDB, updated incrementally by collectors with a
  per-source watermark ([orchestration.md](orchestration.md)).
- **In a detection bundle:** compact, read-only snapshots of the scenario's class views. An **FST** (finite-state transducer, for
  example the `fst` crate) holds each existence role and its rank, and the tries hold the
  constraint vocabularies and protected names. A bundle checks existence with no database, and the
  snapshot version is part of the bundle version, so results stay deterministic.
- **Domains** are kept to a ranked subset (top lists plus the scenario's own), not full zone files,
  unless the operator supplies licensed zone data.

## Provenance and safety

Every entry records its source and when it was first and last seen. A taught entry (an agent adding
a `KEYWORD` through MCP `propose`) is tagged as taught and held as a proposal until a reviewer
approves it; it reaches a detection bundle only through `promote`
([tokenizer.md](tokenizer.md#human-input), [mcp.md](mcp.md)). The lexicon never stores credentials or personal account data. The
`PERSON_*` roles hold only public name lists.

## Open questions

- Which registries to index in full first, and the refresh cadence for each.
- Licensing for zone files, top-site lists and CT-derived labels.
- Whether `KEYWORD` and `AFFIX_*` entries learned by the affix LM need human review before promotion.
- FST size budget per bundle, and whether bundles carry full existence roles or only a ranked
  top-N with a Bloom filter for the rest.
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
