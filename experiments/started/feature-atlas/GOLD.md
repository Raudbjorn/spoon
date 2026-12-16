# Manual change-unit pilot

[gold.tsv](gold.tsv) labels 139 textual hunks from 26 public fork ranges.
The IDs correspond to the [prevalence sample](https://github.com/Raudbjorn/spoon/pull/170).
Each row also pins its own fork and two revisions. Select multi-hunk ranges
with both supporting changes and separable intents across five projects.
This purposive sample overrepresents small changes and tests.

I assigned labels by inspecting the diffs, before implementing a slicer.
This is a single AI-assisted annotation pass. No second annotator has
established agreement. Review the rationales before using it beyond this pilot.
The fixed 12 development and 14 evaluation ranges separate forks, not projects.
The evaluation rows were visible during annotation. Do not tune on them.

## Reconstructing labels

In a Git repository with both revisions available, run
`git diff --no-ext-diff --no-textconv --no-renames --diff-algorithm=myers -O/dev/null --default-prefix --no-color --inter-hunk-context=0 -U3 "$base" "$head"`.
Read textual hunk headers in order across files. Each position in the three
strings identifies the same hunk.

- **files** assigns a letter per file in diff order.
- **units** assigns a letter per independently reviewable intent within
  that fork. Include a test, declaration, fixture or documentation with the
  behavior it supports. Split independently useful changes even in one file.
  A question mark means mixed or shared evidence. A dash marks incidental noise.
- **roles** uses S for implementation, T for tests, C for CI or build config,
  D for documentation, G for generated edits, L for lockfiles and X for mixed.
  A role alone never disqualifies a hunk. For example, CI can be the main change.

Range 012 separates query statistics from a regex predicate. Range 400
excludes a document covering both routing telemetry and transcription.
Range 103 excludes an unrelated dependency refresh. Missing or unreadable
patches cannot be scored. Always report missing coverage separately.

## Evaluation contract

Run `python3 -m unittest test_score` and `python3 score.py` here.
An optional JSON file maps every three-digit ID to a list of predicted group
IDs in diff order. Use integers or nonblank strings. Include a prediction for every position, even excluded ones.
Use a fresh singleton ID for each abstention. The scorer rejects incomplete
coverage. Score grouping on labelled positions only, excluding question marks
and dashes. For a separate noise evaluation, treat a dash as positive,
a letter as negative, and skip question marks. Report TP, FP, FN and support.

For each hunk, B-cubed precision is the fraction of its predicted group in
its reference unit. Recall is the fraction of its reference unit in the
predicted group. Average each across hunks, then take their harmonic mean
for each fork. Macro-average across forks so one large patch cannot dominate.
The promotion criterion is evaluation F1 above the per-file baseline.
Also report the single-group result because most sampled forks are cohesive.

| Partition | Split | Forks | Precision | Recall | F1 |
| --- | --- | ---: | ---: | ---: | ---: |
| Single group | Development | 12 | 0.8375 | 1.0000 | 0.8900 |
| Per file | Development | 12 | 0.9722 | 0.4903 | 0.6069 |
| Single group | Evaluation | 14 | 0.8685 | 1.0000 | 0.9093 |
| Per file | Evaluation | 14 | 0.9534 | 0.4890 | 0.6259 |
