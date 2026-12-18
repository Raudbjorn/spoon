# Spoon architecture

## Current data flow

```text
cmd/spn   -> internal/forksops -> internal/forge adapters (github, gitlab, gitea)
          |                    -> internal/cluster / heat / priors
          -> internal/store
          -> internal/threadsops
          -> internal/atlas, internal/app/forks
cmd/spoon -> internal/tui -> internal/forksops, internal/forge, internal/store
          -> internal/tui/threads -> internal/threadsops
          -> internal/store, internal/threadsops
```

Persistence and thread operations are wired by the commands (and by
`internal/tui` and `internal/tui/threads`); `internal/forksops` imports neither
`internal/store` nor `internal/threadsops`. The import graph in
[refactor-baseline.md](refactor-baseline.md) is the source for this picture.

`spn` is the automation interface: it emits structured JSON, NDJSON, CSV, and
agentio errors. `spoon` is the interactive Bubble Tea interface. They share
provider, persistence, auth, and thread operations; neither binary owns the
other's domain logic.

## Refactor direction

New orchestration belongs in `internal/app/<use-case>` and command packages
should only bind arguments, call a use case, and render its result. The atlas
pipeline is kept as a compatibility package during migration; new code should
organize around these boundaries:

```text
acquire -> analyze -> synthesize -> compose -> render
```

- **acquire**: forge comparison, raw/local diff retrieval, caching, and watch state.
- **analyze**: slicing, symbols, artifact classification, evidence, and fingerprints.
- **synthesize**: candidates, composites, hotspots, and cross-fork relationships.
- **compose**: replay, patch application, equivalence, and arena execution.
- **render**: ledger, digest, HTML, dossier, search, and MCP projections.

The ledger is the stable handoff between analysis and downstream views. Render
and compose code must consume ledger/model data rather than reaching into forge
or acquisition implementations.

## Dependency rules

1. `cmd/*` may depend on `internal/app`, `internal/agentio`, and adapters; it
   must not contain reusable domain orchestration.
2. `internal/app` may coordinate domain packages but must not import `cmd/*`.
3. `internal/atlas/render` and `internal/atlas/compose` must not import
   acquisition packages.
4. Provider implementations depend on `internal/forge` interfaces, never the
   reverse.
5. Tests may use fixtures and fakes; production paths do not invoke network,
   model downloads, or shell commands unless the use case explicitly requests
   them.

This document describes the target boundary. The baseline PR keeps every
existing production import path; it adds `internal/app/forks` and moves no
package. Refactors should move one use case at a time. The CLI help snapshots in
`docs/refactor-baseline/` are reference copies, not an enforced gate; compare
against them by hand when argument parsing changes.
