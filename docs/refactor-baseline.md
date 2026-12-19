# Refactor baseline

> Captured from `origin/main` at commit `138ef1d` on 2026-12-17. This is a measurement artifact, not a design claim.

## Inventory

- Tracked entries: 2,566
- Go files: 1,830
- `cmd/spn` Go files: 68
- `cmd/spoon` Go files: 13
- `internal/atlas` Go files: 88
- `experiments/` tracked files: 79
- `go list` packages inspected: 38

## Largest production Go files (non-test)

| Lines | Path |
| ---: | --- |
| 2446 | `cmd/spn/forks.go` |
| 2302 | `internal/tui/app.go` |
| 2115 | `internal/store/store.go` |
| 1851 | `internal/forksops/stream.go` |
| 1005 | `cmd/spoon/threads.go` |
| 1001 | `internal/github/adapter.go` |
| 999 | `internal/github/graphql.go` |
| 916 | `internal/atlas/ledger.go` |
| 899 | `internal/cluster/pipeline.go` |
| 897 | `internal/tui/table.go` |
| 865 | `internal/github/client.go` |
| 856 | `cmd/spn/threads.go` |
| 789 | `internal/github/batch_compare.go` |
| 676 | `internal/github/related_git.go` |
| 663 | `internal/tui/settings/model.go` |
| 654 | `internal/config/config.go` |
| 644 | `internal/forge/types.go` |
| 594 | `internal/tui/threads/model.go` |
| 580 | `internal/tui/export.go` |
| 563 | `cmd/spoon/main.go` |

## Largest tracked non-Go assets

| Bytes | Path |
| ---: | --- |
| 1306753 | `experiments/started/behavioral-embeddings/features.json` |
| 176106 | `docs/research/recon-research-full-output.md` |
| 107120 | `docs/superpowers/plans/2026-05-10-spn-bifurcation.md` |
| 82633 | `docs/superpowers/plans/2026-05-11-mdg-go-phase-a.md` |
| 76627 | `docs/superpowers/plans/2026-09-03-touching-path-filter.md` |
| 64175 | `docs/research/2026-07-10-source-codebase-mining-for-fork-analyzer-improvements.md` |
| 58376 | `internal/forge/testdata/inherited_branches_sample.json` |
| 56030 | `docs/superpowers/plans/2026-05-11-surface-schema-convergence.md` |
| 54041 | `docs/superpowers/plans/2026-05-11-mdg-python-phase-b.md` |
| 52969 | `experiments/started/behavioral-embeddings/pr_states.json` |
| 50998 | `docs/superpowers/plans/2026-05-10-pr-threads.md` |
| 47212 | `README.md` |
| 46439 | `docs/superpowers/plans/2026-05-11-gh-toolkit-surface-extensions.md` |
| 44662 | `docs/superpowers/plans/2026-05-11-behavioral-embeddings-validation.md` |
| 42553 | `reports/spoon-stablyai-orca-unique-forks-summary-2026-08-21.md` |
| 36444 | `docs/superpowers/plans/2026-05-13-behavioral-embeddings-sidecar.md` |
| 35817 | `docs/research/2026-09-03-github-request-efficiency.md` |
| 35201 | `docs/superpowers/plans/2026-05-10-fork-novelty-cluster.md` |
| 34223 | `internal/github/testdata/inventory_contract/multi_page_graphql_forks.json` |
| 33879 | `docs/superpowers/plans/2026-05-12-behavioral-embeddings-panel.md` |

## Dead-code tooling

- `deadcode` was not installed on the baseline host; no dead-code count is asserted.

## CLI snapshots

These are reference copies of the help text at `138ef1d`. No test reads them or checks their hashes. When a refactor touches argument parsing, regenerate the help output and diff it against these files by hand.

- `spn`: [`refactor-baseline/spn-help.txt`](refactor-baseline/spn-help.txt), SHA-256 `9f140ae11852b8a43278d07538ae8c0a7762980ea6719d17a36c0a5429759c39`.
- `spoon`: [`refactor-baseline/spoon-help.txt`](refactor-baseline/spoon-help.txt), SHA-256 `b1bbad3ed94f29cf9f54bc784c122226b128bdd538aa51c875e46f5e9422c9a1`.

## Package dependency graph

The following is the complete `go list` output for `./cmd/... ./internal/...` at the baseline commit. Standard-library and third-party imports are included because they identify provider and UI coupling.

```text
github.com/svnbjrn/spoon/cmd/spn -> bufio bytes context encoding/csv encoding/json errors fmt github.com/charmbracelet/lipgloss github.com/mattn/go-isatty github.com/svnbjrn/spoon/internal/agentio github.com/svnbjrn/spoon/internal/atlas github.com/svnbjrn/spoon/internal/authops github.com/svnbjrn/spoon/internal/cluster github.com/svnbjrn/spoon/internal/config github.com/svnbjrn/spoon/internal/embed github.com/svnbjrn/spoon/internal/eval github.com/svnbjrn/spoon/internal/forge github.com/svnbjrn/spoon/internal/forksops github.com/svnbjrn/spoon/internal/gitea github.com/svnbjrn/spoon/internal/github github.com/svnbjrn/spoon/internal/gitlab github.com/svnbjrn/spoon/internal/heat github.com/svnbjrn/spoon/internal/mdg github.com/svnbjrn/spoon/internal/pathmatch github.com/svnbjrn/spoon/internal/priors github.com/svnbjrn/spoon/internal/repo github.com/svnbjrn/spoon/internal/semantic github.com/svnbjrn/spoon/internal/store github.com/svnbjrn/spoon/internal/threadsops github.com/svnbjrn/spoon/internal/topics github.com/svnbjrn/spoon/internal/tui github.com/svnbjrn/spoon/internal/tui/theme io log/slog maps math os path/filepath slices sort strconv strings sync/atomic time
github.com/svnbjrn/spoon/cmd/spoon -> context encoding/json errors fmt github.com/charmbracelet/bubbletea github.com/mattn/go-isatty github.com/svnbjrn/spoon/internal/authops github.com/svnbjrn/spoon/internal/config github.com/svnbjrn/spoon/internal/embed github.com/svnbjrn/spoon/internal/forge github.com/svnbjrn/spoon/internal/gitea github.com/svnbjrn/spoon/internal/github github.com/svnbjrn/spoon/internal/gitlab github.com/svnbjrn/spoon/internal/heat github.com/svnbjrn/spoon/internal/setupcheck github.com/svnbjrn/spoon/internal/store github.com/svnbjrn/spoon/internal/threadsops github.com/svnbjrn/spoon/internal/tui github.com/svnbjrn/spoon/internal/tui/settings github.com/svnbjrn/spoon/internal/tui/theme github.com/svnbjrn/spoon/internal/tui/threads io os strconv strings
github.com/svnbjrn/spoon/internal/agentio -> encoding/json fmt io
github.com/svnbjrn/spoon/internal/atlas -> bufio bytes context crypto/sha256 encoding/hex encoding/json errors fmt github.com/smacker/go-tree-sitter github.com/smacker/go-tree-sitter/python github.com/svnbjrn/spoon/internal/forge github.com/svnbjrn/spoon/internal/heat github.com/svnbjrn/spoon/internal/unidiff go/scanner go/token html io math os os/exec path path/filepath regexp slices sort strconv strings time unicode
github.com/svnbjrn/spoon/internal/authops -> context encoding/json fmt github.com/svnbjrn/spoon/internal/agentio github.com/svnbjrn/spoon/internal/config github.com/svnbjrn/spoon/internal/oauth github.com/svnbjrn/spoon/internal/secrets io net/http os slices strings time
github.com/svnbjrn/spoon/internal/cluster -> context crypto/sha256 encoding/json fmt github.com/svnbjrn/spoon/internal/embed github.com/svnbjrn/spoon/internal/forge github.com/svnbjrn/spoon/internal/heat github.com/svnbjrn/spoon/internal/mdg github.com/svnbjrn/spoon/internal/repo hash/fnv io math net/url os path/filepath sort strconv strings time
github.com/svnbjrn/spoon/internal/config -> crypto/rand encoding/hex encoding/json errors fmt github.com/svnbjrn/spoon/internal/secrets io maps math net/url os os/exec path/filepath runtime slices strconv strings sync time
github.com/svnbjrn/spoon/internal/embed -> archive/tar bytes compress/gzip context crypto/sha256 encoding/binary encoding/hex encoding/json errors fmt github.com/anush008/fastembed-go github.com/svnbjrn/spoon/internal/config github.com/svnbjrn/spoon/internal/forge hash/fnv io io/fs math net/http net/url os path/filepath regexp runtime sort strconv strings sync sync/atomic time unicode unicode/utf8
github.com/svnbjrn/spoon/internal/eval -> encoding/csv encoding/json fmt io math os sort strings unicode
github.com/svnbjrn/spoon/internal/forge -> context errors fmt log/slog net/url sort strconv strings time unicode/utf8
github.com/svnbjrn/spoon/internal/forksops -> context crypto/sha256 encoding/json errors fmt github.com/svnbjrn/spoon/internal/cluster github.com/svnbjrn/spoon/internal/embed github.com/svnbjrn/spoon/internal/forge github.com/svnbjrn/spoon/internal/github github.com/svnbjrn/spoon/internal/heat github.com/svnbjrn/spoon/internal/pathmatch github.com/svnbjrn/spoon/internal/pattern github.com/svnbjrn/spoon/internal/priors github.com/svnbjrn/spoon/internal/repo io math os path path/filepath slices sort strings sync sync/atomic time
github.com/svnbjrn/spoon/internal/gitea -> context encoding/json fmt github.com/svnbjrn/spoon/internal/forge github.com/svnbjrn/spoon/internal/heat io log/slog net/http net/url os slices strconv strings sync time
github.com/svnbjrn/spoon/internal/github -> bytes context crypto/sha256 encoding/base64 encoding/hex encoding/json errors fmt github.com/cli/go-gh/v2/pkg/auth github.com/google/go-github/v90/github github.com/shurcooL/githubv4 github.com/svnbjrn/spoon/internal/cluster github.com/svnbjrn/spoon/internal/config github.com/svnbjrn/spoon/internal/embed github.com/svnbjrn/spoon/internal/forge github.com/svnbjrn/spoon/internal/github/treecommitinfo github.com/svnbjrn/spoon/internal/github/webdiff github.com/svnbjrn/spoon/internal/heat github.com/svnbjrn/spoon/internal/unidiff io io/fs log/slog maps math net net/http net/url os os/exec path/filepath reflect regexp runtime slices sort strconv strings sync syscall testing time unicode/utf8
github.com/svnbjrn/spoon/internal/github/treecommitinfo -> context encoding/json fmt io log/slog net/http net/url strings sync time
github.com/svnbjrn/spoon/internal/github/webdiff -> bytes context fmt github.com/svnbjrn/spoon/internal/unidiff golang.org/x/net/html io net/http net/url slices strconv strings sync time
github.com/svnbjrn/spoon/internal/gitlab -> context encoding/json fmt github.com/svnbjrn/spoon/internal/forge github.com/svnbjrn/spoon/internal/heat io log/slog net/http net/url os os/exec path strconv strings sync sync/atomic time
github.com/svnbjrn/spoon/internal/heat -> bytes cmp embed encoding/json errors fmt github.com/svnbjrn/spoon/internal/forge io log/slog maps math math/rand os path/filepath regexp slices sort strings sync time unicode/utf8
github.com/svnbjrn/spoon/internal/mdg -> archive/tar compress/gzip context encoding/json errors fmt github.com/smacker/go-tree-sitter github.com/smacker/go-tree-sitter/python go/parser go/token io io/fs net/http net/url os os/exec path path/filepath sort strings time
github.com/svnbjrn/spoon/internal/oauth -> context crypto/rand crypto/sha256 crypto/subtle encoding/base64 encoding/json errors fmt html io net net/http net/url strings sync sync/atomic time
github.com/svnbjrn/spoon/internal/pathmatch -> errors path strings
github.com/svnbjrn/spoon/internal/pattern -> context fmt github.com/svnbjrn/spoon/internal/embed github.com/svnbjrn/spoon/internal/forge github.com/svnbjrn/spoon/internal/repo github.com/svnbjrn/spoon/internal/semantic github.com/svnbjrn/spoon/internal/unidiff math path regexp slices sort strings time unicode/utf8
github.com/svnbjrn/spoon/internal/priors -> encoding/json errors fmt github.com/svnbjrn/spoon/internal/pathmatch os sort strings
github.com/svnbjrn/spoon/internal/repo -> context encoding/json os path/filepath sort strings time
github.com/svnbjrn/spoon/internal/secrets -> errors fmt github.com/99designs/keyring log/slog os runtime sort strings sync testing time
github.com/svnbjrn/spoon/internal/semantic -> context crypto/sha256 encoding/binary encoding/hex fmt github.com/svnbjrn/spoon/internal/embed github.com/svnbjrn/spoon/internal/forge github.com/svnbjrn/spoon/internal/store math sort strings time
github.com/svnbjrn/spoon/internal/setupcheck -> context fmt github.com/cli/go-gh/v2/pkg/auth github.com/svnbjrn/spoon/internal/config github.com/svnbjrn/spoon/internal/embed github.com/svnbjrn/spoon/internal/forge gopkg.in/yaml.v3 io net/http os path/filepath runtime strings
github.com/svnbjrn/spoon/internal/store -> context crypto/sha256 database/sql database/sql/driver encoding/json errors fmt github.com/svnbjrn/spoon/internal/forge github.com/svnbjrn/spoon/internal/unidiff github.com/tursodatabase/go-libsql io math net/url os path/filepath regexp runtime sort strings sync sync/atomic time
github.com/svnbjrn/spoon/internal/threadsops -> context errors fmt github.com/svnbjrn/spoon/internal/forge github.com/svnbjrn/spoon/internal/github io net/url os os/exec path/filepath sort strconv strings sync time
github.com/svnbjrn/spoon/internal/topics -> context fmt github.com/svnbjrn/spoon/internal/forge github.com/svnbjrn/spoon/internal/heat sort strings time
github.com/svnbjrn/spoon/internal/tui -> context encoding/json errors fmt github.com/charmbracelet/bubbletea github.com/charmbracelet/lipgloss github.com/charmbracelet/x/ansi github.com/cli/go-gh/v2/pkg/browser github.com/svnbjrn/spoon/internal/cluster github.com/svnbjrn/spoon/internal/config github.com/svnbjrn/spoon/internal/embed github.com/svnbjrn/spoon/internal/forge github.com/svnbjrn/spoon/internal/forksops github.com/svnbjrn/spoon/internal/github github.com/svnbjrn/spoon/internal/heat github.com/svnbjrn/spoon/internal/pathmatch github.com/svnbjrn/spoon/internal/semantic github.com/svnbjrn/spoon/internal/store github.com/svnbjrn/spoon/internal/topics github.com/svnbjrn/spoon/internal/tui/edit github.com/svnbjrn/spoon/internal/tui/keymap github.com/svnbjrn/spoon/internal/tui/settings github.com/svnbjrn/spoon/internal/tui/theme github.com/svnbjrn/spoon/internal/tui/ui io math os os/exec runtime slices sort strconv strings sync sync/atomic time
github.com/svnbjrn/spoon/internal/tui/edit -> github.com/charmbracelet/bubbletea github.com/svnbjrn/spoon/internal/tui/keymap strings unicode
github.com/svnbjrn/spoon/internal/tui/internal/rendertest -> fmt github.com/charmbracelet/lipgloss github.com/muesli/termenv os path/filepath runtime strings testing
github.com/svnbjrn/spoon/internal/tui/keymap -> strings
github.com/svnbjrn/spoon/internal/tui/settings -> context errors fmt github.com/charmbracelet/bubbletea github.com/svnbjrn/spoon/internal/config github.com/svnbjrn/spoon/internal/embed github.com/svnbjrn/spoon/internal/forge github.com/svnbjrn/spoon/internal/setupcheck github.com/svnbjrn/spoon/internal/store github.com/svnbjrn/spoon/internal/tui/edit github.com/svnbjrn/spoon/internal/tui/keymap github.com/svnbjrn/spoon/internal/tui/theme github.com/svnbjrn/spoon/internal/tui/ui net/http os os/exec path/filepath runtime strconv strings time unicode/utf8
github.com/svnbjrn/spoon/internal/tui/theme -> fmt github.com/charmbracelet/lipgloss github.com/muesli/termenv os strconv strings
github.com/svnbjrn/spoon/internal/tui/threads -> context fmt github.com/charmbracelet/bubbletea github.com/cli/browser github.com/svnbjrn/spoon/internal/github github.com/svnbjrn/spoon/internal/threadsops github.com/svnbjrn/spoon/internal/tui/keymap github.com/svnbjrn/spoon/internal/tui/theme github.com/svnbjrn/spoon/internal/tui/ui os os/exec strconv strings time
github.com/svnbjrn/spoon/internal/tui/ui -> fmt github.com/charmbracelet/lipgloss github.com/charmbracelet/x/ansi github.com/rivo/uniseg github.com/svnbjrn/spoon/internal/tui/keymap github.com/svnbjrn/spoon/internal/tui/theme strings unicode/utf8
github.com/svnbjrn/spoon/internal/unidiff -> bufio errors fmt github.com/svnbjrn/spoon/internal/forge io math regexp strconv strings
```

## Interpretation

- The archive-derived plan substantially understates the current `cmd/spn` and `internal/atlas` sizes: the live baseline has 2,446 lines in `cmd/spn/forks.go` and 916 in `internal/atlas/ledger.go`.
- The first safe refactor target is the CLI/application boundary, not a mass package move: preserve import paths while extracting one use case at a time behind tested functions.
- The measurements above are from `138ef1d` and predate the rest of this PR. The same PR also changes the tree. It deletes three tracked scratch files (`.local/hound-integration-analysis.md`, `.superpowers/.../task-2-report.md`, `build.log`) plus `test.log` and `task-4-report.md`. It moves finished plans and superseded research into `docs/archive/`. It extracts the changeUnits projection and the render helpers from `cmd/spn/forks.go` into `internal/app/forks`. The experiments stay in the root module, so `go test ./...` still compiles and tests them.
