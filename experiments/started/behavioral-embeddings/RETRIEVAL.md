# Same-intent PR retrieval

On this small sample, switching from lexical to local BGE recovered one more
target in the top five. Voyage recovered one more than BGE. Keep all three
options while testing real fork changes. These differences are too small to
justify retiring a backend.

## Frozen protocol

The benchmark reuses [the PR features](features.json) and
[53 pair judgments](judgments.json) from the behavioral panel. Each of the
27 positive pairs supplies a query (A) and a target (B). The 44 distinct B
records from **all** pairs form the PR candidate set. Three query IDs also
appear as candidates and are excluded from their own rankings. The judgments
do not exhaustively label all possible matches.

Two synthetic queries, adding and removing retries, share two opposing
candidate documents. The probes use the same index as the PRs. Their target
ranks are reported separately from the 27-query score.

- Use the first line of the stored `ForkFeatures.Commits` followed by the
  newline-separated `Paths`. Keep the first 160 UTF-8 bytes and drop an
  incomplete final character. Repeat with 64 bytes to measure sensitivity.
  No README, diff, PR identifier or relevance label enters the embedding.
- Fit lexical IDF once per limit across the 46 documents and 29 queries.
  Use the native passage and query interfaces for both dense models.
  Rank by cosine similarity with ties assigned the worst tied rank.
  No reranker is used.
- Hit@5 counts the queries whose designated target ranks 1 through 5.
  A missing input, incomplete response or invalid vector fails the condition.
  The command pins each input and judgment set by SHA-256 and prints all ranks.

| Bytes per item | Clipped items | SHA-256 of ordered corpus and targets |
| --- | --- | --- |
| 160 | 55/75 | `a429fb41c0564c429f5e2ac97e0ead609c33f79b68a64a6177d335a155cf5518` |
| 64 | 71/75 | `dee6301f1984d14493b3226ac3884f00c88600869d7a1633d07864ec29beaa3d` |

## Observed on Linux amd64, 2026-12-15

Each backend returned 75/75 vectors at both limits, with zero failed
conditions. Timings cover embedding and ranking. Peak RSS covers the entire
process across both limits including initialization, measured with GNU time.
These are single observations on a shared machine.

| Backend | Hit@5, 160 B | Hit@5, 64 B | Probe ranks, add/remove at both limits | Time, 160 B / 64 B | Peak RSS, KiB |
| --- | --- | --- | --- | --- | --- |
| Built-in lexical | 25/27 | 23/27 | 2 / 2 | 3.56 ms / 1.89 ms | 13,232 |
| FastEmbed BGE | 26/27 | 25/27 | 1 / 1 | 6.70 s / 5.80 s | 1,131,068 |
| Voyage | 27/27 | 27/27 | 1 / 1 | 21.39 s / 7.61 s | 21,004 |

At 64 bytes lexical recovered both previous misses but lost four other
targets. BGE recovered one and lost two. This sensitivity to text selection
matters alongside model choice. Both dense models put the requested direction
first on both probes. Two synthetic examples give no population estimate.

- Lexical used `builtin-lexical-v1`. Keep it for inexpensive local triage.
- BGE used `fastembed:fast-bge-small-en-v1.5:maxlen=512:prompts=bge`
  with ONNX Runtime 1.29.0. Model SHA-256 was
  `20e3bd678b8e67a722f151f3ee1e3827fc3f230839c0d57c025a3753cefa6b2e`.
  Keep it available for offline semantic retrieval when memory allows.
  Both local runs incurred zero service charges.
- Voyage used `voyage:voyage-code-3:dim=1024:input_type=qd`. The hosted
  model alias does not pin internal weights. With an empty experiment cache
  the service reported 3,594 tokens across both limits, with 146 cache misses
  and four hits. At the [published rate](https://www.mongodb.com/docs/voyageai/management/billing/)
  of USD 0.18 per million tokens, estimated cost was USD 0.000647 before
  credits. Actual billing was not checked. Keep it opt-in for workloads that
  permit remote processing.

Before retirement, require replicated paired results on independent fork
networks with a replacement that preserves retrieval quality at matched
coverage, improves operational cost and satisfies the same offline or
privacy requirements. These results measure recovery of known PR pairs in a
small curated pool. They do not measure full-patch retrieval, change-unit
decomposition or reliability on unseen repositories.

## Reproduce

Run from this directory with CGO enabled. Use an empty dedicated
`XDG_CACHE_HOME` for a cold Voyage run. Repeating with the same cache may
replace paid inference with cached responses and change timings.

```sh
go test .
bin=$(mktemp -d)/retrieval
go build -o "$bin" .
/usr/bin/time -v "$bin" -backend lexical
```

FastEmbed requires ONNX Runtime and may download the default model on
first use. Voyage sends the public fixture excerpts to its default API and
may incur charges. It uses Spoon's configured credentials and a separate
`spoon/experiments/retrieval/responses.db` under the user cache directory.
The command refuses Voyage runs when `TURSO_DATABASE_URL` is set so the
benchmark never attaches a remote replica. The following two runs are optional.

```sh
/usr/bin/time -v "$bin" -backend fastembed
/usr/bin/time -v "$bin" -backend voyage -allow-paid
```
