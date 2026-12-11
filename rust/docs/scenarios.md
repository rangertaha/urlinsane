# Scenarios: one generic engine

urlinsane-rs is a **generic confusable-name engine**. It learns, generates, predicts and
detects *variants of any named string*, and is agnostic to what the strings actually are. A
package name, a domain, a username, a container image and a password mutation are all just
named strings to the core; the engine works the same way on each:

- **Forward** — generate the likely typos of a protected name, to find or pre-register them.
- **Inverse** — given a name, correct it to what it was probably meant to be,
  `P(kind, intended | observed, context)`, against the protected names, then check forward with
  `P(variant | target, context)`. This is detection.
- **Temporal** — given a name's history of variants over time, predict the next ones.

A **scenario** layers onto that engine as a **declarative bundle**. It is config, not code. A
scenario supplies six things and nothing else:

| Part | What it declares |
| --- | --- |
| **Classes** | which string classes are in play (e.g. `Package`, `Domain`), the protected set, and for a new class its split grammar, roles, lexicon view and seed names ([tokenizer.md](tokenizer.md#what-each-extension-costs)) |
| **Data sources** | which collectors feed it (registry sync, whois, profile feeds, …) |
| **Context features** | what the models condition on (ecosystem, target set, co-occurring deps, script) |
| **Task** | `generate`, `detect` or `predict` |
| **Policy** | thresholds, severities, allowlists, `--fail-on` — tunable without retraining |
| **Gold set** | the frozen positives/hard-negatives that gate promotion |

Because a scenario is declarative, **adding one is config plus maybe a collector — never an
engine change.** The kernel, the L2 networks, the L3 lexical experts, the L4 class models and the L5
services are shared and unchanged across every scenario. `--scenario <name>` selects the bundle
at the interface; the engine underneath is identical.

![Engine and scenarios](diagrams/scenarios.svg)

## The flagship and its siblings

**Supply-chain attack detection is the flagship scenario.** It protects dependency names across
ecosystems: it classes names as `Package`, `Repository`, `ContainerImage` and `CiAction`, syncs
popular names and metadata from registries, detects confusable dependencies in manifests and
lockfiles, and gates CI with `--fail-on`. Its gold set pairs known-bad advisories (e.g. OSV
`MAL-`) against popular-but-legit lookalikes.

Three further scenarios ride the same core:

- **Domain / brand protection** — `Domain`, `Email`, `Entity`; whois/DNS/zone sources; generate
  candidate squats to pre-register or block, and detect lookalike registrations.
- **Username monitoring** — `Username`, `ProfileName`, `PersonName`; profile feeds; detect and
  `watch` for impersonation of a protected handle.
- **Defensive credential hygiene (gated)** — the `Credential` class; trains **only on public
  breach corpora**; `predict` next likely password mutations for blocking/reset on
  operator-controlled accounts. It is **capability-gated**, requires an explicit authorisation
  acknowledgement, never targets a named individual, and is absent from the default
  supply-chain build. See the guardrails in [temporal prediction](temporal.md#credential-application-gated-scoped).

## String classes

The engine's class catalogue — any scenario draws from this set:

- **`Package`** — per-registry rules (npm scopes, PyPI PEP 503, Go module paths, Maven
  `group:artifact`).
- **`Repository`** — `owner/name`.
- **`ContainerImage`** — registry/repository/tag.
- **`CiAction`** — `owner/action@ref`.
- **`Domain`** — labels + public suffix.
- **`Username`** — handles.
- **`Email`** — `local@domain`.
- **`ProfileName`** — display names.
- **`PersonName`** — human names.
- **`Id`** — opaque identifiers.
- **`Credential`** — password-mutation patterns (**gated**).
- **`Entity`** — the fallback for anything unclassed.

Each class owns its own split grammar, roles, lexicon view and reassembly, and its own trunk and
editor trained on its slice of the variant graph. Canonicalisation, registry rules included, stays
the one audited kernel module. The supply-chain classes come first.

## Serving and reproducibility

Policy is separate from the model: a scenario's thresholds, severities, allowlists and
`--fail-on` are declarative and auditable, tunable without retraining. Promotion of a candidate
model may never regress the scenario's frozen gold set.

## See also

- [architecture.md](architecture.md) — the layers and crate layout the engine is built from.
- [detection.md](detection.md) — how the flagship supply-chain detection works end to end.
- [deployment.md](deployment.md) — picking a scenario and a backend at the interface.
