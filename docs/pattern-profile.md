# Pattern profiles (`--patterns`)

`spn forks list <repo> --patterns` adds a **pattern-language profile** to each
embedded fork: a reading of *what the fork's divergence is doing and how*, in
the vocabulary of Christopher Alexander's pattern languages — on top of (not
instead of) the heat score's *how much / how interesting*.

The premise (from *Notes on the Synthesis of Form*): a commit history is a
misfit-correction loop. A region that goes quiet after change is a
configuration whose forces resolved; fixes that keep re-erupting in the same
place mark forces still in conflict. The profile reads the fork's ahead-record
through that lens.

## What it emits

NDJSON gains a `patternProfile` object per fork; CSV gains
`pattern_force_pair`, `pattern_scale`, `pattern_aliveness`.

```json
"patternProfile": {
  "forcePairs": [{"name": "freshness-vs-correctness", "score": 0.41}],
  "forcePairMethod": "embedding",
  "seams": [{"dir": "internal/auth/", "share": 0.86, "centrality": 0.62, "centralityKnown": true}],
  "seamConcentration": 0.86,
  "scale": "subsystem",
  "scaleBasis": "centrality",
  "aliveness": {
    "verdict": "dead",
    "signals": ["2 re-erupting correction(s) and a fix-shaped tail (75%): the same misfit keeps re-lighting"],
    "fixTailRatio": 0.75,
    "reeruptionCount": 2,
    "revertCount": 0,
    "quietDays": 12
  },
  "misfits": [
    {"kind": "re-eruption", "evidence": "internal/auth/token.go corrected by 3 separate fix commits (ab12cd3, ef45ab1, 9c8d7e2)", "count": 3}
  ],
  "unavailable": ["upstream centrality unavailable (seam centrality and scale-by-centrality unavailable)"]
}
```

- **forcePairs** — the recurring tension the work pulls on, from a 12-pair
  anchor library (`generality-vs-legibility`, `throughput-vs-stability`,
  `security-vs-convenience`, …). Each pair names two pulls that genuinely
  oppose, so a match says *what conflict the fork is trying to resolve*, not
  merely what kind of change it is. With a semantic embedder
  (`--embedder-backend openvino`) classification is zero-shot against the
  anchor texts (`forcePairMethod: "embedding"`), and the score is the pair's
  **margin over the digest's mean anchor similarity** — dense encoders
  compress cosine ranges, so only discrimination above the digest's own
  baseline counts, and a digest equally close to every anchor matches none.
  On the builtin lexical embedder it falls back to a deterministic keyword
  lexicon (`"keyword"`, score = fraction of the pair's keywords hit).
  Scores are not comparable across methods.
- **seams / seamConcentration** — where the diff lands, by directory, with the
  upstream's centrality for that seam when available. High concentration means
  the work compresses onto one boundary (pattern-like); low means it smears.
  A seam the upstream's centrality table has never seen — typically a
  directory the fork itself created — is reported with
  `centralityKnown: false` and noted in `unavailable`, never as "known,
  zero". A fork whose dominant seam is new to the upstream is often the most
  interesting kind: it grew a place the upstream lacks.
- **scale** — `structure-defining` / `subsystem` / `local`, from the
  strongest *known* seam centrality (`scaleBasis: "centrality"`) — a change
  reaches as deep as its most central seam, even when most of its bulk lands
  in a new directory. When no seam has known centrality, breadth alone
  decides (`"breadth-only"` — trust accordingly).
- **aliveness** — `living` (corrections stopped and stayed stopped: no
  fix-shaped tail, no re-eruption, ≥30 quiet days), `dead` (re-erupting fixes,
  ≥2 reverts, or a record that ends mid-conflict), or
  `insufficient-evidence` (the default — fewer than 3 commits, or the signals
  needed were not observable). Every verdict carries the signals that decided
  it.
- **misfits** — falsifiable trouble signals with evidence: `re-eruption`
  (same path corrected by separate fix commits, with short SHAs),
  `recurring-fix-subject` (the path-level signal was unavailable; same
  normalized fix message recurring), `revert`.

## Honesty rules

Two rules govern every field, in this order:

1. **Evidence or silence.** Verdicts and misfits cite commits and paths.
   `insufficient-evidence` is a first-class result, not a failure.
2. **Absence is not zero.** A signal that could not be computed (no T2 data,
   no per-commit files, no commit timestamps, no upstream centrality, empty
   digest) is listed in `unavailable` with a reason. It never contributes a
   zero-valued claim, and `patternProfile` missing entirely means "analysis
   didn't run" — distinct from "ran and found nothing".

## The digest

Force-pair classification matches anchors against a per-fork digest built
from the richest material available, most discriminative first:

1. **README delta** — lines present in the fork's README but not the
   upstream's: the fork's own prose about what it changed, the closest
   natural-language match to the anchor texts. Empty for the many forks
   that never touch the README — which is itself signal.
2. **Commit subjects paired with their files** — when per-commit file lists
   were backfilled, each subject carries the files it touched
   (`fix race in refresh :: internal/auth/token.go`), giving the abstract
   pairs (generality-vs-legibility, autonomy-vs-coordination) something
   behavioral to bind to.
3. **The touched-path list**, filling the remaining budget.

When a `CommitFilesSource` is available (GitHub), the pipeline backfills
per-commit file lists for each pattern candidate — capped at the most
recent 20 ahead commits per fork, with the truncation recorded in
`unavailable`. The backfill is also what lets **path-level re-eruption**
fire in the aliveness verdict instead of the subject-level fallback.

## Cost and caching

Heuristics are free (they reuse T2 data already fetched). Force-pair
classification adds one embedding batch (12 anchors + one digest per
candidate). The per-commit backfill costs one REST call per ahead commit
per pattern candidate (≤ 20 per fork); the upstream README is fetched once
per run. A hard API error stops the backfill for the whole run rather than
hammering a failing endpoint. Profiles ride the cluster cache (schema v3),
so a cache hit restores them without re-embedding or re-fetching.
