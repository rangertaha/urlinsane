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

## Scheduler and job queue

Orchestration is backed by a SurrealDB-backed **`job`** table plus a **worker pool** with retries and
backoff. It runs **embedded in the daemon** (`urlinsaned`) or is driven externally by **cron / CI**.
One or many workers can share a single remote store, so collection and training scale out without
changing the model.

## The lifecycle pipeline

A model is produced by a fixed chain of stages, each a **recorded job**:

```
collect → ingest [dedupe / normalise / provenance] → build-set [L1 query]
        → train → evaluate → promote → recompute embeddings
```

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
turns them into a candidate model, and promotion writes the promoted model and fresh embeddings back
into L1.

**Backward (active learning).** The models drive collection: **uncertainty** and **coverage gaps**
schedule **targeted collection** of the names and languages where the models are weakest, and
**confirmed findings** feed back as signal. A **`signal`** record links each collected item to the
model decision that prompted it, so the loop is auditable end to end.

## See also

- [data.md](data.md) — the L0 / L0b sources and the L1 SurrealDB schema these jobs read and write.
- [detection.md](detection.md) — how confirmed findings close the loop as signal.
- [deployment.md](deployment.md) — the daemon that hosts the scheduler, and bundle mode for serving.
