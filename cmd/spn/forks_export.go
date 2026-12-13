// cmd/spn/forks_export.go
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/embed"
	"github.com/svnbjrn/spoon/internal/export"
	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/forksops"
	gh "github.com/svnbjrn/spoon/internal/github"
	"github.com/svnbjrn/spoon/internal/heat"
)

// forksListFlags is the parsed shared flag set for `forks list` and
// `forks export`. Both verbs accept the same fork-selection / clustering /
// embedder knobs; only the output stage differs.
type forksListFlags struct {
	repo            string
	forgeFlag       string
	forgeHost       string
	botList         string
	csvMode         bool
	opts            forksops.Options
	embedderBackend string
	openvinoModel   string
	openvinoDevice  string
	openvinoPooling string
	query           string
	topicRepos      int
	topicIDFPath    string
	// ownerCacheTTLSet / siblingSimFlagSet track whether the user passed the
	// flag explicitly, so post-parse defaulting can distinguish "wants default"
	// from "did not address this knob".
	ownerCacheTTLSet  bool
	siblingSimFlagSet bool
}

// parseForksListFlags parses the shared `forks list`/`forks export` flag set.
// verb selects the remediation hint shown on a bad flag. It returns the parsed
// flags or a structured error; the caller emits it.
func parseForksListFlags(args []string, verb string) (*forksListFlags, *agentio.Error) {
	f := &forksListFlags{
		opts: forksops.Options{
			Cluster: forksops.ClusterOptions{
				Enabled:           true,
				TopN:              50,
				Epsilon:           0,
				MinClusterSize:    3,
				SiblingSimEnabled: true,
			},
		},
	}
	bad := func(msg string) *agentio.Error {
		return agentio.NewError(agentio.CodeBadInput, msg, agentio.RemediationBadInput("forks", verb))
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--tier":
			if i+1 >= len(args) {
				return nil, bad("--tier requires a value")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 || n > 3 {
				return nil, bad("--tier must be 1, 2, or 3")
			}
			f.opts.Tier = n
		case "--top":
			if i+1 >= len(args) {
				return nil, bad("--top requires a value")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 {
				return nil, bad("--top must be a positive integer")
			}
			f.opts.TopN = n
		case "--budget":
			if i+1 >= len(args) {
				return nil, bad("--budget requires a value")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 {
				return nil, bad("--budget must be a positive integer")
			}
			f.opts.Budget = n
		case "--shortlist":
			if i+1 >= len(args) {
				return nil, bad("--shortlist requires a value")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 {
				return nil, bad("--shortlist must be a positive integer")
			}
			f.opts.ShortlistN = n
		case "--bot-allowlist":
			if i+1 >= len(args) {
				return nil, bad("--bot-allowlist requires a value")
			}
			i++
			f.botList = args[i]
		case "--refresh", "--no-cache":
			f.opts.Refresh = true
			f.opts.Cluster.Refresh = true
		case "--forge":
			if i+1 >= len(args) {
				return nil, bad("--forge requires a value")
			}
			i++
			f.forgeFlag = strings.ToLower(args[i])
		case "--forge-host":
			if i+1 >= len(args) {
				return nil, bad("--forge-host requires a value")
			}
			i++
			f.forgeHost = args[i]
		case "--no-cluster":
			f.opts.Cluster.Enabled = false
		case "--cluster-top":
			if i+1 >= len(args) {
				return nil, bad("--cluster-top requires a value")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 {
				return nil, bad("--cluster-top requires a positive integer")
			}
			f.opts.Cluster.TopN = n
		case "--cluster-epsilon":
			if i+1 >= len(args) {
				return nil, bad("--cluster-epsilon requires a value")
			}
			i++
			v, err := strconv.ParseFloat(args[i], 64)
			if err != nil || v < 0 {
				return nil, bad("--cluster-epsilon requires a non-negative number")
			}
			f.opts.Cluster.Epsilon = v
		case "--cluster-min-size":
			if i+1 >= len(args) {
				return nil, bad("--cluster-min-size requires a value")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 {
				return nil, bad("--cluster-min-size requires a positive integer")
			}
			f.opts.Cluster.MinClusterSize = n
		case "--topic-repos":
			if i+1 >= len(args) {
				return nil, bad("--topic-repos requires a value")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 || n > 25 {
				return nil, bad("--topic-repos must be in [1, 25]")
			}
			f.topicRepos = n
		case "--topic-idf":
			if i+1 >= len(args) {
				return nil, bad("--topic-idf requires a value")
			}
			i++
			f.topicIDFPath = args[i]
		case "--heat-weights":
			if i+1 >= len(args) {
				return nil, bad("--heat-weights requires a value")
			}
			i++
			w, werr := heat.LoadWeights(args[i])
			if werr != nil {
				return nil, bad("--heat-weights: " + werr.Error())
			}
			f.opts.HeatWeights = w
		case "--query":
			if i+1 >= len(args) {
				return nil, bad("--query requires a value")
			}
			i++
			f.query = args[i]
		case "--embedder-backend":
			if i+1 >= len(args) {
				return nil, bad("--embedder-backend requires a value")
			}
			i++
			f.embedderBackend = strings.ToLower(args[i])
		case "--openvino-model":
			if i+1 >= len(args) {
				return nil, bad("--openvino-model requires a value")
			}
			i++
			f.openvinoModel = args[i]
		case "--openvino-device":
			if i+1 >= len(args) {
				return nil, bad("--openvino-device requires a value")
			}
			i++
			f.openvinoDevice = args[i]
		case "--openvino-pooling":
			if i+1 >= len(args) {
				return nil, bad("--openvino-pooling requires a value")
			}
			i++
			f.openvinoPooling = strings.ToLower(args[i])
			if _, ok := embed.ParsePooling(f.openvinoPooling); !ok {
				return nil, bad("--openvino-pooling must be 'cls', 'mean', or 'last'")
			}
		case "--full-mdg":
			f.opts.Cluster.CentralityBackend = "mdg"
		case "--no-mdg":
			f.opts.Cluster.CentralityBackend = ""
		case "--strict-mdg":
			f.opts.Cluster.CentralityBackend = "mdg"
			f.opts.Cluster.StrictMDG = true
		case "--csv":
			f.csvMode = true
		case "--sibling-sim":
			f.opts.Cluster.SiblingSimEnabled = true
			f.siblingSimFlagSet = true
		case "--no-sibling-sim":
			f.opts.Cluster.SiblingSimEnabled = false
			f.siblingSimFlagSet = true
		case "--owner-cache-ttl":
			if i+1 >= len(args) {
				return nil, bad("--owner-cache-ttl requires a value")
			}
			i++
			d, err := time.ParseDuration(args[i])
			if err != nil || d < 0 {
				return nil, bad("--owner-cache-ttl must be a valid Go duration (e.g. 1h, 24h)")
			}
			f.opts.OwnerCacheTTL = d
			f.ownerCacheTTLSet = true
		default:
			if strings.HasPrefix(args[i], "--") {
				return nil, bad("unknown flag: " + args[i])
			}
			if f.repo != "" {
				return nil, bad("unexpected positional: " + args[i])
			}
			f.repo = args[i]
		}
	}
	return f, nil
}

// exportStream is the assembled fork-export source: the upstream parent, the
// provider context needed to build compare URLs, the per-fork result channel,
// and a cleanup func that tears down the embedder / pipeline resources.
type exportStream struct {
	parent   forge.ParentData
	provider forge.Provider
	host     string
	results  <-chan forksops.Result
	cleanup  func()
}

// newExportStream assembles the fork-export source for the given args. It is a
// package-level var so tests can substitute a canned stream without touching
// the network (mirrors embedderHookForTest / providerFactory).
var newExportStream = realNewExportStream

// realNewExportStream is the production stream assembler: it parses the shared
// fork flags, constructs the provider + embedder + cluster pipeline, fetches
// the upstream parent, and starts forksops.Stream. The returned cleanup MUST be
// called after the results channel is fully drained.
func realNewExportStream(ctx context.Context, args []string, stderr io.Writer) (*exportStream, *agentio.Error) {
	f, e := parseForksListFlags(args, "export")
	if e != nil {
		return nil, e
	}
	if f.repo == "" {
		return nil, agentio.NewError(agentio.CodeBadInput, "missing repository argument", agentio.RemediationBadInput("forks", "export"))
	}
	if strings.HasPrefix(f.repo, "topic:") {
		return nil, agentio.NewError(agentio.CodeBadInput, "forks export does not support topic mode",
			"Export a single repo's fork network: spn forks export <owner/repo>.")
	}
	opts := f.opts
	if f.botList != "" {
		opts.BotAllowlist = map[string]bool{}
		for _, b := range strings.Split(f.botList, ",") {
			b = strings.TrimSpace(b)
			if b != "" {
				opts.BotAllowlist[strings.ToLower(b)] = true
			}
		}
	}

	if f.topicIDFPath != "" {
		corpus, err := heat.LoadTopicIDFFromPath(f.topicIDFPath)
		if err != nil {
			return nil, agentio.NewError(agentio.CodeBadInput, "--topic-idf: "+err.Error(), agentio.RemediationBadInput("forks", "export"))
		}
		heat.SetTopicIDFOverride(corpus)
	} else if path := os.Getenv("SPOON_TOPIC_IDF"); path != "" {
		corpus, err := heat.LoadTopicIDFFromPath(path)
		if err != nil {
			return nil, agentio.NewError(agentio.CodeBadInput, "SPOON_TOPIC_IDF: "+err.Error(), agentio.RemediationBadInput("forks", "export"))
		}
		heat.SetTopicIDFOverride(corpus)
	}

	if !f.ownerCacheTTLSet && !opts.Refresh {
		opts.OwnerCacheTTL = 24 * time.Hour
	}

	var cleanups []func()
	addCleanup := func(fn func()) {
		if fn != nil {
			cleanups = append(cleanups, fn)
		}
	}
	fail := func(e *agentio.Error) (*exportStream, *agentio.Error) {
		for i := len(cleanups) - 1; i >= 0; i-- {
			cleanups[i]()
		}
		return nil, e
	}

	// Embedder backend (flag > env > config).
	embedderBackend, ovCfg := resolveSpnEmbedderConfig(f.embedderBackend, f.openvinoModel, f.openvinoDevice, f.openvinoPooling, stderr)
	if embedderHookForTest == nil {
		embedder, embedderID, closeEmbedder, err := embed.SelectBackend(embedderBackend, ovCfg)
		if err != nil {
			return fail(agentio.NewError(agentio.CodeBadInput, err.Error(),
				"Check --embedder-backend/--openvino-model (or $SPOON_EMBEDDER_BACKEND/$SPOON_OPENVINO_MODEL), or omit them to use the built-in embedder."))
		}
		addCleanup(closeEmbedder)
		if embedderBackend != "" && embedderBackend != embed.BackendBuiltin {
			opts.Cluster.Embedder = embedder
			opts.Cluster.EmbedderID = embedderID
			opts.Cluster.Categorize = embedderBackend == embed.BackendOpenVINO
		}
	}
	if opts.Cluster.Epsilon == 0 {
		if embedderBackend == embed.BackendOpenVINO {
			opts.Cluster.Epsilon = 0.35
		} else {
			opts.Cluster.Epsilon = 0.55
		}
	}
	if opts.Cluster.Enabled {
		polisher, closePolisher, lerr := newLabelPolisher()
		if lerr != nil {
			return fail(agentio.NewError(agentio.CodeBadInput, lerr.Error(),
				"Run 'spoon setup' to download the default labeler, install openvino-genai (or set SPOON_OPENVINO_GENAI_LIB), or unset the labeler config."))
		}
		if polisher != nil {
			opts.Cluster.LabelPolisher = polisher
			addCleanup(closePolisher)
		}
	}

	opts.Query = f.query
	if f.query != "" {
		scorer, closeScorer, qerr := newQueryScorer(stderr)
		if qerr != nil {
			return fail(agentio.NewError(agentio.CodeBadInput, qerr.Error(),
				"Run 'spoon setup' to download the default reranker, or unset the reranker config to fall back to lexical query scoring."))
		}
		opts.QueryScorer = scorer
		addCleanup(closeScorer)
	}

	opts.Logger = io.Discard
	if os.Getenv("SPOON_DEBUG") == "1" {
		opts.Logger = stderr
	}
	opts.ReserveDisabled = os.Getenv("SPOON_NO_RESERVE") == "1"
	if embedderHookForTest != nil {
		opts.Cluster.SetEmbedderForTest(embedderHookForTest)
	}

	provider, repoArg, pe := providerFactory(ctx, f.repo, f.forgeFlag, f.forgeHost)
	if pe != nil {
		return fail(pe)
	}
	owner, name := splitRepoArg(repoArg)
	if owner == "" || name == "" {
		return fail(agentio.NewError(agentio.CodeBadInput, "invalid repo: "+f.repo, agentio.RemediationBadInput("forks", "export")))
	}
	if ghp, ok := provider.(*gh.GHProvider); ok {
		if client := ghp.Client(); client != nil {
			opts.Cluster.SiblingSearcher = gh.NewGHSiblingSearcher(client)
		}
	}

	// Fetch the upstream parent for the export envelope. A failure here is
	// non-fatal: we fall back to the repo arg so the envelope stays valid.
	parent, perr := provider.Parent(ctx, owner, name)
	if perr != nil || parent.FullName == "" {
		parent.FullName = owner + "/" + name
	}

	ctx, cancel := context.WithCancel(ctx)
	ch, streamErr := forksops.Stream(ctx, provider, owner, name, opts)
	if streamErr != nil {
		cancel()
		var rl *gh.RateLimitError
		if errors.As(streamErr, &rl) {
			resetAt := rl.ResetAt.UTC().Format("2006-01-02T15:04:05Z07:00")
			secs := rl.RetryAfterSeconds()
			ae := agentio.NewError(agentio.CodeRateLimited, streamErr.Error(), agentio.RemediationRateLimited(resetAt, secs)).
				WithDetails(map[string]any{
					"reset_at":            resetAt,
					"retry_after_seconds": secs,
					"remaining":           rl.Remaining,
				})
			if secs > 0 {
				ae = ae.WithRetryAfter(secs)
			}
			return fail(ae)
		}
		return fail(agentio.NewError(agentio.CodeUpstream, streamErr.Error(), agentio.RemediationUpstream()))
	}

	authProvider := forge.ProviderGitHub
	authHost := "github.com"
	if ai, aerr := provider.Auth(ctx); aerr == nil {
		authProvider = ai.Provider
		if ai.Host != "" {
			authHost = ai.Host
		}
	}

	cleanups = append(cleanups, cancel)
	cleanup := func() {
		for i := len(cleanups) - 1; i >= 0; i-- {
			cleanups[i]()
		}
	}
	return &exportStream{
		parent:   parent,
		provider: authProvider,
		host:     authHost,
		results:  ch,
		cleanup:  cleanup,
	}, nil
}

// doForksExport implements `spn forks export`. It parses the export-specific
// flags (--format, --out), assembles the stream via newExportStream, and
// serializes each fork through export.BuildExportFork so the JSON shape never
// diverges from the TUI exporter.
func doForksExport(args []string, stdout, stderr io.Writer) int {
	format := "json"
	outPath := "-"
	var rest []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--format":
			if i+1 >= len(args) {
				return agentio.NewError(agentio.CodeBadInput, "--format requires a value", agentio.RemediationBadInput("forks", "export")).Emit(stderr)
			}
			i++
			format = strings.ToLower(args[i])
		case "--out", "-o":
			if i+1 >= len(args) {
				return agentio.NewError(agentio.CodeBadInput, "--out requires a value", agentio.RemediationBadInput("forks", "export")).Emit(stderr)
			}
			i++
			outPath = args[i]
		default:
			rest = append(rest, args[i])
		}
	}
	if format != "json" && format != "ndjson" {
		return agentio.NewError(agentio.CodeBadInput, "--format must be 'json' or 'ndjson'", agentio.RemediationBadInput("forks", "export")).Emit(stderr)
	}

	es, e := newExportStream(context.Background(), rest, stderr)
	if e != nil {
		return e.Emit(stderr)
	}
	defer es.cleanup()

	w := stdout
	if outPath != "-" {
		fh, ferr := os.Create(outPath)
		if ferr != nil {
			return agentio.NewError(agentio.CodeInternal, ferr.Error(), agentio.RemediationInternal()).Emit(stderr)
		}
		defer fh.Close()
		w = fh
	}

	if format == "ndjson" {
		return emitExportNDJSON(w, stderr, es)
	}
	return emitExportJSON(w, stderr, es)
}

// emitExportJSON drains the stream into a single ExportData envelope and writes
// it as indented JSON (matching the TUI export file shape).
func emitExportJSON(w io.Writer, stderr io.Writer, es *exportStream) int {
	data := export.ExportData{
		Parent: export.ExportParent{
			FullName:      es.parent.FullName,
			URL:           es.parent.URL,
			Stars:         es.parent.Stars,
			DefaultBranch: es.parent.DefaultBranch,
		},
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
	}
	for r := range es.results {
		surfaceExportSkips(stderr, r)
		if r.Err != nil {
			_ = agentio.WriteNDJSON(stderr, perForkErrorEnvelope(r.Err))
			continue
		}
		ef := resultToExportFork(r, &es.parent, es.provider, es.host)
		if ef.Enriched {
			data.EnrichedCount++
		}
		data.Forks = append(data.Forks, ef)
	}
	data.TotalCount = len(data.Forks)
	data.Degraded = data.EnrichedCount < data.TotalCount

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(data); err != nil {
		return agentio.NewError(agentio.CodeInternal, err.Error(), agentio.RemediationInternal()).Emit(stderr)
	}
	return 0
}

// emitExportNDJSON writes one ExportFork per line (no envelope), suitable for
// streaming pipelines.
func emitExportNDJSON(w io.Writer, stderr io.Writer, es *exportStream) int {
	for r := range es.results {
		surfaceExportSkips(stderr, r)
		if r.Err != nil {
			_ = agentio.WriteNDJSON(stderr, perForkErrorEnvelope(r.Err))
			continue
		}
		ef := resultToExportFork(r, &es.parent, es.provider, es.host)
		if err := agentio.WriteNDJSON(w, ef); err != nil {
			return agentio.NewError(agentio.CodeInternal, err.Error(), agentio.RemediationInternal()).Emit(stderr)
		}
	}
	return 0
}

// surfaceExportSkips mirrors the doForksList NDJSON path: non-fatal pipeline
// skips are reported as structured warnings on stderr so the export file stays
// clean while agents still learn what was degraded.
func surfaceExportSkips(stderr io.Writer, r forksops.Result) {
	if r.ClusterSkip != nil {
		emitClusterWarning(stderr, r.ClusterSkip)
	}
	if r.T3Skip != nil {
		emitStageSkipWarning(stderr, r.T3Skip)
	}
	if r.OwnerProfileSkip != nil {
		emitStageSkipWarning(stderr, r.OwnerProfileSkip)
	}
	if r.SiblingSimSkip != nil {
		emitStageSkipWarning(stderr, r.SiblingSimSkip)
	}
}

// resultToExportFork maps a forksops.Result to an export.ExportFork via the
// shared builder. enriched mirrors the TUI semantics: true iff the compare
// (T2 divergence) actually ran for this fork.
func resultToExportFork(r forksops.Result, parent *forge.ParentData, provider forge.Provider, host string) export.ExportFork {
	enriched := r.T2 != nil
	compareURL := forge.CompareURL(provider, host, parent.FullName, parent.DefaultBranch, r.Fork.Owner, r.Fork.DefaultBranch)
	return export.BuildExportFork(r.Fork, r.T2, r.Heat, enriched, compareURL, parent)
}
