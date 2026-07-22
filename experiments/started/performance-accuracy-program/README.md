# Performance / Accuracy Program — Run Manifest & Evidence Envelope (W0.1)

This package implements the W0.1 deliverable from the Spoon
performance/accuracy program plan: a machine-readable run manifest and
evidence envelope, with validation, determinism, and credential-leak
protection. It is **not** the production CLI; it is a small
experimental harness under `experiments/started/`.

## Layout

```
performance-accuracy-program/
├── README.md                          (this file)
├── examples/
│   └── manifest.template.json         checked-in template, no measured evidence
├── manifest/                          schema + validator
│   ├── schema.go
│   └── schema_test.go
├── identity/                          opaque AuthID + credential scanner
│   ├── opaque.go
│   └── opaque_test.go
└── harness/                           deterministic run-manifest writer
    ├── harness.go
    └── harness_test.go
```

## What the manifest captures

Every required field from W0.1 §"Task W0.1":

- **Provenance:** research SHA, Git HEAD, dirty paths, Go/module
  versions.
- **Model identity:** repository + immutable upstream revision (or
  `sourceRevisionUnavailable: true` for legacy artifacts), per-artifact
  SHA-256, dimension, precision, output tensor/rank, normalization,
  prompt prefixes, context, truncation policy.
- **Runtime snapshot:** host OS/kernel, CPU, GPU, Go/Python runtime,
  batch size, cold/warm state, concurrency.
- **Frozen inputs:** source fixture hashes, candidate ordering, RNG
  seed.
- **GitHub transport:** API version, auth class (`anonymous` /
  `gh-default` / `opaque`), endpoint family, cache state.
- **Measurements:** wall time, p50/p95, peak RSS/VRAM, artifact
  download bytes, coverage ledger, every failure row.

Two fields that previously lived in production code paths are now
*not* allowed inside the manifest:

- PATs, token hashes, reversible fingerprints, GitHub logins.
- "Dropped" failure rows — a missing-candidate that wasn't recorded
  as a FailureRow / MissingRow fails validation.

## Determinism contract

The harness's `Render` + `MarshalCanonical` + `DeterministicHash`
together guarantee:

1. Two runs with identical deterministic inputs and identical
   measurements emit byte-equal JSON.
2. `DeterministicHash(m)` ignores every nondeterministic measurement
   (wall time, p50/p95, RSS/VRAM) so timings can vary freely.
3. `RankedCandidates` are sorted by score desc, then ID asc.
4. `FailedRows` / `MissingRows` are sorted by candidate ID before
   encoding.
5. `ModuleVersions` map ordering is normalized (sorted keys) so
   `DeterministicHash` is invariant to map-iteration order.

## Auth identity model

`identity.NewAuthID()` returns 16 bytes of `crypto/rand` encoded as
32 lowercase hex characters. `identity.AuthIDForSlot(slot)` binds the
ID to a `SlotFingerprint{ConfigFingerprint, SlotIndex, SlotCount}` via
domain-separated HMAC-SHA256:

- same fingerprint & slot → same ID (stable across reads);
- rotated fingerprint → new ID;
- reordered slot → new ID.

`identity.ScanForCredentialMaterial` catches `ghp_` / `gho_` / `ghu_`
/ `ghs_` / `ghr_` / `github_pat_` prefixes, `Bearer` / `Basic`
schemes, and login-as-suffix patterns (e.g. `…-svnbjrn-stable`). The
manifest validator also calls it before accepting any opaque ID.

## Legacy artifact exemption

Legacy BGE/OpenVINO artifacts predate revision manifests. To admit a
legacy baseline without guessing a historical revision:

```json
{
  "model": {
    "sourceRevisionUnavailable": true,
    "legacyIdentity": "BGE-small-2024Q1",
    "artifacts": [
      {
        "name": "model.onnx",
        "sha256": "...",
        "bytes": 1048576,
        "sourceRevisionUnavailable": true
      }
    ]
  }
}
```

Every newly acquired artifact must additionally carry an immutable
upstream revision. Lack of a historical revision is *disclosed*, not
*guessed*.

## Usage

```go
m, err := harness.Render(harness.Inputs{...}, manifest.Measurements{...})
if err != nil {
    return err
}
hash := harness.DeterministicHash(m)
path, err := harness.Write("runs", "baseline.json", in, m)
```

See `examples/manifest.template.json` for the full shape.

## Tests

The three packages contain 41 targeted tests covering schema
validation, determinism, legacy-artifact identity, immutable-revision
enforcement, credential-leak rejection, failure-row retention, JSON
round-trip, and module-version map ordering. Run them with:

```sh
go test -count=1 \
  ./experiments/started/performance-accuracy-program/manifest/ \
  ./experiments/started/performance-accuracy-program/identity/ \
  ./experiments/started/performance-accuracy-program/harness/
```

The committed `examples/manifest.template.json` is **template only**;
no measured evidence is included. Real run envelopes are produced by
later W0.x tasks and must be re-checked against this validator at
write time.