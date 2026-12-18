package atlas

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"time"
)

// LedgerMeta is the provenance the stream can actually know. Empty fields are omitted.
type LedgerMeta struct {
	TargetRepo          string
	TargetDefaultBranch string
	TargetHeadSHA       string
	GeneratedAt         time.Time
	SocialDisabled      bool
	SubtractedUpstream  string
	SubtractedRef       string
	ReplayRepo          string
	ReplayRef           string
	GraphQLPages        int
	RawDiffFetches      int
	LocalGitDiffs       int
	RESTCompareRequests int
	ExpectedForks       int
}

// WriteLedger emits one atlas.v2 record per line in contract order, then a checksum trailer.
func WriteLedger(w io.Writer, meta LedgerMeta, clusters []Cluster) error {
	var body strings.Builder
	enc := json.NewEncoder(&body)
	enc.SetEscapeHTML(false)
	counts := map[string]int{}
	write := func(v any, typ string) error {
		if err := enc.Encode(v); err != nil {
			return err
		}
		counts[typ]++
		return nil
	}
	dispositions, aheadClusters, gaps := splitLedger(clusters)
	discovered := 0
	for _, c := range clusters {
		n := len(c.Forks)
		if n == 0 {
			n = 1
		}
		discovered += n
	}
	novel, syncOnly, artifactOnly := 0, 0, 0
	for _, c := range aheadClusters {
		switch clusterKind(c) {
		case "upstream_sync":
			syncOnly++
		case "artifact":
			artifactOnly++
		default:
			if len(c.Units) > 0 {
				novel++
			}
		}
	}
	when := meta.GeneratedAt
	if when.IsZero() {
		when = time.Now().UTC()
	}
	fatal := fatalCount(gaps)
	expected := meta.ExpectedForks
	if expected < discovered {
		expected = discovered
	}
	metaRec := map[string]any{
		"type":           "meta",
		"schema_version": "atlas.v2",
		"slicer_version": SlicerVersion,
		"generated_at":   when.UTC().Format(time.RFC3339),
		"target_repo":    meta.TargetRepo,
		"census": map[string]any{
			"forks_discovered":               expected,
			"forks_acquired":                 discovered,
			"forks_identical_or_behind":      len(dispositions),
			"forks_ahead":                    aheadForks(aheadClusters),
			"unique_head_clusters":           len(aheadClusters),
			"clusters_with_novel_code":       novel,
			"clusters_upstream_sync_only":    syncOnly,
			"clusters_artifact_or_docs_only": artifactOnly,
			"fatal_gap_forks":                fatal,
		},
		"acquisition": map[string]any{
			"graphql_pages":            meta.GraphQLPages,
			"raw_diff_fetches":         meta.RawDiffFetches,
			"local_git_promisor_diffs": meta.LocalGitDiffs,
			"rest_compare_requests":    meta.RESTCompareRequests,
			"social_enrichment":        socialState(meta.SocialDisabled),
		},
		"complete":          fatal == 0 && expected == discovered,
		"completeness_note": completenessNote(fatal, gaps, expected-discovered),
	}
	if meta.TargetDefaultBranch != "" {
		metaRec["target_default_branch"] = meta.TargetDefaultBranch
	}
	if meta.TargetHeadSHA != "" {
		metaRec["target_head_sha"] = meta.TargetHeadSHA
	}
	if meta.SubtractedUpstream != "" {
		metaRec["subtracted_upstream"] = map[string]any{
			"repo":   meta.SubtractedUpstream,
			"ref":    meta.SubtractedRef,
			"method": "commit_ancestry_and_patch_id",
		}
	}
	if meta.ReplayRepo != "" {
		metaRec["replay_target"] = map[string]any{"repo": meta.ReplayRepo, "ref": meta.ReplayRef}
	}
	if err := write(metaRec, "meta"); err != nil {
		return err
	}
	for _, c := range dispositions {
		if err := write(dispositionRecord(c), "fork_disposition"); err != nil {
			return err
		}
	}
	idByFork := map[string]string{}
	idByUnit := map[string]string{}
	for _, c := range aheadClusters {
		id := clusterID(c)
		for _, f := range c.Forks {
			idByFork[f] = id
		}
		for _, u := range c.Units {
			idByUnit[u.UnitID] = id
		}
		if err := write(clusterRecord(c, id), "fork_cluster"); err != nil {
			return err
		}
	}
	var units []ChangeUnit
	collisions := 0
	seen := map[string]bool{}
	missingHead := 0
	unattributed := 0
	for _, c := range aheadClusters {
		id := clusterID(c)
		for _, u := range c.Units {
			units = append(units, u)
			if u.HeadSHA == "" {
				missingHead++
			}
			if u.SourceFork == "" {
				unattributed++
			}
			key := id + "\x00" + u.UnitID
			if seen[key] {
				collisions++
			}
			seen[key] = true
			if err := write(unitRecord(u, id), "unit"); err != nil {
				return err
			}
		}
	}
	syn := Synthesize(units)
	unitByID := make(map[string]ChangeUnit, len(units))
	for _, u := range units {
		unitByID[u.UnitID] = u
	}
	for _, cand := range syn.Candidates {
		if err := write(candidateRecord(cand, idByUnit, unitByID), "candidate"); err != nil {
			return err
		}
	}
	for _, comp := range syn.Composites {
		if err := write(compositeRecord(comp, idByUnit, unitByID, meta), "composite"); err != nil {
			return err
		}
	}
	for i, h := range syn.Hotspots {
		if err := write(hotspotRecord(h, i, idByUnit, unitByID), "hotspot"); err != nil {
			return err
		}
	}
	missingPatch := 0
	for _, g := range gaps {
		if g.SourceFork == "" {
			unattributed++
		}
		if g.Reason == "missing patch" {
			missingPatch++
		}
		if err := write(gapRecord(g), "gap"); err != nil {
			return err
		}
	}
	sum := sha256.Sum256([]byte(body.String()))
	trailer := map[string]any{
		"type":          "stream_end",
		"record_counts": counts,
		"invariants": map[string]any{
			"forks_accounted":        discovered,
			"unit_id_collisions":     collisions,
			"units_missing_head_sha": missingHead,
			"unattributed_gaps":      unattributed,
			"missing_patch_gaps":     missingPatch,
		},
		"stream_sha256": "sha256:" + hex.EncodeToString(sum[:]),
	}
	if err := write(trailer, "stream_end"); err != nil {
		return err
	}
	_, err := io.WriteString(w, body.String())
	return err
}

func socialState(disabled bool) string {
	if disabled {
		return "disabled"
	}
	return "enabled"
}

func fatalCount(gaps []Gap) int {
	n := 0
	for _, g := range gaps {
		if g.Reason == "no_common_ancestor" || g.Reason == "fork_inaccessible" || g.Reason == "api_error" {
			n++
		}
	}
	return n
}

func splitLedger(clusters []Cluster) (disp, ahead []Cluster, gaps []Gap) {
	for _, c := range clusters {
		reason := c.Reason
		if reason == "" && len(c.Gaps) > 0 && len(c.Units) == 0 {
			reason = c.Gaps[0].Reason
		}
		if len(c.Units) == 0 && (reason == "behind_only" || reason == "identical_to_parent") {
			c.Reason = reason
			disp = append(disp, dispositionClusters(c)...)
			continue
		}
		if len(c.Units) == 0 && len(c.FilteredPaths) == 0 {
			normalized := make([]Gap, 0, len(c.Gaps))
			seenForks := map[string]bool{}
			for _, g := range c.Gaps {
				if g.SourceFork == "" {
					g.SourceFork = firstFork(c)
				}
				if g.HeadSHA == "" {
					g.HeadSHA = c.HeadSHA
				}
				if g.Stage == "" {
					g.Stage = "slice"
				}
				if g.Reason == "comparison unavailable" || g.Reason == "not_compared" {
					g.Reason = "not_compared"
					g.Stage = "discover"
				}
				normalized = append(normalized, g)
				if g.SourceFork != "" {
					seenForks[g.SourceFork] = true
				}
			}
			for _, fork := range c.Forks {
				if !seenForks[fork] {
					normalized = append(normalized, Gap{SourceFork: fork, HeadSHA: c.HeadSHA, Stage: "discover", Reason: "not_compared", Detail: "cluster produced no units"})
				}
			}
			if len(normalized) == 0 {
				normalized = append(normalized, Gap{SourceFork: firstFork(c), HeadSHA: c.HeadSHA, Stage: "discover", Reason: "not_compared", Detail: "cluster produced no units"})
			}
			gaps = append(gaps, normalized...)
			if !hasAcquisitionGap(normalized) {
				disp = append(disp, dispositionClusters(c)...)
			}
			continue
		}
		ahead = append(ahead, c)
		for _, g := range c.Gaps {
			if g.SourceFork == "" {
				g.SourceFork = firstFork(c)
			}
			gaps = append(gaps, g)
		}
	}
	return disp, ahead, gaps
}

func hasAcquisitionGap(gaps []Gap) bool {
	for _, g := range gaps {
		switch g.Stage {
		case "discover", "git_fetch", "git_merge_base":
			return true
		}
	}
	return false
}

// dispositionClusters emits one disposition per fork so a cluster that
// produced no units still accounts for every fork it represents.
func dispositionClusters(c Cluster) []Cluster {
	reason := c.Reason
	if reason == "" && len(c.Gaps) > 0 {
		reason = c.Gaps[0].Reason
	}
	if reason == "" {
		reason = "no_units"
	}
	if len(c.Forks) == 0 {
		return []Cluster{{HeadSHA: c.HeadSHA, Branch: c.Branch, Ahead: c.Ahead, Behind: c.Behind, Reason: reason}}
	}
	out := make([]Cluster, 0, len(c.Forks))
	for _, f := range c.Forks {
		out = append(out, Cluster{HeadSHA: c.HeadSHA, Forks: []string{f}, Branch: c.Branch, Ahead: c.Ahead, Behind: c.Behind, Reason: reason})
	}
	return out
}

func firstFork(c Cluster) string {
	if len(c.Forks) == 0 {
		return ""
	}
	return c.Forks[0]
}

func clusterID(c Cluster) string {
	h := c.HeadSHA
	if h == "" {
		h = firstFork(c)
	}
	if len(h) > 12 {
		h = h[:12]
	}
	return "cl_" + h
}

func clusterKind(c Cluster) string {
	novel, sync := 0, 0
	for _, u := range c.Units {
		if u.Classification == "upstream_sync" {
			sync++
		} else {
			novel++
		}
	}
	if novel == 0 && sync > 0 {
		return "upstream_sync"
	}
	if novel == 0 && len(c.FilteredPaths) > 0 {
		return "artifact"
	}
	return "novel"
}

func dispositionRecord(c Cluster) map[string]any {
	return map[string]any{
		"type":           "fork_disposition",
		"source_fork":    firstFork(c),
		"default_branch": c.Branch,
		"head_sha":       c.HeadSHA,
		"ahead_by":       c.Ahead,
		"behind_by":      c.Behind,
		"reason":         c.Reason,
	}
}

func aheadForks(clusters []Cluster) int {
	n := 0
	for _, c := range clusters {
		k := len(c.Forks)
		if k == 0 {
			k = 1
		}
		n += k
	}
	return n
}

func completenessNote(fatal int, gaps []Gap, unacquired int) string {
	missing := 0
	for _, g := range gaps {
		if g.Reason == "missing patch" {
			missing++
		}
	}
	return fmt.Sprintf("%d forks had non-recoverable acquisition; %d unacquired forks; %d missing-patch drops", fatal, unacquired, missing)
}

func clusterRecord(c Cluster, id string) map[string]any {
	novel, sync, docs := 0, 0, 0
	for _, u := range c.Units {
		n := 1
		if u.PatchLines != nil {
			n = *u.PatchLines
		}
		switch u.Classification {
		case "upstream_sync":
			sync += n
		case "docs":
			docs += n
		default:
			novel += n
		}
	}
	var paths []string
	for _, u := range c.Units {
		for _, op := range u.FileOps {
			if op.HeadPath != "" {
				paths = append(paths, op.HeadPath)
			}
		}
	}
	ev := ScanEvidence(paths)
	rec := map[string]any{
		"type":               "fork_cluster",
		"cluster_id":         id,
		"canonical_fork":     firstFork(c),
		"head_sha":           c.HeadSHA,
		"merge_base_sha":     c.MergeBase,
		"default_branch":     c.Branch,
		"ahead_by":           c.Ahead,
		"behind_by":          c.Behind,
		"fork_count":         len(c.Forks),
		"mirror_forks":       c.Forks,
		"diff_source":        diffSource(c),
		"loc":                map[string]int{"novel": novel, "upstream_sync": sync, "docs_only": docs, "artifact": len(c.FilteredPaths)},
		"filtered_artifacts": artifactGroups(c.FilteredPaths),
		"evidence":           map[string]bool{"has_tests": ev.HasTests, "has_docs": ev.HasDocs, "has_bench": ev.HasBench},
		"signal_score":       signal(c),
	}
	if c.TreeSHA != "" {
		rec["tree_sha"] = c.TreeSHA
	}
	if summary := upstreamSyncSummary(c); summary != nil {
		rec["upstream_sync_summary"] = summary
	}
	return rec
}

func upstreamSyncSummary(c Cluster) map[string]any {
	commits := map[string]bool{}
	files := map[string]bool{}
	var sample []string
	for _, u := range c.Units {
		if u.Classification != "upstream_sync" {
			continue
		}
		for _, sha := range u.CommitSHAs {
			commits[sha] = true
		}
		for _, op := range u.FileOps {
			p := op.HeadPath
			if p == "" {
				p = op.BasePath
			}
			if p != "" && !files[p] {
				files[p] = true
				if len(sample) < 3 {
					sample = append(sample, p)
				}
			}
		}
	}
	if len(files) == 0 {
		return nil
	}
	return map[string]any{
		"commits_subtracted": len(commits),
		"files_touched":      len(files),
		"sample_paths":       sample,
	}
}

func diffSource(c Cluster) string {
	if c.DiffSource != "" {
		return c.DiffSource
	}
	return "compare"
}

func artifactGroups(paths []string) []map[string]any {
	counts := map[string]int{}
	cats := map[string]string{}
	for _, p := range paths {
		pattern := artifactPattern(p)
		counts[pattern]++
		cats[pattern] = artifactCategory(p)
	}
	patterns := make([]string, 0, len(counts))
	for pattern := range counts {
		patterns = append(patterns, pattern)
	}
	sort.Strings(patterns)
	out := make([]map[string]any, 0, len(patterns))
	for _, pattern := range patterns {
		out = append(out, map[string]any{"pattern": pattern, "file_count": counts[pattern], "category": cats[pattern]})
	}
	return out
}

func artifactPattern(p string) string {
	clean := strings.TrimPrefix(path.Clean(strings.ReplaceAll(p, "\\", "/")), "./")
	if i := strings.Index(clean, "/"); i > 0 {
		return clean[:i] + "/**"
	}
	return artifactCategory(clean)
}

func artifactCategory(p string) string {
	lower := strings.ToLower(p)
	switch {
	case strings.Contains(lower, "cmake-build"), strings.Contains(lower, "/build/"):
		return "build_output"
	case strings.Contains(lower, ".cat-first"), strings.Contains(lower, ".claude"):
		return "agent_scratch"
	default:
		return "generated"
	}
}

func signal(c Cluster) float64 {
	score := 0.0
	if len(c.Units) > 0 {
		score += 0.4
	}
	for _, u := range c.Units {
		if u.HasTests != nil && *u.HasTests {
			score += 0.3
			break
		}
	}
	if len(c.FilteredPaths) == 0 {
		score += 0.2
	}
	return score
}

func unitRecord(u ChangeUnit, clusterID string) map[string]any {
	var ops []map[string]string
	for _, op := range u.FileOps {
		p := op.HeadPath
		if p == "" {
			p = op.BasePath
		}
		rec := map[string]string{"path": p, "op": op.Op}
		if op.Op == OpRename && op.BasePath != "" && op.BasePath != p {
			rec["base_path"] = op.BasePath
		}
		ops = append(ops, rec)
	}
	var spans []map[string]any
	for _, s := range u.FileSpans {
		span := map[string]any{"path": s.Path}
		if s.BaseStart != nil {
			span["base_start"] = *s.BaseStart
		}
		if n := spanLines(s.BaseStart, s.BaseEnd); n > 0 {
			span["base_lines"] = n
		}
		if s.HeadStart != nil {
			span["head_start"] = *s.HeadStart
		}
		if n := spanLines(s.HeadStart, s.HeadEnd); n > 0 {
			span["head_lines"] = n
		}
		spans = append(spans, span)
	}
	var symbols []string
	var anchors []map[string]any
	for _, a := range u.UpstreamAnchors {
		if a.Symbol == "" {
			continue
		}
		symbols = append(symbols, a.Symbol)
		anchors = append(anchors, map[string]any{
			"path":     a.Path,
			"symbol":   a.Symbol,
			"relation": anchorRelation(a.Kind),
		})
	}
	oid := u.PatchOID
	if oid != "" && !strings.HasPrefix(oid, "sha256:") {
		oid = "sha256:" + oid
	}
	rec := map[string]any{
		"type":            "unit",
		"unit_id":         u.UnitID,
		"cluster_id":      clusterID,
		"source_fork":     u.SourceFork,
		"head_sha":        u.HeadSHA,
		"merge_base_sha":  u.MergeBaseSHA,
		"granularity":     u.Granularity,
		"classification":  u.Classification,
		"subsystem":       subsystem(ops),
		"file_ops":        ops,
		"file_spans":      spans,
		"touched_symbols": symbols,
		"patch_oid":       oid,
		"patch_preview":   u.PatchPreview,
	}
	if u.PatchPayload != "" {
		rec["patch_payload"] = u.PatchPayload
	}
	if len(u.CommitSHAs) > 0 {
		rec["commit_shas"] = u.CommitSHAs
	}
	if len(anchors) > 0 {
		rec["upstream_anchors"] = anchors
	}
	if len(u.NewExportsOrFlags) > 0 {
		rec["new_exports_or_flags"] = u.NewExportsOrFlags
	}
	if len(u.DepDelta) > 0 {
		rec["dep_delta"] = u.DepDelta
	}
	if u.PatchLines != nil {
		rec["patch_lines"] = *u.PatchLines
	}
	if u.PatchTruncated != nil {
		rec["patch_truncated"] = *u.PatchTruncated
	}
	if u.HasTests != nil {
		rec["has_tests"] = *u.HasTests
	}
	return rec
}

func spanLines(start, end *int) int {
	if start == nil || end == nil || *end < *start {
		return 0
	}
	return *end - *start + 1
}

func anchorRelation(kind string) string {
	switch kind {
	case "python", "regex", "ast_symbol":
		return "modified_in_place"
	default:
		return "hunk_header"
	}
}

func subsystem(ops []map[string]string) string {
	if len(ops) == 0 {
		return ""
	}
	p := ops[0]["path"]
	switch {
	case strings.Contains(p, "ggml-sycl"):
		return "ggml-sycl"
	case strings.Contains(p, "ggml-cuda"):
		return "ggml-cuda"
	case strings.Contains(p, "ggml-metal"):
		return "ggml-metal"
	case strings.Contains(p, "ggml-vulkan"):
		return "ggml-vulkan"
	case strings.HasPrefix(p, "src/"):
		return "llama"
	default:
		return ""
	}
}

func candidateRecord(c CandidateFeature, unitCluster map[string]string, byID map[string]ChangeUnit) map[string]any {
	seen := map[string]bool{}
	var clusters []string
	for _, id := range c.UnitIDs {
		cl := unitCluster[id]
		if cl != "" && !seen[cl] {
			seen[cl] = true
			clusters = append(clusters, cl)
		}
	}
	n := 0
	if c.IndependentSourceCount != nil {
		n = *c.IndependentSourceCount
	}
	var canonical []string
	seenPath := map[string]bool{}
	classification := ""
	for _, id := range c.UnitIDs {
		u, ok := byID[id]
		if !ok {
			continue
		}
		if classification == "" {
			classification = u.Classification
		}
		for _, op := range u.FileOps {
			p := op.HeadPath
			if p == "" {
				p = op.BasePath
			}
			if p != "" && !seenPath[p] {
				seenPath[p] = true
				canonical = append(canonical, p)
			}
		}
	}
	sort.Strings(canonical)
	return map[string]any{
		"type":                     "candidate",
		"candidate_id":             c.ID,
		"classification":           classification,
		"independent_source_count": n,
		"cluster_ids":              clusters,
		"unit_ids":                 c.UnitIDs,
		"anchor":                   c.Anchor,
		"consensus_level":          consensusLevel(n),
		"canonical_paths":          canonical,
		"similarity": map[string]any{
			"basis":                  "identifier_jaccard",
			"min_jaccard":            minJaccard(c.UnitIDs, byID),
			"exact_patch_id_matches": exactPatchIDMatches(c.UnitIDs, byID),
		},
	}
}

func consensusLevel(independent int) string {
	switch {
	case independent >= 5:
		return "consensus_fix"
	case independent >= 2:
		return "convergent_multi_fork"
	default:
		return "unique_gem"
	}
}

func exactPatchIDMatches(ids []string, byID map[string]ChangeUnit) int {
	seen := map[string]int{}
	for _, id := range ids {
		if u, ok := byID[id]; ok && u.PatchOID != "" {
			seen[u.PatchOID]++
		}
	}
	n := 0
	for _, c := range seen {
		if c > 1 {
			n += c
		}
	}
	return n
}

func compositeRecord(comp CompositeFeature, unitCluster map[string]string, byID map[string]ChangeUnit, meta LedgerMeta) map[string]any {
	clusterSeen := map[string]bool{}
	forkSeen := map[string]bool{}
	var clusters, forks, paths []string
	subsystemSeen := map[string]bool{}
	backends := map[string]bool{}
	for _, id := range comp.MemberIDs {
		if cl := unitCluster[id]; cl != "" && !clusterSeen[cl] {
			clusterSeen[cl] = true
			clusters = append(clusters, cl)
		}
		u, ok := byID[id]
		if !ok {
			continue
		}
		if u.SourceFork != "" && !forkSeen[u.SourceFork] {
			forkSeen[u.SourceFork] = true
			forks = append(forks, u.SourceFork)
		}
		for _, op := range u.FileOps {
			p := op.HeadPath
			if p == "" {
				p = op.BasePath
			}
			paths = append(paths, p)
			if s := subsystemOf(p); s != "" && !subsystemSeen[s] {
				subsystemSeen[s] = true
			}
			if b := backendOf(p); b != "" {
				backends[b] = true
			}
		}
	}
	ev := ScanEvidence(paths)
	rec := map[string]any{
		"type":            "composite",
		"composite_id":    comp.ID,
		"title":           comp.Module,
		"source_clusters": clusters,
		"source_forks":    forks,
		"unit_ids":        comp.MemberIDs,
		"subsystems":      sortedKeys(subsystemSeen),
		"backends":        sortedKeys(backends),
		"adjacency":       comp.Adjacency,
		"evidence": map[string]any{
			"has_unit_tests": ev.HasTests,
			"has_docs":       ev.HasDocs,
			"has_benchmarks": ev.HasBench,
		},
	}
	if meta.ReplayRepo != "" || comp.ReplayStatus != "" {
		replay := map[string]any{"status": string(comp.ReplayStatus)}
		if meta.ReplayRepo != "" {
			replay["against_repo"] = meta.ReplayRepo
			replay["against_ref"] = meta.ReplayRef
		}
		rec["replay"] = replay
	}
	return rec
}

func hotspotRecord(h MissingExtensionPoint, index int, unitCluster map[string]string, byID map[string]ChangeUnit) map[string]any {
	clusterSeen := map[string]bool{}
	for _, id := range h.UnitIDs {
		if cl := unitCluster[id]; cl != "" {
			clusterSeen[cl] = true
		}
	}
	rec := map[string]any{
		"type":                      "hotspot",
		"hotspot_id":                h.Symbol,
		"kind":                      "missing_extension_point",
		"path":                      h.Path,
		"symbol":                    h.Symbol,
		"unit_ids":                  h.UnitIDs,
		"index":                     index,
		"independent_cluster_count": len(clusterSeen),
		"divergent_intent":          h.DivergentIntent != nil && *h.DivergentIntent,
	}
	return rec
}

func subsystemOf(p string) string {
	switch {
	case strings.Contains(p, "ggml-sycl"):
		return "ggml-sycl"
	case strings.Contains(p, "ggml-cuda"):
		return "ggml-cuda"
	case strings.Contains(p, "ggml-metal"):
		return "ggml-metal"
	case strings.Contains(p, "ggml-vulkan"):
		return "ggml-vulkan"
	case strings.HasPrefix(p, "src/"):
		return "llama"
	case strings.HasSuffix(p, "CMakeLists.txt"):
		return "cmake"
	case strings.HasPrefix(p, "tests/"):
		return "tests"
	default:
		return ""
	}
}

func backendOf(p string) string {
	switch {
	case strings.Contains(p, "ggml-cuda"):
		return "cuda"
	case strings.Contains(p, "ggml-metal"):
		return "metal"
	case strings.Contains(p, "ggml-sycl"):
		return "sycl"
	case strings.Contains(p, "ggml-vulkan"):
		return "vulkan"
	case strings.Contains(p, "ggml-cpu"):
		return "cpu"
	default:
		return ""
	}
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k, ok := range set {
		if ok && k != "" {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func minJaccard(ids []string, byID map[string]ChangeUnit) float64 {
	by := make(map[string]string, len(byID))
	for id, u := range byID {
		by[id] = u.PatchPreview
	}
	min := 1.0
	n := 0
	for i := range ids {
		for j := i + 1; j < len(ids); j++ {
			n++
			if s := Jaccard(by[ids[i]], by[ids[j]]); s < min {
				min = s
			}
		}
	}
	if n == 0 {
		return 0
	}
	return min
}

func gapRecord(g Gap) map[string]any {
	reason := g.Reason
	if reason == "comparison unavailable" {
		reason = "not_compared"
	}
	detail := g.Detail
	if detail == "" {
		detail = fmt.Sprintf("%s at stage %s", reason, g.Stage)
	}
	return map[string]any{
		"type":        "gap",
		"source_fork": g.SourceFork,
		"head_sha":    g.HeadSHA,
		"stage":       g.Stage,
		"path":        g.Path,
		"reason":      reason,
		"fatal":       reason == "no_common_ancestor" || reason == "fork_inaccessible" || reason == "api_error",
		"detail":      detail,
	}
}
