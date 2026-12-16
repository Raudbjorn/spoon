# Upstream declaration drift

Twenty of 24 comparisons showed an edit in the upstream declaration block
since the recorded fork merge base. The other four blocks were unchanged.
None required a rename match in the observed sample. This says how often
the target text changed. It does not predict whether a patch will apply,
compile or work correctly.

## Sample and results

Take each retained ID for the eleven named [hotspots](HOTSPOTS.md).
Exclude the two unnamed contexts. Each ID identifies a [public fork, base
and head](ranges.tsv). A fork with multiple anchors contributes multiple
comparisons. The two upstream targets were pinned on 2026-12-15.

- [google/go-github at ff7ebada](https://github.com/google/go-github/commit/ff7ebada8437b2dabbe4edb9600c370dd46e85a8)
- [hyparam/hyparquet at 19a6ee97](https://github.com/hyparam/hyparquet/commit/19a6ee9700df2cdb66cbd8223a708ffd62d1f46c)

| Manifest IDs | Upstream path at both ends | Declaration | Result for each ID |
| --- | --- | --- | --- |
| 204,210 | github/event.go | Event.ParsePayload | edited |
| 201,208 | github/github.go | Client | edited |
| 204,210 | github/messages_test.go | TestParseWebHook | edited |
| 003,004 | src/column.js | readColumn | edited |
| 003,004 | src/column.js | readPage | edited |
| 008,012 | src/query.js | parquetQuery | edited |
| 004,006 | src/read.js | parquetRead | edited |
| 004,006 | src/rowgroup.js | assembleAsync | edited |
| 001,003,004,006 | src/rowgroup.js | readRowGroup | edited |
| 004,012 | src/types.d.ts | ParquetQueryOperator | unchanged |
| 004,010 | src/utils.js | flatten | unchanged |

## Method and limits

Verify that the recorded base is an ancestor of the target. If the old
path has disappeared, check upstream Git rename evidence across the two
endpoints at 50% similarity before comparing blocks. A reported file
deletion counts as removed. Heavy rewrites can fall below Git's rename
threshold. A path that moved and reappeared between endpoints is also
invisible to this method. Fork-side renames do not enter the comparison.

Compare a unique top-level declaration ending its first line in an opening
brace through the next unindented closing brace. Count comment, formatting
and signature changes as edits, ignoring line endings. This narrow rule
fits the sampled layouts. It cannot establish semantic equivalence or
trace renamed symbols. A renamed file can be moved or moved+edited.
Missing or ambiguous declarations, incomplete history, Git warnings and
missing objects remain unresolved.

## Reproduce

Use local Git repositories named `go-github` and `hyparquet` under one
directory. Each must contain the pinned upstream target, its history back
to the relevant bases, and the blobs listed above at both endpoints.
The pilot used two public Git clones with an 8,000-commit depth limit,
no tags and a blob filter, then fetched 28 distinct required blobs in two
batches. Local packs occupied about 4 MiB total. Replay disables lazy fetch
and uses no forge APIs.

From this directory, set `upstreams` to the absolute path of the parent
directory containing the two prepared repositories. Replace the example
path below before running the offline replay.

```sh
upstreams=/path/to/prepared/repositories
python3 -m unittest test_drift test_hotspots test_prevalence
if test -d "$upstreams/go-github" && test -d "$upstreams/hyparquet"; then
    python3 drift.py "$upstreams" --budget 24
else
    echo "Set upstreams to the directory containing both repositories" >&2
fi
```

Output columns are manifest ID, upstream, base SHA, target SHA, original
path, declaration, outcome and target path. The default budget is zero and
performs no Git queries. Each enabled comparison makes at most five local Git
calls, each with a ten-second timeout. The observed 24 comparisons used 96
local calls. Output is flushed per row. An interrupted comparison marks
remaining rows cancelled. Rows beyond the budget stay out-of-budget.
