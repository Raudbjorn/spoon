package pattern

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/svnbjrn/spoon/internal/embed"
	"github.com/svnbjrn/spoon/internal/semantic"
)

// ForcePair is one recurring tension a change can pull on. Anchor is written
// as a description of *changes* (the digest being matched is commit subjects
// + touched paths); Keywords drive the deterministic fallback when no
// semantic embedder is available.
type ForcePair struct {
	Name     string
	Anchor   string
	Keywords []string
}

// DefaultForcePairs is the anchor library. The pairs are the recurring
// software tensions of the pattern-language method; each names two pulls that
// genuinely oppose, so a match says what conflict the fork's work is trying
// to resolve — not merely what kind of change it is.
var DefaultForcePairs = []ForcePair{
	{
		Name:     "generality-vs-legibility",
		Anchor:   "replaces hardcoded special cases with a general mechanism: introduces an interface, abstraction layer, plugin or adapter system, removes per-vendor or per-platform branches, unifies duplicated logic behind one seam",
		Keywords: []string{"interface", "abstract", "generic", "plugin", "adapter", "refactor", "unify", "dedup", "consolidate", "extract"},
	},
	{
		Name:     "freshness-vs-correctness",
		Anchor:   "keeps cached or replicated data correct as it ages: cache invalidation, TTL and expiry handling, refresh logic, stale reads, sync between copies, race between update and read",
		Keywords: []string{"cache", "stale", "ttl", "expiry", "expire", "refresh", "invalidate", "sync", "race", "outdated"},
	},
	{
		Name:     "throughput-vs-stability",
		Anchor:   "protects the system under load: rate limiting, backpressure, bounded queues, timeouts, retry with backoff, memory growth limits, connection pooling, overload shedding",
		Keywords: []string{"rate", "limit", "backpressure", "queue", "timeout", "retry", "backoff", "throttle", "pool", "overload", "oom"},
	},
	{
		Name:     "security-vs-convenience",
		Anchor:   "tightens access or trust without breaking workflows: secrets handling, authentication and authorization, token rotation, input sanitization, permission checks, CVE patches",
		Keywords: []string{"security", "auth", "token", "secret", "credential", "sanitize", "permission", "cve", "vulnerability", "xss", "injection"},
	},
	{
		Name:     "availability-vs-fidelity",
		Anchor:   "keeps the system answering when a dependency degrades: fallbacks, degraded mode, partial results, offline support, graceful failure instead of crashing",
		Keywords: []string{"fallback", "degraded", "offline", "partial", "graceful", "unavailable", "fail", "recover", "resilient"},
	},
	{
		Name:     "uniformity-vs-provider-fidelity",
		Anchor:   "smooths differences between platforms, vendors, or backends behind one surface: cross-platform fixes, compatibility shims, porting, alternative backend support, vendor quirk handling",
		Keywords: []string{"compat", "platform", "port", "windows", "macos", "linux", "arm", "backend", "provider", "shim", "cross"},
	},
	{
		Name:     "autonomy-vs-coordination",
		Anchor:   "decouples components so they can change independently: splits modules, extracts packages, breaks circular dependencies, introduces versioned contracts or events between parts",
		Keywords: []string{"decouple", "split", "modular", "circular", "boundary", "contract", "event", "isolate", "separate"},
	},
	{
		Name:     "cost-vs-completeness",
		Anchor:   "reduces expensive work without losing results: batching, sampling, lazy loading, pruning, memoization, pagination, budget or quota limits, incremental computation",
		Keywords: []string{"batch", "lazy", "sample", "prune", "memoize", "paginate", "quota", "budget", "incremental", "perf", "optimize", "fast"},
	},
	{
		Name:     "human-legibility-vs-machine-parseability",
		Anchor:   "separates human-facing output from machine-facing output: structured JSON output, logging format changes, machine-readable errors, TUI versus CLI rendering, exit codes",
		Keywords: []string{"json", "format", "output", "log", "structured", "render", "cli", "tui", "stdout", "parse"},
	},
	{
		Name:     "evolution-vs-compatibility",
		Anchor:   "changes behavior without breaking existing users: migrations, feature flags, deprecation paths, config or schema versioning, backwards compatibility shims",
		Keywords: []string{"migration", "migrate", "deprecat", "flag", "version", "backward", "legacy", "upgrade", "breaking"},
	},
	{
		Name:     "determinism-vs-adaptivity",
		Anchor:   "makes behavior reproducible: fixed seeds, stable ordering, pinned versions, golden tests, flaky test fixes, idempotent operations",
		Keywords: []string{"determin", "flaky", "seed", "stable", "pin", "reproduc", "idempotent", "golden", "order"},
	},
	{
		Name:     "expressiveness-vs-safety",
		Anchor:   "constrains a flexible input or API to prevent misuse: validation, typed interfaces, schema enforcement, lints, stricter error handling, nil and bounds checks",
		Keywords: []string{"valid", "schema", "typed", "lint", "strict", "check", "guard", "nil", "bounds", "panic"},
	},
}

// forcePairMinScore is the absolute cosine floor below which a match is not
// reported — a digest that matches no anchor meaningfully should stay
// unmatched rather than be forced into the nearest one.
const forcePairMinScore = 0.25

// forcePairMinMargin is the minimum margin over the digest's mean anchor
// similarity. Dense encoders compress cosine ranges (every anchor lands
// within a narrow band), so the absolute value of a similarity says little;
// what discriminates is how far a pair sits above the digest's own mean. A
// digest that matches all anchors equally matches none of them.
const forcePairMinMargin = 0.02

// keywordMinHits is the minimum number of distinct keyword hits before the
// deterministic fallback reports a pair at all.
const keywordMinHits = 2

// maxForcePairs caps how many pairs a profile reports.
const maxForcePairs = 3

// KeywordForcePairs scores DefaultForcePairs against the digest with the
// deterministic keyword lexicon. Score is the fraction of a pair's keywords
// found (distinct, substring match on the lowercased digest), so it is
// comparable across pairs but NOT across methods.
func KeywordForcePairs(digest string) []ForcePairScore {
	d := strings.ToLower(digest)
	if strings.TrimSpace(d) == "" {
		return nil
	}
	var out []ForcePairScore
	for _, fp := range DefaultForcePairs {
		hits := 0
		for _, kw := range fp.Keywords {
			if strings.Contains(d, kw) {
				hits++
			}
		}
		if hits < keywordMinHits {
			continue
		}
		out = append(out, ForcePairScore{
			Name:  fp.Name,
			Score: float64(hits) / float64(len(fp.Keywords)),
		})
	}
	sortForcePairs(out)
	if len(out) > maxForcePairs {
		out = out[:maxForcePairs]
	}
	return out
}

// EmbedForcePairs classifies digests against the anchor library in one
// embedding batch (anchors first, then digests), mirroring the shape of
// cluster.ClassifyForks. A pair is reported only when its cosine clears the
// absolute floor AND sits at least forcePairMinMargin above the digest's
// mean similarity across all anchors; the reported Score is that margin, so
// it measures discrimination, not raw closeness (and is NOT comparable to
// keyword-method scores). Intended for semantic embedders — lexical hashing
// makes anchor matching meaningless, so callers gate on backend.
func EmbedForcePairs(ctx context.Context, e embed.Embedder, digests []string) ([][]ForcePairScore, error) {
	if len(digests) == 0 {
		return nil, nil
	}
	texts := make([]string, 0, len(DefaultForcePairs)+len(digests))
	for _, fp := range DefaultForcePairs {
		texts = append(texts, fp.Anchor)
	}
	texts = append(texts, digests...)
	vecs, err := e.Embed(ctx, texts)
	if err != nil {
		return nil, err
	}
	if len(vecs) != len(texts) {
		return nil, fmt.Errorf("pattern: got %d vectors, want %d", len(vecs), len(texts))
	}
	for i, v := range vecs {
		if len(v) != e.Dim() {
			return nil, fmt.Errorf("pattern: vector %d has dimension %d, want %d", i, len(v), e.Dim())
		}
		norm, err := semantic.Dot(v, v)
		if err != nil || norm == 0 || math.IsNaN(norm) || math.IsInf(norm, 0) {
			return nil, fmt.Errorf("pattern: invalid vector %d", i)
		}
	}
	anchors := vecs[:len(DefaultForcePairs)]
	dvecs := vecs[len(DefaultForcePairs):]

	out := make([][]ForcePairScore, len(digests))
	for i, dv := range dvecs {
		sims := make([]float64, len(anchors))
		var mean float64
		for j, av := range anchors {
			sims[j], err = semantic.Cosine(dv, av)
			if err != nil {
				return nil, err
			}
			mean += sims[j]
		}
		mean /= float64(len(anchors))

		var matches []ForcePairScore
		for j, s := range sims {
			margin := s - mean
			if s >= forcePairMinScore && margin >= forcePairMinMargin {
				matches = append(matches, ForcePairScore{Name: DefaultForcePairs[j].Name, Score: margin})
			}
		}
		sortForcePairs(matches)
		if len(matches) > maxForcePairs {
			matches = matches[:maxForcePairs]
		}
		out[i] = matches
	}
	return out, nil
}

func sortForcePairs(pairs []ForcePairScore) {
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].Score == pairs[j].Score {
			return pairs[i].Name < pairs[j].Name
		}
		return pairs[i].Score > pairs[j].Score
	})
}
