# Pattern profiles

Run `spn forks list owner/repo --tier 2 --patterns --no-embed` to inspect
the themes, directories and repeated fixes in each fork's divergence.
The option adds `patternProfile` alongside the existing `profile` field in
NDJSON. In CSV it appends `pattern_force_pair` (the strongest match),
`pattern_scale` and `pattern_aliveness`. Omit `--patterns` to keep the default
schema. Use NDJSON to see the evidence and any gaps in `unavailable`.

Profiles use the current run clock and available comparisons. They work
with `--no-cluster`, including on a single fork. Requesting profiles buffers
the results for batched classification. Heat, shortlist scores and cluster
assignments do not use the profiles. No profile is persisted.

## Change themes

`forcePairs` lists up to three possible design tensions, such as
`freshness-vs-correctness` for work on cache invalidation and stale reads.
The digest takes up to 1,800 bytes of root README additions, distinct
non-merge subjects with up to six available paths per commit, then touched
paths. The README portion is capped at 700 bytes and comes from the
compared branch's patch. Cached comparisons may lack patch text.

| forcePairMethod | Match rule | Score |
|---|---|---|
| keyword | At least two distinct keyword substrings in the lowercased digest | Fraction of that pair's keywords found |
| embedding | Cosine of at least 0.25 and margin of at least 0.02 | Cosine minus the mean across all 12 anchors |

Compare scores only within the same method. An absent method means there
was no usable digest. An absent list with a method means no theme matched.
When local FastEmbed is active, classification embeds the anchors and up
to 128 digests at a time. With `--no-embed`, an unavailable runtime or a
failed batch, classification uses keywords. The profile stage adds no
forge or Voyage requests.

## Where the work lands

`seams` lists the three directories with the most changed lines, grouped
at most two levels deep. Root files use `./`. A change with no line count,
such as a rename, has weight one. `seamConcentration` is the largest share.
If the file list was capped, the profile omits shares and scale.

`scale` considers all directories, including those outside the display
limit. For a GitHub.com root seed, the profile can reuse cached directory
centrality with a matching host. Older entries without host metadata
are ignored. Within a displayed seam the profile takes the strongest
positive score of the touched files' exact parent directories. Missing
parents appear in `unavailable` even for a partly known seam. A positive maximum of at least 0.5 gives `structure-defining`,
at least 0.15 gives `subsystem`, and lower positive values give `local`.
The `centralityKnown` flag distinguishes missing values. Without positive
centrality, including with `--full-mdg` because its cache lacks file
mappings, `scaleBasis` is `breadth-only`. Five or more directories give
`subsystem` unless all are peripheral paths such as docs or tests.
Otherwise the scale is `local`.

## Correction history

`aliveness.verdict` describes how the ahead commits end. These heuristics
cannot establish whether a project is maintained or a fix succeeded.
They use English fix and revert terms in commit subjects and sort by
timestamp. The tail covers up to four recent commits.

- `insufficient-evidence` applies if the comparison, subjects, timestamps or
  full ahead history are missing, fewer than three commits are available,
  or neither of the other rules applies.
- `dead` indicates at least two reverts, recurring corrections with fixes
  in at least half the tail, or at least 75% fixes followed by 60 quiet days.
- `living` indicates at most 25% fixes in the tail, at least 30 quiet days,
  no reverts and no observed recurring correction.

`misfits` gives evidence for reverts and recurring corrections. With
files for all fixes, two fixes to one path count as recurring if separated
by a non-fix commit or at least seven days. Otherwise the profile checks
for repeated normalized fix subjects and flags the weaker evidence.
Use `--commit-files` to request file attribution within the shared
`--commit-file-budget` (100 commits by default).
