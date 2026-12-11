# How data flows through the engine

Every request takes the same path: **parse → edit → judge**. `generate`, `detect`, `correct`,
`predict` and training differ only in the edit direction, the decoding constraints, and what the
judge stage does with the result (see [architecture.md](architecture.md#one-pipeline-for-every-task)).
The example below is a `detect` request: *is `python-dateuti1-cli` a likely variant of a protected
name?*

![End-to-end data flow through the engine](diagrams/dataflow.svg)

## The path, step by step

1. **Request in.** A `urlinsane` client or an MCP agent submits a name, or a manifest full of them.
2. **Backend / proto.** The request crosses the `Backend` boundary, either to the `urlinsaned`
   daemon or to an in-process pinned **bundle** (CI and offline). The code path is the same.
3. **Kernel.** The planner compiles the request into a **DAG** of typed operators. The scheduler runs
   it in topological order with parallel fan-out, dispatching each node to its module **by
   capability** over the bus. Operators never mutate shared state.
4. **Parse.**
   - `canonicalise` *(data)*: Unicode normalisation, punycode, registry rules. The original
     characters are kept, and the confusable skeleton goes in a separate field.
   - `split` *(data)*: the syntax rules define exactly: registry `pypi:`, scope, labels, public
     suffix.
   - `build entity` *(data)*: the entity record (registry, namespace, owner, ref, links,
     maintainers) from the manifest and the lexicon. Every name, exact or not, goes on to the
     identity checks and the hallucination-set lookup
     ([detection](detection.md#identity-level-checks)).
   - `drop exact` *(data)*: exact matches of a protected name and allowlisted names leave the
     string branch here and are never flagged as string variants
     ([detection](detection.md#never-flagged)). "Exact" compares registry identity (for example
     PyPI PEP 503), never the confusable skeleton or a Unicode, case or zero-width fold.
   - `tokenize · tag · parse` *(neural)*: the class trunk's parse heads give the **name tree**:
     `AFFIX_ECO(python)` · `CORE(date util)` [`dateuti1`] · `AFFIX_ROLE(cli)`.
5. **Edit (correction direction).** Two branches run in parallel:
   - `correct` *(neural)*: the class editor, in the correction direction, beam-searches structure
     edits, then leaf edits through the lexical experts. The intended name is constrained to a
     **trie of the protected names** for the registry. Output:
     `python-dateutil`, kind `namespace.affix` + `visual.homoglyph`, log-prob −0.4.
   - `backstop` *(neural + data)*: ANN retrieval over the confusability embedding, plus the exact
     structural keys (affix strip, separator skeleton, token bag, numerals to digits). It adds any
     target the beam missed.
6. **Judge.**
   - `merge targets` *(data)*: union and dedupe the candidate targets.
   - `forward check` *(neural)*: the editor in the typo direction scores
     `P(python-dateuti1-cli | python-dateutil, kind, context)`. When the two directions agree, the
     evidence is strong.
   - `intent` *(neural)*: an inserted `AFFIX_ROLE` plus a homoglyph in `CORE` leans intentional.
   - `tree diff` *(data)*: the smallest edit script between the two trees, kept as evidence with
     the library patterns that match it (`pattern match`).
   - `fact check` *(data)*: each identity edit the editor proposed is confirmed against the
     lexicon's facts, or dropped; a missing fact gives `unknown`, not `clean`. Separately, every
     active identity kind's `confirm_query` runs in a parallel branch on **every** entity record,
     exact and allowlisted names included, so identity checks never depend on this string branch
     ([kernel.md](kernel.md#the-hybrid-anndag-execution-model)).
   - `metadata + policy` *(data)*: download gap, package age, install scripts, maintainer change,
     then per-scenario thresholds, severities and allowlists.
   - `emit` *(data)*: a finding with structured evidence → SARIF, JSON or an exit code.
7. **The store, on the daemon.** L1 (SurrealDB) **feeds** the plan with `Context`, the protected set,
   the tries and the embeddings, and **receives** the finding, the name trees and a `signal` record.
   The signal links the finding to the decision that produced it, which closes the learning loop
   (see [orchestration](orchestration.md)). A pinned bundle has no store: it reads its frozen
   snapshots instead and writes nothing.

## The same path for other tasks

- **`generate`:** parse → editor in the **typo** direction (structure templates, then leaf edits,
  open or trie-constrained per kind, plus pattern rules) → reassemble → identity filter → char-LM rank → top N.
- **`correct`:** parse → editor in the correction direction, **open** (no protected trie) → rank.
- **`predict`:** parse → editor with the name's **history of edit scripts** as source → next edits
  → reassemble → rank.
- **`train`:** the teacher and observed pairs are parsed into tree pairs and fed to both directions
  with teacher forcing.

## Why it looks like this

- **One pipeline, two types.** Every task is parse → edit → judge over `NameTree` and `Edit`, so
  the engine stays small and every result explains itself as an edit script.
- **Neural and data operators interleave** in one plan, which is the hybrid ANN+DAG model. Learned
  steps (parse, edit, score) and deterministic steps (split, tries, policy) sit side by side.
- **The store participates in the dataflow.** Context, tries and candidates flow in; findings,
  trees and signals flow out.

**See also:** [kernel](kernel.md) · [detection](detection.md) · [networks](networks.md) ·
[tokenizer](tokenizer.md) · [data](data.md) · [orchestration](orchestration.md)
