# Feature Atlas pilot

## Is there enough recurring work to investigate?

Proceed with a **bounded hotspot and candidate matching experiment**. Two
networks had recurring contexts. Keep drift descriptive on those candidates.
Defer composition until manual inspection finds complementary implementations.
A matching header could reflect opposite edits or an incidental nearby line.
Three networks yielded no repeated contexts in this small sample.

### Network denominators

These historical public-project exports count one row per listed fork.
Compared means the export contains a divergence record. Ahead means a positive
ahead count. MNA+ counts ahead forks with positive weighted net additions,
a deliberately narrow proxy for substantive divergence. It misses deletion-only
fixes and can include documentation and setup changes. Every other ahead record
omitted MNA, so these are lower bounds. Branch counts reflect explicit
non-default branch flags among comparisons. Older exports may omit those flags.

| Upstream | UTC date | Export SHA256 prefix | Listed | Compared | Branch | Ahead | MNA+ |
| --- | --- | --- | ---: | ---: | ---: | ---: | ---: |
| hyparam/hyparquet | 2026-08-29 | eccce97e762b | 47 | 47 | 16 | 27 | 26 |
| pop-os/firmware-manager | 2026-10-06 | 88c0e8e3345c | 42 | 42 | 14 | 21 | 19 |
| google/go-github | 2026-10-06 | debd4aa3385e | 2498 | 2497 | 20 | 213 | 159 |
| stablyai/orca | 2026-08-21 | 8909fca1fc95 | 2973 | 2902 | 0 | 143 | 137 |
| ggml-org/llama.cpp | 2026-09-26 | 1f76d25571ec | 20358 | 2119 | 0 | 497 | 459 |

Treat unexamined forks as unknown. In particular, the llama.cpp comparisons
cover only about a tenth of listed forks. These exports record selected
branches and cannot establish activity across every branch. Raw exports
remain private. The aggregate counts above are historical observations.

### Public revision sample

Take the first 16 MNA+ rows in export order per project with both SHAs,
1-11 commits ahead, 1-10 changed files and at most 400 added plus deleted
lines. This favors small, highly ranked changes. Of 80 attempted ranges, 69
passed public fetch and history checks. The 11 unavailable or inconsistent
ranges are unknown and excluded from [the manifest](ranges.tsv).

Within a project keep the first range and skip later ranges sharing an
ahead commit or author email with an earlier verified range. Alias changes
and cherry-picks can evade this proxy, while common contributors can
suppress independent work. The analysis retains no contact details.

Count an anchor once per retained fork using the exact old path and trimmed
Git hunk context. Exclude new files and the documentation, CI, generated and
dependency patterns in [the counter](prevalence.py). These approximate
anchors include tests and can miss moved declarations. Shared means at least
two retained forks touch the same anchor within one project.

| Upstream | Verified | Related | Retained | With contexts | Distinct anchors | Shared |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| hyparquet | 16 | 1 | 15 | 15 | 54 | 9 |
| firmware-manager | 15 | 0 | 15 | 2 | 4 | 0 |
| go-github | 15 | 0 | 15 | 13 | 70 | 4 |
| orca | 12 | 0 | 12 | 5 | 14 | 0 |
| llama.cpp | 11 | 0 | 11 | 7 | 41 | 0 |

### Reproduction

Use Python 3.11+ and Git with `--no-lazy-fetch`. From this directory, supply
a directory of bare Git repositories named by the three-digit manifest ID.
For each public row fetch the head from its fork at depth `ahead + 1` and
include both trees and the changed blobs. For example, for a single row
with shell variables taken from the manifest, run

```sh
git init --bare "$root/$id"
git -C "$root/$id" fetch --no-tags --depth="$((ahead + 1))" "https://github.com/$fork.git" "$head"
```

Use a bounded sample and check disk space before fetching large repositories.
The pilot used partial clones and materialized changed blobs with
`git diff --no-renames "$base" "$head"`. No sampled code needs to run.
Run the following offline checks after preparation.

```sh
python3 -m unittest test_prevalence
python3 prevalence.py "$root"
```

The columns are upstream, sample, unknown, related, retained, with context,
distinct and shared. Unknown includes missing objects, missing author
information and history failures. The original 69 verified ranges had no
unknowns on replay. Public forks or revisions may later disappear.
