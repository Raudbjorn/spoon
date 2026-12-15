# Which upstream contexts recur across sampled forks?

Thirteen contexts appeared in at least two retained forks, eleven with a
candidate declaration name. The largest count was four for `readRowGroup`.
These are counts of matching Git headers. A header can refer to nearby
code and gives no evidence on its own that two forks implemented the same
feature.

## Coverage

Use the [pilot sample and selection limits](README.md). The 69 verified
ranges represent 69 distinct public forks. The original eleven unavailable
ranges remain outside these counts. A failed history check, missing author
or unavailable patch during replay goes into the unknown column. Context and
label coverage count retained forks contributing at least one such item.

| Upstream | Sample | Unknown | Related | Retained | Context | Label |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| hyparam/hyparquet | 16 | 0 | 1 | 15 | 15 | 14 |
| pop-os/firmware-manager | 15 | 0 | 0 | 15 | 2 | 0 |
| google/go-github | 15 | 0 | 0 | 15 | 13 | 13 |
| stablyai/orca | 12 | 0 | 0 | 12 | 5 | 3 |
| ggml-org/llama.cpp | 11 | 0 | 0 | 11 | 7 | 0 |
| Total | 69 | 0 | 1 | 68 | 42 | 30 |

## Recurrent contexts

Each ID in the last columns identifies a [manifest row](ranges.tsv) with
the public fork, merge base and fork head. Raw counts include all verified
forks. Retained counts use the pilot's manifest order within each upstream.
A shared ahead commit or normalized author email with **any** earlier
verified row, including an excluded row, excludes a later row. This catches
some inherited work while missing rewritten history or aliases. It can
suppress independent work by the same author. The proxy cannot prove that
contributors worked independently.

| Project | Old path | Candidate | Raw | Retained | Retained IDs | Related IDs |
| --- | --- | --- | ---: | ---: | --- | --- |
| go-github | github/event.go | Event.ParsePayload | 2 | 2 | 204,210 | - |
| go-github | github/github.go | Client | 2 | 2 | 201,208 | - |
| go-github | github/messages.go | unnamed context | 2 | 2 | 204,210 | - |
| go-github | github/messages_test.go | TestParseWebHook | 2 | 2 | 204,210 | - |
| hyparquet | src/column.js | readColumn | 2 | 2 | 003,004 | - |
| hyparquet | src/column.js | readPage | 2 | 2 | 003,004 | - |
| hyparquet | src/query.js | parquetQuery | 2 | 2 | 008,012 | - |
| hyparquet | src/read.js | parquetRead | 2 | 2 | 004,006 | - |
| hyparquet | src/rowgroup.js | assembleAsync | 2 | 2 | 004,006 | - |
| hyparquet | src/rowgroup.js | readRowGroup | 5 | 4 | 001,003,004,006 | 002 |
| hyparquet | src/types.d.ts | ParquetQueryOperator | 2 | 2 | 004,012 | - |
| hyparquet | src/utils.js | flatten | 2 | 2 | 004,010 | - |
| hyparquet | test/read.test.js | unnamed context | 2 | 2 | 003,006 | - |

Group once per fork by upstream, old path and **exact trimmed context**.
Retain separate keys for different headers even if their displayed names
match. Identical contexts at different bases remain hypotheses about the
same location. For this snapshot each shared header matched a unique line
prefix in its respective base file. None of these counts certify symbol
identity through edits, moves or overloads.

The optional display names recognize a small subset of Go, JS and TS
declaration forms. The thirteen labels, including two unknowns, matched
`unidiff.AnchorFor` on the attribution branch at 3ca99d00 in a separate
check. This does not establish parity outside that sample.

## Replay

From this directory with [the prepared local repositories](README.md#reproduction),
run the following offline commands. The first output block shows project,
sample, unknown, related, context and label counts. The second lists rows
with raw counts of two or more in the table's column order.

```sh
python3 -m unittest test_prevalence test_hotspots
python3 hotspots.py "$root"
```
