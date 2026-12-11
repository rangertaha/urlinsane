# Collection and orchestration

Collection in urlinsane-rs is **continuous and bidirectional**. New data flows in, becomes training
signal and refreshed context; and the models direct collection back toward where they are uncertain
or risk is high. This document covers the collectors, the scheduler and job queue, the lifecycle
pipeline, and the closed loop in both directions.

![The collection and learning loop](diagrams/data-and-loop.svg)

## Collectors

Each data source is a **collector** behind one trait:

```rust
Collector::collect(&Context) -> Stream<Record>
```

There is one collector per source — registry sync, the Go teacher export, human-correction mining,
new-publish feeds, online lookups, agent feedback, and the **lexicon sources** (registry name
indexes, the PSL, top-site lists, CT logs, word lists) that keep each role of the
[lexicon](lexicon.md) fresh. Each collector declares its **cadence** and
**rate limits**, and stamps every record with **provenance** (origin, time, source tier) so taught
and collected data can be weighted and audited downstream.

### Teachers and simulators

Every **teacher** is a collector too ([data.md](data.md#l0--teachers)): the Go export, other open
tools, real-attack feeds (OSV `MAL-`, registry takedowns), LLM harvesting and the **channel
simulators** (touch, swipe, voice, OCR, transliteration, Unicode folds). A teacher collector also
carries a manifest and a licence record, and stamps each pair with its teacher. Simulators run
**offline only**: they produce training pairs for the experts and are never on the request path.
LLM harvesting sends only synthetic task descriptions, never customer prompts.

**Existence collectors** come with each class: a new class (a VS Code extension, a Hugging Face
model, an S3 bucket) brings the collector that fills its existence role and its facts in the
[lexicon](lexicon.md).

## Scheduler and job queue

Orchestration is backed by a SurrealDB-backed **`job`** table plus a **worker pool** with retries and
backoff. It runs **embedded in the daemon** (`urlinsaned`) or is driven externally by **cron / CI**.
One or many workers can share a single remote store, so collection and training scale out without
changing the model.

## The lifecycle pipeline

A model is produced by a fixed chain of stages, each a **recorded job**:

```
collect → ingest [dedupe / normalise / provenance] → build-set [L1 query]
        → mine [patterns, keyboard priors] → train → embed [candidate index] → evaluate [gold set, coverage cells, benchmarks]
        → bundle [candidate] → shadow → promote [publish bundle, swap live index]
```

`mine` runs after each ingest, over the build-set. It aligns those pairs with the live trunk's alignment
head (the candidate is not trained yet); on the very first run there is no live trunk, so teacher
pairs are aligned by their known algorithm labels and observed pairs by plain edit-distance
alignment, and mines the recurring correct → incorrect fragments at
every level (char, keystroke, chord, token, structure, identity) into `pattern` records, and
refreshes the `keyboard_prior` slip weights ([keyboard.md](keyboard.md#weighting-slips-from-known-typos)).
It reads only the build-set, so it follows the training query's exclusions: public pairs and the
public target and kind of confirmed findings only, never test-split, Birkbeck or gold-set pairs,
and never private names ([data.md](data.md#a-training-set-is-a-query)). It runs before `train` because patterns are expert
features and the priors weight the teacher's pairs. Patterns of `experimental` kinds are masked
like the kinds, and the candidate bundle freezes the pattern snapshot it was trained with
([decisions](decisions.md) #37).

The candidate's embeddings are computed before `evaluate`, because detect recall depends on the
ANN backstop, and the bundle that runs in shadow is the one `promote` publishes, byte for byte.

Because every stage is a recorded job, **every model traces to the exact inputs and code** that
produced it: the build-set query and data hash, the training job, the evaluation result, and the
promotion.

### Incrementality

Collectors are **incremental** — each keeps a **per-source watermark** so it only fetches what is new
— and **idempotent**, so re-running a stage or replaying from a watermark never duplicates data.

## Periodic, not per-event

The loop is **periodic retrain-and-promote, not per-event online learning**. New data or rising model
uncertainty do not mutate a live model; they **trigger a retrain job** that yields a **candidate
bundle**, which is then **gated and promoted**. Serving stays reproducible while the loop keeps
improving the candidates behind it.

## The closed loop, both directions

**Forward.** New observed typos, synced registry data, confirmed lookups and agent feedback become
**training signal** and **refreshed context** (popularity, target set, embeddings). The pipeline
turns them into a candidate model, and promotion makes the promoted model and its embedding index
live in L1. Names from private manifests and internal registries never become signal; only the
public target and kind of a confirmed finding do.

**Backward (active learning).** The models drive collection: **uncertainty** and **coverage gaps**
schedule **targeted collection** of the names and languages where the models are weakest, and
**confirmed findings** feed back as signal. A **`signal`** record links each collected item to the
model decision that prompted it, so the loop is auditable end to end.

## Coverage-driven collection

The **coverage matrix** ([coverage.md](coverage.md#the-coverage-matrix)) points the backward loop.
The cells are the active and experimental kinds × their classes × their resources, so an empty
cell exists before it has data. Each `evaluate` job updates its cells `(class, kind, resource)`,
and the scheduler reads them:

- **Empty cell** (no pairs): schedule the cell's simulator or collector, for example the voice
  simulator for `(Package@pypi, voice.mishearing, en)`.
- **Weak cell** (data, but low recall or correction accuracy): raise **review items** for its
  least certain names and ask for **gold-set candidates**, so people and agents label where it
  matters. A candidate joins the frozen gold set only after sign-off.
- **Simulator-only cell**: schedule observed or real-attack collection. A simulator alone cannot
  make its kind active.

The scheduler splits the collection budget across cells by the scenario's priorities and each cell's
gap, so a growing catalogue does not starve the flagship classes.

## Kind lifecycle

Kinds are rows of the `kind` table, and they move through the same gates as models. A new kind
starts **`experimental`**: its token is in the editor's vocabulary and it is trained at a low
sampling weight, but serving masks it out, so it never reaches a pinned bundle's findings. `evaluate` reports its cells, per teacher. When its cells pass the gold-set gate
and have observed or real-attack data as well as simulator data, **`promote` makes it `active`**.
A kind that stops earning its place is **`retired`**: it is masked out from the next promote on,
and its token id is never reused; its rows and pairs stay for audit.

## Performance in the loop

Every request records a `run` and its `op_span`s ([performance.md](performance.md)). Before
`promote`, a candidate bundle runs in **shadow** beside the live one on the same inputs, and the
differences are stored as `shadow_diff` rows for review. Shadow inputs are sampled live requests
held under the same capture rules as any run, plus the fixed benchmark and gold inputs. The benchmark
gate rejects a candidate that regresses latency or throughput past its budget.

## See also

- [data.md](data.md) — the L0 / L0b sources and the L1 SurrealDB schema these jobs read and write.
- [detection.md](detection.md) — how confirmed findings close the loop as signal.
- [deployment.md](deployment.md) — the daemon that hosts the scheduler, and bundle mode for serving.
- [coverage.md](coverage.md) — the kind catalogue, teachers and the coverage matrix.
- [performance.md](performance.md) — runs, spans, benchmarks and shadow runs.
