package atlas

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"
	"time"
)

// LedgerMeta is the provenance the stream can actually know. Empty fields are omitted.
type LedgerMeta struct {
	TargetRepo     string
	GeneratedAt    time.Time
	SocialDisabled bool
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
	if err := write(map[string]any{
		"type":           "meta",
		"schema_version": "atlas.v2",
		"slicer_version": SlicerVersion,
		"generated_at":   when.UTC().Format(time.RFC3339),
		"target_repo":    meta.TargetRepo,
		"census": map[string]any{
			"forks_discovered":               discovered,
			"forks_identical_or_behind":      len(dispositions),
			"unique_head_clusters":           len(aheadClusters),
			"clusters_with_novel_code":       novel,
			"clusters_upstream_sync_only":    syncOnly,
			"clusters_artifact_or_docs_only": artifactOnly,
		},
		"acquisition": map[string]any{"social_enrichment": socialState(meta.SocialDisabled)},
		"complete":    fatalCount(gaps) == 0,
	}, "meta"); err != nil {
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
			key := u.SourceFork + "\x00" + u.UnitID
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
	for _, cand := range syn.Candidates {
		if err := write(candidateRecord(cand, idByUnit, units), "candidate"); err != nil {
			return err
		}
	}
	for _, comp := range syn.Composites {
		if err := write(map[string]any{
			"type":         "composite",
			"composite_id": comp.ID,
			"unit_ids":     comp.MemberIDs,
			"adjacency":    comp.Adjacency,
		}, "composite"); err != nil {
			return err
		}
	}
	for i, h := range syn.Hotspots {
		if err := write(map[string]any{
			"type":       "hotspot",
			"hotspot_id": h.Symbol,
			"kind":       "missing_extension_point",
			"path":       h.Path,
			"symbol":     h.Symbol,
			"unit_ids":   h.UnitIDs,
			"index":      i,
		}, "hotspot"); err != nil {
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
			disp = append(disp, c)
			continue
		}
		if len(c.Units) == 0 && len(c.FilteredPaths) == 0 {
			if len(c.Gaps) == 0 {
				c.Gaps = []Gap{{SourceFork: firstFork(c), HeadSHA: c.HeadSHA, Stage: "discover", Reason: "not_compared"}}
			}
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
				gaps = append(gaps, g)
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
	return map[string]any{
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
}

func diffSource(c Cluster) string {
	if c.DiffSource != "" {
		return c.DiffSource
	}
	return "compare"
}

func artifactGroups(paths []string) []map[string]any {
	counts := map[string]int{}
	for _, p := range paths {
		counts[artifactCategory(p)]++
	}
	var out []map[string]any
	for cat, n := range counts {
		out = append(out, map[string]any{"pattern": cat, "file_count": n, "category": cat})
	}
	return out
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
		ops = append(ops, map[string]string{"path": p, "op": op.Op})
	}
	var spans []map[string]any
	for _, s := range u.FileSpans {
		spans = append(spans, map[string]any{"path": s.Path, "head_start": s.HeadStart, "base_start": s.BaseStart})
	}
	var symbols []string
	for _, a := range u.UpstreamAnchors {
		if a.Symbol != "" {
			symbols = append(symbols, a.Symbol)
		}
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
	if u.PatchLines != nil {
		rec["patch_lines"] = *u.PatchLines
	}
	if u.HasTests != nil {
		rec["has_tests"] = *u.HasTests
	}
	return rec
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

func candidateRecord(c CandidateFeature, unitCluster map[string]string, units []ChangeUnit) map[string]any {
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
	return map[string]any{
		"type":                     "candidate",
		"candidate_id":             c.ID,
		"independent_source_count": n,
		"cluster_ids":              clusters,
		"unit_ids":                 c.UnitIDs,
		"anchor":                   c.Anchor,
		"similarity": map[string]any{
			"basis":       "identifier_jaccard",
			"min_jaccard": minJaccard(c.UnitIDs, units),
		},
	}
}

func minJaccard(ids []string, units []ChangeUnit) float64 {
	by := map[string]string{}
	for _, u := range units {
		by[u.UnitID] = u.PatchPreview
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
	return map[string]any{
		"type":        "gap",
		"source_fork": g.SourceFork,
		"head_sha":    g.HeadSHA,
		"stage":       g.Stage,
		"path":        g.Path,
		"reason":      reason,
		"fatal":       reason == "no_common_ancestor" || reason == "fork_inaccessible" || reason == "api_error",
	}
}
