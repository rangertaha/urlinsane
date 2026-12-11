# Diagram style

All diagrams in this folder are hand-authored plain SVG — no build step. They share one visual
language so the set reads as a system:

- **Fonts:** the system UI stack (`-apple-system, Segoe UI, Roboto, Ubuntu, sans-serif`) and a mono
  stack for code (`ui-monospace, SFMono-Regular, Menlo, monospace`).
- **Palette** (via `currentColor` and a small set of named roles, each defined in the SVG's
  `<style>` and flipped under `@media (prefers-color-scheme: dark)` so they read in both themes):
  - `--ink` — text and default strokes
  - `--muted` — secondary strokes, grid, labels
  - `--surface` — node fill
  - `--neural` — neural (ANN) operators / model nodes (one hue)
  - `--data` — deterministic data-orchestration operators (a second hue)
  - `--accent` — the current request / highlighted path
- **Conventions:**
  - Neural operators are drawn with the `--neural` role; data operators with `--data`; the two are
    never the same colour, because the hybrid ANN+DAG split is the point.
  - Arrows show data/dependency direction. A dashed arrow is a feedback / active-learning edge.
  - Layer bands (L0–L6) always appear bottom-to-top, matching `architecture.md`.
- **Sizing:** `viewBox` set, no fixed pixel width, so each scales to its container.
