# Performance / Accuracy Program — Run Manifest & Evidence Envelope (W0.1, v2)

This package implements the W0.1 deliverable from the Spoon
performance/accuracy program plan: a machine-readable run manifest
schema, a validator, an opaque AuthID generator and credential scanner,
and a deterministic harness that writes the manifest atomically.

It is **not** the production CLI; it is an experiment-only harness
under `experiments/started/`.

## Layout

```
performance-accuracy-program/
├── README.md                          (this file)
├── examples/
│   └── manifest.template.json         checked-in template, no measured evidence
├── manifest/                          schema + validator (v2)
│   ├── schema.go
│   └── schema_test.go
├── identity/                          random opaque AuthID + credential scanner
│   ├── opaque.go
│   └── opaque_test.go
└── harness/                           deterministic run-manifest writer
    ├── harness.go
    ├── harness_test.go
    └── acceptance_test.go             binding real-seam determinism proof
```

## W0.1 v2 corrections (post-review)

The first cut conflated several W1.x concerns into W0.1. v2
restricts scope:

- **No persisted identity registry, no slot-derived IDs.** The
  `identity` package provides only `NewAuthID` (random
  `crypto/rand`) and `ScanForCredentialMaterial`. The slot-bound
  HMAC-ID generator was removed; that belongs to W1.2.
- **Tokenizer is a first-class record.** `TokenizerRecord` carries
  its own repository, immutable revision, and artifact hashes so
  two runs with different tokenizers produce different deterministic
  hashes.
- **Query/passage prefixes are encoded unconditionally.** No
  `omitempty` — an explicitly frozen empty prefix must be visible.
- **Strict artifact validation.** Both legacy and non-legacy branches
  require non-empty, uniquely named artifacts with 64-char hex
  SHA-256s and non-negative byte counts. Legacy is restricted to a
  small allowlist of BGE/OpenVINO repositories.
- **Coverage is a partition.** `totalCandidates` and
  `successfulRows` are derived from the union of
  `FrozenInputs.CandidateOrder`, `RankedCandidates`, `FailureRows`,
  and `MissingRows`. Unknown IDs and duplicates are rejected.
- **Top-level `FailedRows` mirrors the coverage ledger** (attempted
  failures + missing rows). Render builds it from both; the
  validator compares candidate IDs.
- **`DeterministicHash` returns `(string, error)`.** NaN/Inf scores
  are rejected at validation time.
- **All runtime/transport fields are required.** GPU uses a typed
  enum (`none`, `intel-arc-a770`, `amd-radeon-rx`, `nvidia`,
  `other`); absent hardware is `gpu: "none"`. API/cache/endpoint
  families are validated enums.
- **Real collection seam.** The binding acceptance test in
  `harness/acceptance_test.go` reads fixture bytes from a temp file,
  hashes them with `HashFixture`, runs a deterministic scorer twice,
  hashes in-memory model/tokenizer bytes with `HashArtifactBytes`,
  and asserts hash + ranking byte-equality across two runs plus a
  mutation case that changes the fixture bytes.

## Auth identity model (W0.1 v2)

`identity.NewAuthID()` returns 16 bytes of `crypto/rand` encoded as
32 lowercase hex characters. The ID is uniform-random and carries
no semantic content. AuthID persistence and per-slot rotation belong
to W1.2.

`identity.ScanForCredentialMaterial` catches known GitHub PAT
prefixes (`ghp_` / `gho_` / `ghu_` / `ghs_` / `ghr_` /
`github_pat_`), HTTP `Bearer` / `Basic` schemes, and login-as-suffix
patterns (e.g. `…-svnbjrn-stable`). The manifest validator also calls
it before accepting any opaque ID.

## Legacy artifact exemption (narrow)

Legacy BGE/OpenVINO artifacts predate revision manifests. To admit a
legacy baseline without guessing a historical revision:

```json
{
  "model": {
    "repository": "BAAI/bge-small-en-v1.5",
    "sourceRevisionUnavailable": true,
    "legacyIdentity": "BGE-small-2024Q1",
    "artifacts": [
      {
        "name": "model.onnx",
        "sha256": "...",
        "bytes": 1024,
        "sourceRevisionUnavailable": true
      }
    ]
  }
}
```

`sourceRevisionUnavailable=true` is allowed only for repositories in
`manifest.LegacyOnlyRepositories`. Any other model claiming legacy
status is rejected. Every newly acquired artifact must additionally
carry an immutable upstream revision.

## Determinism contract

The harness's `Render` + `MarshalCanonical` + `DeterministicHash`
together guarantee:

1. Two runs with identical deterministic inputs and identical
   measurements emit byte-equal JSON.
2. `DeterministicHash(m)` ignores every nondeterministic measurement
   (wall time, p50/p95, RSS/VRAM) so timings can vary freely.
3. `RankedCandidates` are sorted by score desc, then ID asc.
4. Coverage failure rows are sorted by (candidate ID, kind, score,
   detail) before encoding.
5. Missing rows are sorted by candidate ID.
6. `ModuleVersions` map ordering is normalized (sorted keys) so
   `DeterministicHash` is invariant to map-iteration order.

## Usage

```go
in := harness.Inputs{ ... }
measurements := manifest.Measurements{ ... }
m, err := harness.Render(in, measurements)
if err != nil { return err }
hash, err := harness.DeterministicHash(m)
path, err := harness.Write("runs", "baseline.json", in, measurements)
```

See `examples/manifest.template.json` for the full shape.

## Tests

The three packages contain 67 targeted tests. Run them with:

```sh
go test -count=1 \
  ./experiments/started/performance-accuracy-program/manifest/ \
  ./experiments/started/performance-accuracy-program/identity/ \
  ./experiments/started/performance-accuracy-program/harness/
```

The committed `examples/manifest.template.json` is **template only**;
no measured evidence is included. The placeholder SHA-256 values
(`1111…1111`, `2222…2222`) are documented in this README and in
each test fixture and are not real artifact hashes.
