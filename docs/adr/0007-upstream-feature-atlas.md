# ADR 0007: Upstream Feature Atlas schema and embedder boundary

**Status**: Accepted
**Date**: 2026-12-16
**Deciders**: Spoon core maintainers

## Context

[#152](https://github.com/Raudbjorn/spoon/issues/152) already decided that whole-fork ranking stays, change units are opt-in, and cluster ids, lineage rows, and embedding vectors are not change units. [#212](https://github.com/Raudbjorn/spoon/issues/212) freezes the document later atlas issues emit.

v0 already ships. `spn forks list --change-units` emits `changeUnits.version = "v0"` from `internal/app/forks/change_units.go` (`ChangeUnits`). These tests pin that shape and must keep passing without a new flag: `TestChangeUnitsOutput`, `TestChangeUnitsRejectCSV`, `TestRelatedChangeUnitsUseComparisonBaseline`. `docs/superpowers/skills/using-spn-forks/SKILL.md` already tells agents to read `complete` and `unknown` before counting.

The November redesign draws `cmd/spoon/ (alias: spn)` as a target topology (`docs/archive/plans/2026-11-03-unified-architecture-redesign.md`). Shipped code is two binaries, one pipeline, output shape only (`AGENTS.md`). This ADR does not collapse them.

## Decision

**Accept the recommended disposition. Do not add a second pipeline, and do not delete an embedder in this wave.**

1. **Command.** `spn forks list --view=atlas` originally emitted one JSON document, `schema_version: "atlas.v1"`. Default NDJSON and CSV stay as they are. `--change-units` keeps emitting v0 until a later CLI issue has a compatibility fixture. There is no `spn atlas` command and no `spn synthesize` subcommand. Naming and PR drafts stay in the skill. The TUI gains no atlas view and no merger view.

   Amendment (2026-12-19): `spn forks list --view=atlas` now emits the `atlas.v2` NDJSON ledger (`internal/atlas/ledger.go`, `WriteLedger`) by default. Pass `--view=atlas --format=json` to emit the single `atlas.v1` JSON document described below (`cmd/spn/atlas_view.go`). `--view=digest` and `--view=html` emit human-readable projections of the same clusters.
2. **Embedders.** Atlas acquisition and the Stage 0 handoff call neither fastembed nor Voyage. `embedder.backend` remains `fastembed` only, with lexical `embed.LocalEmbedder` as the fallback. Voyage stays the optional search and rerank sibling. Slice-level embedding is not a global fork join. A later issue may use one local embedder inside a single anchor bucket, and only if the lexical signature cannot split it. Surfaces that stay until that later issue explicitly removes them: `embedder.backend`, `embedder.voyage`, `--no-embed`, `--no-voyage`, `SPOON_NO_VOYAGE`, `docs/embedders.md`, `.codex/agents/spoon-embedding-runtime.toml`.
3. **Stage 0 handoff.** A deterministic list of at most `DefaultSurvivorCap` (50) surviving forks. Each entry has a lineage root when the provider returned one. Empty means unknown. Do not substitute the seed. Ranking and embeddings are not part of the handoff. A truncated compare is unavailable, not a complete tree.

## Schema

Types live in `internal/atlas/schema.go`. The snapshot is `internal/atlas/testdata/atlas.v1.json`, which exercises every required `atlas.v1` JSON field across `Document`, `ChangeUnit`, `FileOp`, `FileSpan`, `Anchor`, `CandidateFeature`, `CompositeFeature`, and `MissingExtensionPoint` (while `atlas.Gap` keys stay pinned by the v0 and partial-document tests). A rename of any required field on those types fails the snapshot test.

`atlas.Gap` keeps its v0 JSON names (`path`, `reason`, `skippedFiles`). Every other atlas.v1 field is snake_case. Do not retag `Gap`. That would change v0.

Unknown is omission, not a zero. A nil pointer or nil slice (`omitzero`) means not computed and is omitted; an empty non-nil slice was computed and found nothing and serializes as `[]`. `null` on a blob sha means the path is absent on that side, and `FileOp.UnmarshalJSON` preserves that distinction from an omitted key on decode. An added file has a null base blob and no synthesized base span. `has_tests`, `patch_lines`, `patch_truncated`, `mdg_centrality`, `independent_source_count`, `needs_review`, `mdg_coupled`, and `divergent_intent` are pointers so a real zero or `false` is not confused with "not filled". Required id arrays (`unit_ids`, `member_ids`) and computed-empty document sections always serialize as `[]`, never `null`. `Document.complete` is derived at marshal time from `IsComplete()` (all four document sections non-nil and `unknown` empty), not frozen at `NewDocument` construction.

`unit_id` is `UnitID`. It is the lowercase hex SHA-256 of one compact UTF-8 JSON line terminated by a single `\n` (as written by Go's `json.Encoder.Encode` with `SetEscapeHTML(false)`): keys in exact order `slicer_version`, `fork_id`, `merge_base_sha`, `head_sha`, `file_ops`, `file_spans`. Both `file_ops` and `file_spans` are encoded individually with `SetEscapeHTML(false)` (no HTML escaping of `<`, `>`, `&`, no trailing newline) and sorted in raw UTF-8 byte order (`bytes.Compare`) before being placed into the line; nil and empty slices both encode as `[]`. All string fields must be valid UTF-8 and every non-nil `BlobSHA` must be valid (`AbsentBlob()` or non-empty SHA); `UnitID` returns an error rather than panicking or collapsing distinct invalid UTF-8 paths to U+FFFD. Anchors are not in the hash. Two slices with empty anchors and different file ops must not collide. A slicer change bumps `slicer_version` and therefore the id.

`slice_containment` is `exact_commit_scoped`, `ast_sliced_clean`, or `entangled_shared_glue`. It is not mrgr's `LocalizationStatus` (`exact`, `ambiguous`, `unsupported-binary`, `unsupported-structural`). That enum describes diff3 conflict regions after replay. Spoon does not emit it. Default Git conflict style does not yield exact regions. Opting into `diff3` is a different replay baseline and is mrgr's choice.

`replay_status` is `clean`, `conflicted`, `unrelated`, `unsupported-custom-driver`, `error`, or `unavailable`. `unavailable` means spoon did not run merge-tree. It is not `clean` and not `error`. `hunk_disjoint` is not a status. Path overlap is a metric, not proof that a merge is clean. `mdg_coupled` is a separate boolean. Spoon does not classify boilerplate overlap and does not run a build.

`patch_preview` is capped at `PreviewLineCap` (80) changed lines and may set `patch_truncated`. `patch_payload` is the uncapped object a merger replays: the unit's own hunks under `git apply` headers (`/dev/null` for added and deleted files, `rename from`/`rename to` for renames), or absent when the forge sent no patch. `patch_oid` hashes the raw forge patches so exact duplicates match across forks. A preview is never the replayed object; `spn forks compose` refuses a unit without `patch_payload`.

Classification stays the v0 kinds (`source`, `test`, `docs`, `ci`, `vendored`, `lockfile`, `generated`, `formatting`, `unknown`). Do not add `feature` or `bugfix` here. A Git hunk header is an anchor of kind `header`, not a symbol.

## Merger handoff

Spoon stays deterministic through conflict extraction. No LLM, no sandbox, no semantic resolution. Spoon does not build or test fork code on its own.

Amendment (2026-12-18): `spn forks arena --run <command>` is the one exception, and only when the caller passes `--run`. Each candidate patch is applied in a detached temporary worktree of the caller's HEAD and the command runs there through `sh -c`. Because the patch is untrusted fork content that can rewrite build and test scripts, the command gets only `PATH` from the caller, plus a temporary `HOME`/`TMPDIR`, so tokens such as `GITHUB_TOKEN` do not reach it. It runs under a per-candidate timeout (`--timeout`, default 10m) that kills its process group, keeps only the last 64 KiB of output, and the worktree is removed even on timeout or interrupt. This is not a sandbox: the command can still read files the user can read and reach the network. Without `--run`, `arena` is the `git apply --check` preflight and runs nothing.

A later issue may write a content-addressed manifest with `schema_version: "spoon-merge-bundle.v1"`. That manifest is not a mrgr `CorpusRecordV2`. A corpus record is an enumerated two-parent merge commit. A fork tip against upstream HEAD is a synthetic pair, and the manifest must say so. It carries both parent object ids, every merge-base, nullable stage object ids, conflict paths, the automatic tree id, raw `git --version`, and the command `git merge-tree --write-tree --messages -z P1 P2` when spoon ran it. It does not store source text. It does not pass an explicit merge-base. An external merge driver is quarantined, not executed.

## Consequences

- Later atlas issues implement this ADR. They do not invent a second document or a 4-state merge lattice.
- Default `spn forks list` output does not change.
- Embedder deletion is a separate decision. This ADR does not authorize it.
- `cmd/spoon` and `cmd/spn` remain two binaries until a later ADR collapses them.

## Falsifiers

Reconsider the embedder boundary if a measured anchor-bucket split shows the lexical signature cannot separate opposite intents and one local embedder can. Reconsider the command shape only if `--view=atlas` cannot carry the document without breaking v0 consumers. Reconsider survivor cap 50 if a measured network drops a recurring feature that rank 51 would have kept and the extra fetch still fits the existing run-scoped commit-file budget.

## Related

- [#152](https://github.com/Raudbjorn/spoon/issues/152), [#212](https://github.com/Raudbjorn/spoon/issues/212)
- Feature Atlas decision in `docs/archive/plans/2026-11-03-unified-architecture-redesign.md`
- v0 emission: `internal/app/forks/change_units.go` (`ChangeUnits`)
- Schema: `internal/atlas/schema.go`, `internal/atlas/testdata/atlas.v1.json`
