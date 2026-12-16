package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/svnbjrn/spoon/internal/authops"
	"github.com/svnbjrn/spoon/internal/config"
	"github.com/svnbjrn/spoon/internal/embed"
	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/gitea"
	gh "github.com/svnbjrn/spoon/internal/github"
	"github.com/svnbjrn/spoon/internal/gitlab"
	"github.com/svnbjrn/spoon/internal/heat"
	"github.com/svnbjrn/spoon/internal/setupcheck"
	"github.com/svnbjrn/spoon/internal/store"
	"github.com/svnbjrn/spoon/internal/tui"
	"github.com/svnbjrn/spoon/internal/tui/settings"
	"github.com/svnbjrn/spoon/internal/tui/theme"
)

var version = "0.3.0-dev"

func main() {
	// Zero-configuration first run: make sure a documented default config
	// exists before anything consults it. Never fatal — a bad or unwritable
	// config degrades to built-in defaults with a warning.
	bootstrap := config.Bootstrap
	if len(os.Args) >= 3 && os.Args[1] == "auth" && os.Args[2] == "storage" {
		if err := authops.ValidateStorageArgs("spoon", os.Args[3:]); err != nil {
			os.Exit(err.Emit(os.Stderr))
		}
		// Storage commands must see the pre-migration config; see BootstrapSnapshot.
		bootstrap = config.BootstrapSnapshot
	}
	boot := bootstrap(os.Stderr)
	cfg := boot.Config
	if boot.Warning != nil {
		fmt.Fprintf(os.Stderr, "warning: ignoring config: %v\n", boot.Warning)
	}

	// Subcommand dispatch: "spoon threads <pr-ref> ..."
	if len(os.Args) >= 2 && os.Args[1] == "threads" {
		effective := config.ResolveEffectiveConfig(cfg, nil, config.EnvironmentSnapshot())
		os.Exit(runThreadsWithEffective(os.Args[2:], effective))
	}

	// Subcommand dispatch: "spoon auth login ..." (GitHub OAuth web flow)
	if len(os.Args) >= 2 && os.Args[1] == "auth" {
		os.Exit(authops.Run("spoon", os.Args[2:], os.Stdout, os.Stderr, boot, config.EnvironmentSnapshot()))
	}

	// Subcommand dispatch: "spoon setup ..."
	if len(os.Args) >= 2 && os.Args[1] == "setup" {
		os.Exit(runSetup(os.Args[2:]))
	}

	var repo string
	var relatedRepos []string
	relatedDiscovery := false
	noColor := false
	refresh := false
	forgeFlag := ""
	forgeHost := ""

	// Cluster pipeline flags (T9). Clustering is ON by default; --no-cluster
	// turns it off. Embedding runs in-process — no external services involved.
	noCluster := false
	var heatWeights map[string]float64
	var topicIDFPath string
	maxTier := 3
	clusterTop := 50
	clusterEpsilon := 0.0 // 0.55 (lexical) unless set explicitly
	clusterEpsilonSet := false
	clusterMinSize := 3

	// MDG centrality backend. Off by default; --full-mdg opts in. --no-mdg
	// reverts to off (useful for users who set the env var elsewhere).
	// --strict-mdg implies --full-mdg and turns the silent-fallback path
	// into a hard skip surfaced as a ClusterSkip with code "mdg_unavailable".
	fullMDG := false
	strictMDG := false
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-h", "--help":
			printHelp()
			os.Exit(0)
		case "-v", "--version":
			fmt.Printf("spoon %s\n", version)
			os.Exit(0)
		case "--no-color":
			noColor = true
		case "--refresh", "--no-cache":
			refresh = true
		case "--related-discovery":
			relatedDiscovery = true
		case "--related-repo":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "Error: --related-repo requires OWNER/REPO")
				os.Exit(1)
			}
			i++
			relatedRepos = append(relatedRepos, args[i])
		case "--forge":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "Error: --forge requires a value")
				os.Exit(1)
			}
			i++
			forgeFlag = strings.ToLower(args[i])
			switch forgeFlag {
			case "github", "gitlab", "gitea", "forgejo", "codeberg":
			default:
				fmt.Fprintln(os.Stderr, "Error: --forge must be 'github', 'gitlab', or 'gitea' (forgejo/codeberg)")
				os.Exit(1)
			}
		case "--forge-host":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "Error: --forge-host requires a value")
				os.Exit(1)
			}
			i++
			forgeHost = args[i]
		case "--topic-idf":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" || strings.HasPrefix(args[i+1], "--") {
				fmt.Fprintln(os.Stderr, "Error: --topic-idf requires a path")
				os.Exit(1)
			}
			i++
			topicIDFPath = args[i]
		case "--heat-weights":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "Error: --heat-weights requires a value")
				os.Exit(1)
			}
			i++
			w, err := heat.LoadWeights(args[i])
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error: --heat-weights: %v\n", err)
				os.Exit(1)
			}
			heatWeights = w
		case "--tier":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "Error: --tier requires a value")
				os.Exit(1)
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 || n > 3 {
				fmt.Fprintln(os.Stderr, "Error: --tier must be 1, 2, or 3")
				os.Exit(1)
			}
			maxTier = n
		case "--no-cluster":
			noCluster = true
		case "--cluster-top":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "Error: --cluster-top requires a value")
				os.Exit(1)
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 {
				fmt.Fprintln(os.Stderr, "Error: --cluster-top requires a positive integer")
				os.Exit(1)
			}
			clusterTop = n
		case "--cluster-epsilon":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "Error: --cluster-epsilon requires a value")
				os.Exit(1)
			}
			i++
			f, err := strconv.ParseFloat(args[i], 64)
			if err != nil || f < 0 {
				fmt.Fprintln(os.Stderr, "Error: --cluster-epsilon requires a non-negative number")
				os.Exit(1)
			}
			clusterEpsilon = f
			clusterEpsilonSet = true
		case "--cluster-min-size":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "Error: --cluster-min-size requires a value")
				os.Exit(1)
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 {
				fmt.Fprintln(os.Stderr, "Error: --cluster-min-size requires a positive integer")
				os.Exit(1)
			}
			clusterMinSize = n
		case "--full-mdg":
			fullMDG = true
		case "--no-mdg":
			fullMDG = false
		case "--strict-mdg":
			fullMDG = true
			strictMDG = true
		default:
			if !strings.HasPrefix(args[i], "-") && (strings.Contains(args[i], "/") || strings.HasPrefix(args[i], "topic:")) {
				if repo != "" {
					fmt.Fprintln(os.Stderr, "Error: only one upstream repository is supported")
					os.Exit(1)
				}
				repo = args[i]
			} else {
				fmt.Fprintf(os.Stderr, "Unknown flag: %s\n", args[i])
				printHelp()
				os.Exit(1)
			}
		}
	}

	settingsFlags := map[string]string{}
	if forgeFlag != "" {
		settingsFlags["forge.provider"] = forgeFlag
	}
	if forgeHost != "" {
		settingsFlags["forge.host"] = forgeHost
	}
	if noColor {
		settingsFlags["ui.color"] = "no-color"
	}
	env := config.EnvironmentSnapshot()
	effective := config.ResolveEffectiveConfig(cfg, settingsFlags, env)
	forgeFlag, forgeHost = effective.Forge.Provider.Value, effective.Forge.Host.Value
	if len(relatedRepos) > 0 {
		var err error
		relatedRepos, err = gh.ParseRelatedRepos(relatedRepos)
		if err == nil {
			err = gh.ValidateRelatedTarget(repo, forgeFlag, forgeHost)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	}

	topicIDF, err := heat.LoadTopicIDFOverride(topicIDFPath, env["SPOON_TOPIC_IDF"])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	tuiContext, err := resolveTUIContextWithNoColor(effective, noColor)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	theme.PinColorProfile(tuiContext)

	ctx := context.Background()

	// The interactive TUI clusters with the built-in lexical embedder
	// (zero-setup, portable, no native runtime). Semantic search and
	// persistence — the fastembed paths — live in the `spn` agent CLI.
	if !clusterEpsilonSet {
		clusterEpsilon = 0.55
	}

	provider, auth, repoArg, err := createProvider(ctx, repo, forgeFlag, forgeHost, effective)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if len(relatedRepos) > 0 {
		if err := provider.(*gh.GHProvider).ConfigureRelatedRepos(relatedRepos); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	}
	if err := configureRelatedDiscovery(provider, auth, repo, forgeHost, relatedDiscovery); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	relatedEnabled := false
	if configured, ok := provider.(interface{ RelatedReposEnabled() bool }); ok {
		relatedEnabled = configured.RelatedReposEnabled()
	}

	tuiClusterOpts := tui.ClusterOptions{
		Enabled:           !noCluster,
		TopN:              clusterTop,
		Epsilon:           clusterEpsilon,
		EpsilonSet:        clusterEpsilonSet,
		MinClusterSize:    clusterMinSize,
		Refresh:           refresh,
		DisableCache:      relatedEnabled,
		CentralityBackend: backendFor(fullMDG),
		StrictMDG:         strictMDG,
	}
	// The global store is mandatory: every run reads and writes it, and an
	// unusable store means silently uncached, unpersisted sessions — fail
	// loudly instead.
	db, err := store.OpenDefault()
	if err != nil && errors.Is(err, store.ErrSchemaNewerThanSupported) && store.SupportsDowngrade() {
		if path, perr := store.DefaultPath(); perr == nil {
			fmt.Fprintf(os.Stderr, "spoon store at %s is one schema step ahead of this binary; downgrading in place (newer columns preserved in repos_v4backup)...\n", path)
			if raw, oerr := store.OpenForDowngrade(path); oerr == nil {
				if derr := raw.Downgrade(context.Background()); derr == nil {
					raw.Close()
					db, err = store.OpenDefault()
				} else {
					raw.Close()
					err = derr
				}
			} else {
				err = oerr
			}
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot open spoon store: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()

	settingsModel := settings.NewFromLayer(boot.Layer, db).
		WithFlags(settingsFlags).
		WithEnvironment(env).
		WithEffective(effective).
		WithActionDeps(settingsActionDeps(env))
	m := tui.NewModelWithCluster(provider, auth, repoArg, refresh, tuiClusterOpts).
		WithHeatWeights(heatWeights).WithTopicIDF(topicIDF).WithMaxTier(maxTier).WithStore(db).
		WithQueryScorer(tuiQueryScorer(db, effective, env)).WithTheme(tuiContext).WithSettings(settingsModel)
	p := tea.NewProgram(m, tea.WithAltScreen())

	_, err = p.Run()
	if ghp, ok := provider.(*gh.GHProvider); ok && relatedEnabled {
		ghp.CloseRelatedGit()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func settingsActionDeps(_ map[string]string) settings.ActionDeps {
	return settings.ActionDeps{
		Provider: setupcheck.LocalProviderProbe,
		StoreOpen: func() (setupcheck.Store, error) {
			opened, err := store.OpenDefault()
			return opened, err
		},
		Clipboard: tui.CopyToClipboard,
	}
}

// tuiQueryScorer returns the scorer the `R` intent ranking uses from the
// startup-owned effective configuration result.
func tuiQueryScorer(db *store.Store, effective config.EffectiveConfig, env map[string]string) embed.QueryScorer {
	voyageCfg, active, err := embed.ResolveVoyageEffective(context.Background(), effective, false, db, env)
	if err != nil || !active {
		return nil
	}
	reranker, err := embed.NewVoyageReranker(voyageCfg)
	if err != nil {
		return nil
	}
	return reranker
}

// backendFor maps the --full-mdg flag to the cluster.PipelineOptions
// CentralityBackend string. Off (default) → "" (directory proxy). On → "mdg".
func backendFor(fullMDG bool) string {
	if fullMDG {
		return "mdg"
	}
	return ""
}

func configureRelatedDiscovery(provider forge.Forge, auth forge.AuthInfo, repo, forgeHost string, requested bool) error {
	configured, ok := provider.(interface{ ConfigureRelatedDiscovery(bool) error })
	if !ok {
		return nil
	}
	// Empty input opens the single-repository picker. Topic mode keeps its
	// existing scope; discovery is limited to public github.com repositories.
	enabled := requested && !strings.HasPrefix(repo, "topic:") && auth.Provider == forge.ProviderGitHub &&
		(auth.Host == "" || strings.EqualFold(auth.Host, "github.com")) &&
		(forgeHost == "" || strings.EqualFold(forgeHost, "github.com"))
	if repo != "" {
		enabled = enabled && gh.ValidateRelatedTarget(repo, auth.Provider.String(), forgeHost) == nil
	}
	return configured.ConfigureRelatedDiscovery(enabled)
}

// createProvider detects the forge provider from the repo URL and flags,
// creates the appropriate Forge implementation, and returns it with auth info.
// repoArg is returned as the owner/repo string to pass to TUI (without host prefix).
func createProvider(ctx context.Context, repo, forgeFlag, forgeHost string, effective config.EffectiveConfig) (forge.Forge, forge.AuthInfo, string, error) {
	var forceProvider forge.Provider
	switch forgeFlag {
	case "gitlab":
		forceProvider = forge.ProviderGitLab
	case "github":
		forceProvider = forge.ProviderGitHub
	case "gitea", "forgejo", "codeberg":
		forceProvider = forge.ProviderGitea
	}

	if repo == "" {
		if forceProvider == forge.ProviderGitea {
			host := forgeHost
			if host == "" {
				host = "codeberg.org"
			}
			auth, client := gitea.DetectAuth(ctx, host)
			return gitea.NewProvider(client, auth, host), auth, "", nil
		}
		if forceProvider == forge.ProviderGitLab || forgeHost != "" {
			host := forgeHost
			if host == "" {
				host = "gitlab.com"
			}
			auth, err := gitlab.DetectAuth(ctx, host)
			if err != nil {
				return nil, forge.AuthInfo{}, "", fmt.Errorf("GitLab auth: %w", err)
			}
			token := gitlab.TokenFromAuth(ctx, host)
			client := gitlab.NewClient(host, token)
			return gitlab.NewProvider(client, auth), auth, "", nil
		}
		client, status, err := gh.CheckAuthWithEffective(effective)
		if err != nil {
			return nil, forge.AuthInfo{}, "", fmt.Errorf("GitHub auth: %w", err)
		}
		provider := gh.NewGHProvider(client, status)
		auth, _ := provider.Auth(ctx)
		return provider, auth, "", nil
	}

	parsed, err := forge.Parse(forge.Config{
		RepoURL: repo, ForceProvider: forceProvider, ForgeHost: forgeHost,
	})
	if err != nil {
		return nil, forge.AuthInfo{}, "", err
	}
	repoArg := parsed.Owner + "/" + parsed.Repo
	switch parsed.Provider {
	case forge.ProviderGitLab:
		auth, err := gitlab.DetectAuth(ctx, parsed.Host)
		if err != nil {
			return nil, forge.AuthInfo{}, "", fmt.Errorf("GitLab auth: %w", err)
		}
		token := gitlab.TokenFromAuth(ctx, parsed.Host)
		client := gitlab.NewClient(parsed.Host, token)
		return gitlab.NewProvider(client, auth), auth, repoArg, nil
	case forge.ProviderGitHub:
		client, status, err := gh.CheckAuthWithEffective(effective)
		if err != nil {
			return nil, forge.AuthInfo{}, "", fmt.Errorf("GitHub auth: %w", err)
		}
		provider := gh.NewGHProvider(client, status)
		auth, _ := provider.Auth(ctx)
		return provider, auth, repoArg, nil
	case forge.ProviderGitea:
		auth, client := gitea.DetectAuth(ctx, parsed.Host)
		return gitea.NewProvider(client, auth, parsed.Host), auth, repoArg, nil
	default:
		return nil, forge.AuthInfo{}, "", forge.ErrUnsupportedProvider
	}
}

func printHelp() {
	fmt.Print(`spoon - find useful forks

Usage:
  spoon [flags] [owner/repo | https://gitlab.com/group/repo | topic:NAME]

Flags:
  --forge github|gitlab    Override provider detection
  --forge-host HOSTNAME    Self-hosted GitLab/GHES hostname
  --related-repo OWNER/REPO
                          Verify and include a public GitHub relative (repeatable,
                          max 20; up to five minutes of Git work per candidate).
  --related-discovery     Search for public GitHub repositories with shared ancestry.
                          Uses the GitHub commit index and local Git (off by default).
  --refresh, --no-cache    Bypass cache (re-fetch all data)
  --topic-idf path         Replace the topic-IDF JSON table (env SPOON_TOPIC_IDF)
  --heat-weights path      Path to JSON weight override file
  --tier N                 Max enrichment tier 1-3 (default 3). 1 fetches no
                           compares at all; 2 skips lone-wolf scoring. Cycled
                           at runtime with the t key.
  --no-cluster             Disable the embedding + clustering pass
  --cluster-top N          Max forks fed to the embedder (default 50)
  --cluster-epsilon F      Cosine distance cutoff (default 0.55)
  --cluster-min-size N     Minimum cluster size (default 3)
                           (The interactive TUI clusters with the built-in
                           lexical embedder — zero-setup, no native runtime.
                           Semantic search + persistence live in the 'spn' CLI.)
  --full-mdg               Build a real Module Dependency Graph for the upstream
                           using personalized PageRank centrality. Phase A
                           supports Go repositories; other languages silently
                           fall back to the directory-centrality proxy. Downloads
                           a source archive. Adds 10-60 s and up to ~1 GB peak disk
                           on first run; cached for 24 h
                           under ~/.cache/spoon/mdg/. Default: off.
  --no-mdg                 Force the directory-centrality proxy even if an
                           earlier flag enabled --full-mdg.
  --no-color               Disable colors
  -h, --help               Show help
  -v, --version            Show version

Examples:
  spoon                                          Interactive mode (GitHub)
  spoon golang/go                                Search forks of golang/go
  spoon topic:terminal                           Pick from the best repos of a
                                                 GitHub topic, then prospect the
                                                 chosen repo's forks
  spoon gitlab.com/inkscape/inkscape             GitLab (auto-detected)
  spoon --forge gitlab group/repo                Force GitLab provider
  spoon --forge-host gitlab.example.com g/repo   Self-hosted GitLab

Keybindings (TUI mode):
  ↑/↓, j/k     Navigate table
  Enter         View fork details
  o             Open fork in browser
  c             Compare fork vs upstream
  y             Yank clone command to clipboard
  /             Filter forks
  n             Search new repository
  s             Cycle sort column
  g             Toggle cluster grouping in the table view (when clusters available)
  r             Refresh (bypass cache)
  Space         Mark/unmark fork
  e             Export marked forks to JSON
  E             Export all forks to JSON
  ?             Help
  q             Quit

Subcommands:
  spoon setup              Check credentials + the FastEmbed embedder
  spoon auth login         Authorize spoon with GitHub via OAuth (see README).
                           Requires SPOON_OAUTH_CLIENT_ID and
                           SPOON_OAUTH_CLIENT_SECRET in the environment.
  spoon threads <pr-ref>   Operate on PR review threads (see 'spoon threads --help')

Concepts:
  Provider (forge)   The Git host spoon queries for forks: GitHub or GitLab.
                     It is auto-detected from the repo URL (e.g. a gitlab.com
                     link forces GitLab); override detection with --forge and
                     point at a self-hosted GitLab/GHES instance with
                     --forge-host. Auth is per-provider: spoon auth login / a
                     GitHub token, or the glab CLI / GITLAB_TOKEN.

  Clustering         spoon turns each fork into a vector and groups similar
                     forks using an in-process deterministic lexical embedder
                     over paths/commits/README/diff. Zero setup, no external
                     services. Tune with --cluster-epsilon / --cluster-min-size;
                     disable with --no-cluster.

Tip: Run 'spoon auth login' (GitHub) or set GITLAB_TOKEN (GitLab) for higher rate limits.
`)
}
