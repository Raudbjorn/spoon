# Performance & Accuracy Improvement Avenues — Deep Research Report

> Historical research snapshot from July 2026. It describes the implementation and model choices at that time. See [current embedding backends](../../embedders.md) for supported options.

Date: 2026-07-21
Method: deep-research workflow (107 agents; 6 search angles, 24 sources fetched, 118 claims extracted, 25 verified with 3-vote adversarial verification: 23 confirmed, 2 refuted).
Scope: avenues NOT covered by the 2026-07-10 source-mining research (visibility envelope and network-rank bands already shipped; star/fork momentum snapshots a known gap).

## Ranked findings (accuracy gain per unit of implementation cost, cheapest first)

### 1. GitHub API: free cache revalidation via ETags — verified 3-0

Authenticated conditional requests (`If-None-Match` with a stored ETag) that return
HTTP 304 **do not count against the primary rate limit**. Spoon's cache layer can
revalidate fork/compare data at effectively zero primary-rate-limit cost.

> "Making a conditional request does not count against your primary rate limit if a
> 304 response is returned and the request was made while correctly authorized."
> — GitHub REST best-practices docs, verified live 2026-07-21.

**Critical constraint for spoon's round-robin multi-PAT dispatcher**: ETags are
token-specific (confirmed via github/docs#34689). Revalidation must be pinned to the
PAT that originally fetched each resource, or a full 200 (which counts) comes back.
The 304 exemption covers only the *primary* limit — not documented as exempt from
secondary limits.

Sources:
- https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api
- https://github.com/github/docs/issues/34689

### 2. GitHub API: secondary-rate-limit discipline for the dispatcher — verified 3-0

Directly implementable policy from primary docs (fetched 2026-07-21):

- GitHub officially advises **serial, not concurrent** requests to avoid secondary
  limits — limits track per authenticated user, so this constrains per-PAT
  parallelism even with multiple tokens.
- Retry policy: honor `retry-after` exactly; otherwise wait ≥1 minute, then
  exponential backoff on repeated secondary-limit failures.
- Budget ceiling: 5,000 req/hour primary per authenticated account; secondary
  limits (100 concurrent, ~900 points/min) can throttle bursts well before that.
- Caveat: the 15,000/hr figure applies to GitHub/OAuth Apps owned by Enterprise
  Cloud orgs — not to EC members' PATs.

Sources:
- https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api
- https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api

### 3. T3 novelty signal: per-fork distinctiveness via Rao's quadratic entropy — verified 3-0

Peer-reviewed (ASE 2023, Wang et al., "Fork Entropy", arxiv.org/pdf/2205.09931):
fork diversity quantified as Rao's quadratic entropy over per-fork file-modification
vectors (rows=forks, cols=lines changed per file) with Laplacian-kernel distance
`D = 1 - exp(-gamma * L1)`, bounded [0,1). Formal monotonicity proofs: adding a
redundant (distinctive) fork decreases (increases) entropy. Its Eq. 6 delta admits a
**per-fork distinctiveness score** (average distance to other forks vs population
mean) usable directly as a T3 novelty signal.

**Near-zero API cost**: verifier confirmed `internal/github/types.go` CompareResult
already carries `Files []FileChange` with per-file Additions/Deletions from the same
compare call that yields AheadBy/BehindBy.

Caveats: per-fork ranking is a sound algebraic extension of the paper's repo-level
metric, not directly validated by it; GitHub compare truncates the files array at
300 entries; distinctiveness measures *difference*, not merit.

### 4. Star-momentum signal must ship with anomaly filtering — verified 3-0

ICSE 2026 CMU/NCSU measurement study (StarScout, arxiv.org/abs/2412.13459):
~6 million suspected fake stars across GitHub metadata 2019-2024; fake stars have a
promotion effect only for <2 months, then become a net liability. GitHub deleted
~91% of flagged repos.

Implication: the planned star-momentum/velocity snapshots (the known gap from the
prior research) are **precisely the signal fake-star bursts inflate**. Ship the
momentum signal paired with anomaly- or decay-aware filtering, never raw.
Qualification: contamination concentrates in ~22,915 mostly short-lived
malware/spam repos, so it's skewed rather than uniform — spoon's percentile-band
scorer is partially insulated, but short-window velocity metrics are not.

### 5. Embedder upgrade, primary candidate: EmbeddingGemma-300M — verified 3-0 (x6 claims)

- 308M params, 768-dim output, 2048-token context (4x fast-bge-small's 512).
- Highest-ranking text-only multilingual embedder under 500M params on MTEB as of
  Sept 2025 (#1-under-500M claims on English and code leaderboards per its arXiv
  tech report, arxiv.org/abs/2509.20354).
- MRL-trained: truncate 768 → 512/256/128 dims without retraining.
- Official ONNX variants (fp32/q8/q4); Q8 at 768d shows minimal degradation
  (68.13 vs 68.36 fp32 MTEB EN v2 mean).

Caveats: ~9x larger than bge-small (33M) — real latency/memory cost. A claim
sourcing MTEB-v2 scores solely from the ONNX card was **refuted 0-3** (card mirrors
Google QAT-checkpoint numbers, not independent re-benchmarks of the ONNX
conversion). MRL truncation to 384 still requires re-embedding and does not
guarantee beating native-384 bge-small without benchmarking on spoon's corpus.

Sources: huggingface.co/blog/embeddinggemma, ai.google.dev/gemma/docs/embeddinggemma,
arxiv.org/abs/2509.20354, huggingface.co/onnx-community/embeddinggemma-300m-ONNX

### 6. Embedder upgrade, higher-accuracy alternative: Qwen3-Embedding-0.6B — verified 3-0 (x3)

- 32k-token context — whole-README embedding without truncation.
- MRL user-defined output dims 32-1024; **384 fits spoon's existing store width**.
- MTEB Multilingual 64.33 / MTEB English v2 70.70 mean — substantially above
  bge-small-class (~60-62).
- Costs: 600M params (~18x bge-small), requires instruction prefixes and last-token
  pooling. Vendor self-reported scores (MTEB publicly reproducible).
  Truncated-to-384 accuracy vs native-384 bge-small unbenchmarked.

Sources: huggingface.co/Qwen/Qwen3-Embedding-0.6B, arxiv.org/abs/2506.05176

### 7. Reranker: int8 static OpenVINO quantization of current model — verified 3-0 (x2)

sentence-transformers officially supports PyTorch/ONNX/OpenVINO backends for
CrossEncoder — spoon's OpenVINO bge-reranker-base path is framework-blessed. Its CPU
decision flowchart recommends `export_static_quantized_openvino_model`
("openvino-qint8") when minor quality degradation (~0.4% per the parallel embedder
docs) is acceptable. Exported int8 IR loads via spoon's existing OpenVINO C API path.

**Note**: no claims about successor rerankers (bge-reranker-v2-m3, mxbai-rerank,
Qwen3-Reranker, jina-reranker-v2) survived verification — model upgrade remains
unverified territory; quantize-the-current-model is the verified move.

Sources: sbert.net/docs/cross_encoder/usage/efficiency.html,
sbert.net/docs/sentence_transformer/usage/efficiency.html

### 8. SQLite vector search: brute-force is fine; ANN migration unjustified — verified 3-0 (x4)

sqlite-vec maintainer (Alex Garcia): brute-force degrades at ">1M with large
dimensions"; practical limit for latency-sensitive use "in the 100's of thousands"
(dimension/quantization-dependent). Even pathological fork networks (~100-250k
forks) sit an order of magnitude below spoon's problem size — in-Go brute-force
cosine over 384-dim vectors is not the bottleneck.

If the store grows: binary quantization (`vec_quantize_binary`) is the verified
lever — 32x storage reduction, ~5-10% quality loss on compatible models, 124ms vs
8.52s at 1M 3072-dim vectors. Caveat: the 5-10% figure assumes high-dim
quantization-friendly models with float rescoring — 384-dim vectors likely lose more.

A claim that sqlite-vec ANN remains unimplemented as of July 2026 was **refuted
0-3** (alpha DiskANN release exists) — brute-force-only is version-scoped to stable
releases.

Sources: alexgarcia.xyz/blog/2024/sqlite-vec-stable-release,
github.com/asg017/sqlite-vec/issues/25

## Refuted claims (0-3)

1. "EmbeddingGemma scores 68.36 EN / 68.76 Code on MTEB v2 per the ONNX card" —
   card mirrors Google QAT numbers; not independent ONNX-conversion benchmarks.
2. "sqlite-vec ANN unimplemented/research-stage as of July 2026" — alpha DiskANN
   release exists.

## Coverage gaps (angles that produced no surviving claims — unanswered, not negative)

- Reranker model successors (bge-reranker-v2-m3, mxbai-rerank, Qwen3-Reranker,
  jina-reranker-v2) at comparable int8 latency.
- ColBERT-style late interaction for short repo docs.
- GraphQL batching vs REST for fork enumeration + compare. (One extracted-but-
  unverified claim: GraphQL `ref.compare` only accepts qualified refs, not
  arbitrary SHAs — SHA-to-SHA ahead/behind needs REST.)
- Learning-to-rank / calibration vs the additive heat ladder.
- LLM-judge evaluation methodology for ranking without labels.

## Open questions for follow-up

1. Does EmbeddingGemma (or Qwen3-0.6B truncated to 384) actually beat
   fast-bge-small on a repo/README/code retrieval task representative of spoon's
   corpus? Internal eval on spoon's own data (existing eval harness) should settle
   it before paying the re-embed + 9-18x model-size cost.
2. Is GraphQL batching materially cheaper than REST for fork enumeration + compare,
   given GraphQL's separate point-based limit and no GraphQL equivalent of the
   compare endpoint's file-level detail?
3. Which lightweight reranker beats bge-reranker-base at comparable OpenVINO int8
   latency?
4. Can proxy labels (upstream merge events, fork sub-star accrual, StarScout-style
   anomaly flags) support a learning-to-rank or calibration layer over the additive
   heat ladder without hand-labeled data?

## Time-sensitivity and bias caveats

MTEB leaderboard positions are dated snapshots (EmbeddingGemma #1-under-500M "as of
Sept 2025"; Qwen3-8B #1 "as of June 2025") — likely surpassed by July 2026, though
size-scoped claims remain historically accurate. All embedding benchmarks are
vendor self-reported (mitigated by arXiv corroboration + MTEB reproducibility).
sqlite-vec thresholds are maintainer estimates, not hard benchmarks. The ETag
zero-cost benefit holds only under same-token revalidation. Per-fork entropy
ranking is algebraically sound but empirically unvalidated as an extension of the
repo-level metric.
