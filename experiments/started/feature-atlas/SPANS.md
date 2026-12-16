# Go declaration and call experiment

**Keep header context as tentative evidence. Defer production parsing.**
The [slicer](SLICER.md) often names a neighboring declaration. Spans fix
many of those names but leave the same grouping errors. Syntactic calls
repair one split at a substantial cost in source and allocations.

## Why try spans

The eight Go ranges in the [manual pilot](GOLD.md) contain 34 hunks from
one upstream. In 203, the header names `TestSearchService_Repositories`
above a new `TestSearchService_Topics`. In 214 it names
`SCIMUserRole.GetType` above a new `SearchOptions.GetAdvancedSearch`.
In 213 the context still names the list operation while three other
methods are added. Range 203 split one reference unit into three groups,
214 into two. The wrong names alone cannot establish why.

Compare each header with the set of top-level declarations intersecting
changed lines on either side. A hit means membership, even if the hunk
touches several names. These are structural checks against Go syntax.
The intent annotations are independent of the name check.

| Split | Hunks | Header present | Hit | Only name hit | One AST name | Multiple | None |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Development | 21 | 17 | 9 | 8 | 17 | 3 | 1 |
| Evaluation | 13 | 8 | 3 | 3 | 5 | 8 | 0 |
| Total | 34 | 25 | 12 | 11 | 22 | 11 | 1 |

Thirteen recognized headers miss every touched declaration. Nine hunks
lack a recognized header. A unique span supplies 22 names compared with
11 headers matching the sole name. The other 12 hunks require abstention
under a single-name rule. Calls leave these coverage counts unchanged.

## Paired grouping results

Use the same files, order and weights throughout. The control runs
`atlas.Slice`. Parse both revisions with `go/parser` for the second pass.
Map removed lines to the base and added lines to the head using physical
positions. Count functions, receiver-qualified methods, type specs and
named values. Exclude leading comments and imports. In memory, encode
each unique name as a synthetic header preserving within-file equality.
Clear the context for zero or multiple names. The slicer ignores added-file
headers. Every added file here has only one hunk.

For the final pass, join groups if a changed line containing a call's opening
parenthesis refers to a unique function or method spelling in the same
revision, directory and package across the changed files. Require a single
target hunk. Treat selectors separately from bare calls. This exploratory
join permits transitive links across the original grouping boundaries.

| Variant | Dev precision | Recall | F1 | Eval precision | Recall | F1 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Headers | 1.0000 | 0.6670 | 0.7849 | 1.0000 | 0.7150 | 0.7990 |
| Spans | 1.0000 | 0.6670 | 0.7849 | 1.0000 | 0.7150 | 0.7990 |
| Spans and calls | 1.0000 | 0.6670 | 0.7849 | 1.0000 | 0.7950 | 0.8690 |

Macro B-cubed over four ranges per split. Only 203 changes. The new
Topics method calls the search helper and its test calls Topics, joining
two groups. The generated accessors remain separate. Every evaluation
range has one reference unit, so a single group would score 1.0000.
This sample gives little evidence about the risk of merging unrelated
work. All four evaluation forks were visible in earlier experiments.

## Cost and limits

One Linux amd64 Go 1.27.5 benchmark with three schedulable CPUs. One
operation replays all eight ranges from memory, including hunk validation
and the experimental header rewrite when applicable. Bytes measure
cumulative allocation per operation. Peak live memory, Git reads and
network time are outside the measurement.

| Variant | ms/op | Allocated bytes/op | Additional blob reads | Additional source bytes |
| --- | ---: | ---: | ---: | ---: |
| Headers | 1.47 | 622,378 | 0 | 0 |
| Spans | 208.96 | 100,676,538 | 47 | 8,987,527 |
| Spans and calls | 257.09 | 108,386,702 | 47 | 8,987,527 |

The diffs total 44,195 bytes. Source counts are uncompressed local reads
for both sides of every changed file where present, including generated
accessors. Actual transfers would depend on caching and object availability.
A missing or unparsable side stops the replay. The synthetic regression
checks a deleted declaration, ambiguous methods and unavailable source.
A partial checkout can hide competing methods. Selectors can refer to
imports, interfaces or promoted methods. Shadowing and build constraints
also need type and package information. Before adopting this, test more
multi-intent projects with local source and audit false joins. Retain
tentative headers with explicit gaps whenever a side is unavailable.

## JavaScript and TypeScript

Defer both languages. JavaScript spans could help with nested callbacks
and functions assigned to variables. TypeScript also needs signatures,
overloads and a distinction between type-only and runtime changes.
The vendored tree-sitter binding includes the Python grammar only. Adding
JavaScript and TypeScript/TSX requires native grammar sources, maintenance
of version compatibility, vendor preservation and separate fixture coverage.
Parsing alone would still leave dynamic dispatch and re-exports ambiguous.
Keep header and filename evidence with unknown symbols on misses. Revisit
each language after measuring its own errors on mixed-intent ranges.

## Reproduce

From this directory, set `ATLAS_STUDY` to an absolute directory containing
trusted local Git repositories at `$ATLAS_STUDY/<id>` for the eight 2xx rows
of `gold.tsv`. Each must already contain both pinned revisions and objects.
The test disables lazy fetching and runs no code from the sampled projects.
Each Git command has a ten-second timeout and a four MiB output limit.

```sh
export GOMAXPROCS=3
go test -v -count=1 -bench BenchmarkGoSpanStudy -benchmem -benchtime=2s . >"$ATLAS_STUDY/spans.log" &&
python3 - "$ATLAS_STUDY/spans.log" <<'PY'
import json, re, sys
from pathlib import Path
import score

rows = [r for r in score.gold() if r["id"].startswith("2")]
log = Path(sys.argv[1]).read_text()
predictions = re.findall(r"predictions (\w+) (.+)", log)
assert [mode for mode, _ in predictions] == ["headers", "spans", "calls"]
for mode, data in predictions:
    score.report(rows, mode, score.validate(json.loads(data)))
PY
```

Review the log's `audit` lines for the header, membership check, distinct
name count and single-name assignment of each hunk. The offline study
and benchmark skip unless the local root is supplied.
