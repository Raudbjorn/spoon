# Hunk grouping pilot

The prototype clears the [per-file gate](https://github.com/Raudbjorn/spoon/issues/159)
by 0.1262 evaluation F1. Keeping each fork together still wins on this sample.
Offer experimental output only. Keep whole-fork ranking and default output unchanged.

| Partition | Split | Forks | B-cubed precision | Recall | F1 |
| --- | --- | ---: | ---: | ---: | ---: |
| Prototype | Development | 12 | 0.9306 | 0.7141 | 0.7596 |
| Prototype | Evaluation | 14 | 0.9724 | 0.6466 | 0.7521 |
| Per file | Evaluation | 14 | 0.9534 | 0.4890 | 0.6259 |
| Whole fork | Evaluation | 14 | 0.8685 | 1.0000 | 0.9093 |

All 139 annotated positions in 26 ranges received assignments. A single
Linux amd64 replay of prepared patches took 0.01 seconds and 7160 KiB peak
RSS, excluding Git, compilation and scoring. The small purposive sample,
single annotator and repeated projects limit generalization. The evaluation
labels were visible during annotation. No weights were tuned on replay.

Range 207 groups LFS methods with their tests. Range 400 separates the
transcription cleanup but splits telemetry across two units. In 407, same-file
weight incorrectly groups a removed platform build with a new one. Local
context is weak evidence when unrelated edits share one workflow file.

## Method

Visit hunks in supplied order. Same-file edits earn four points, reduced to
two for distinct recognized declarations. Matching declarations in the same
file add three. Test and implementation filenames with the same stem earn
four across files. Up to three common changed identifiers add two each.
Keep noise candidates apart from other kinds. Join the group with the
strongest minimum edge, breaking ties by earliest group. Require at least
four against every member to prevent chaining through a weak bridge.
Record the weakest link on insertion. Medium confidence requires at least
six on every insertion. All other units have low confidence. These are
heuristics, not calibrated probabilities. File order can affect assignments.

Work is capped at 256 hunks, 300 files, 64 KiB per patch and 2 MiB in
aggregate. Gaps remain explicit. No additional commits or files are fetched.

## Replay

Use the [gold annotations](https://github.com/Raudbjorn/spoon/pull/171)
and their documented diff settings. Put each textual diff at
`$root/$id/public.diff`. Keep the files outside the repository.
Run from this directory with the labels and scorer present.

```sh
go run replay.go "$root" <gold.tsv >"$root/predictions.json"
python3 score.py "$root/predictions.json"
```

Each row of predictions lists one-based unit numbers in source hunk order.
The replay stops on missing evidence or a file/hunk mismatch.
