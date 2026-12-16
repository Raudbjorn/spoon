package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/forksops"
	"github.com/svnbjrn/spoon/internal/tui/keymap"
	"github.com/svnbjrn/spoon/internal/tui/ui"
)

// ExportData is the top-level JSON export structure.
type ExportData struct {
	Parent     ExportParent `json:"parent"`
	ExportedAt string       `json:"exported_at"`

	// Degraded means at least one exported row lacks a full comparison.
	// Check each row for available branch evidence. Listing reports network coverage separately.
	Degraded      bool `json:"degraded"`
	EnrichedCount int  `json:"enriched_count"`
	TotalCount    int  `json:"total_count"`

	// RankReport is the pool-level shortlist summary (pool size, POTH,
	// cPOTH_k) the per-fork rank blocks are relative to; absent when nothing
	// was ranked. Same shape as the spn rank_report details.
	RankReport *forksops.RankReport `json:"rank_report,omitempty"`

	// Listing says how complete the fork list behind this export is. The
	// counts above cover only the exported rows; a listing that fell short
	// of the provider's own fork count means forks missing from the list
	// entirely, which no enrichment can recover.
	Listing *ExportListing `json:"listing,omitempty"`

	Forks []ExportFork `json:"forks"`
}

// ExportListing summarises the fork-list acquisition for an export.
type ExportListing struct {
	Scope            string                        `json:"scope,omitempty"`
	CapReason        string                        `json:"cap_reason,omitempty"`
	Unresolved       int                           `json:"unresolved,omitempty"`
	Related          []forge.RelatedRepoOutcome    `json:"related,omitempty"`
	RelatedDiscovery *forge.RelatedDiscoveryReport `json:"related_discovery,omitempty"`
	// Listed is the number of unique forks spoon listed for the repo.
	Listed int `json:"listed"`
	// Expected is the provider's own count of direct forks; 0 when unknown.
	Expected int `json:"expected,omitempty"`
	// RepeatsDropped counts rows the provider returned more than once.
	RepeatsDropped int `json:"repeats_dropped"`
	// Unreachable counts listed forks dropped because their repository no
	// longer exists (deleted, disabled or hidden); they are not in Forks.
	Unreachable int    `json:"unreachable,omitempty"`
	Method      string `json:"method,omitempty"`
}

// exportListing builds the Listing block, or nil when no acquisition report
// was captured (e.g. a fork list served from the store cache).
//
// surviving is the number of rows still in the table. Listed counts every
// unique fork the provider returned, including rows later dropped as
// unreachable, so the three figures reconcile: the report's own count when it
// has one, otherwise the surviving rows plus the dropped ones.
func exportListing(report *forge.AcquisitionReport, surviving, unreachable int) *ExportListing {
	if report == nil {
		return nil
	}
	listed := report.UniqueRows
	if listed == 0 && len(report.Related) == 0 {
		listed = surviving + unreachable
	}
	return &ExportListing{
		Scope:            report.Scope,
		CapReason:        report.CapReason,
		Unresolved:       report.Unresolved,
		Related:          report.Related,
		RelatedDiscovery: report.RelatedDiscovery,
		Listed:           listed,
		Expected:         report.ExpectedRows,
		RepeatsDropped:   report.DuplicateRows,
		Unreachable:      unreachable,
		Method:           report.Method,
	}
}

// ExportParent describes the parent repository.
type ExportParent struct {
	FullName      string `json:"full_name"`
	URL           string `json:"url"`
	Stars         int    `json:"stars"`
	DefaultBranch string `json:"default_branch"`
}

// ExportFork is the per-fork export data.
type ExportFork struct {
	Touching                map[string]any              `json:"touching,omitempty"`
	Relationship            *forge.RelationshipEvidence `json:"relationship,omitempty"`
	ComparisonUnavailable   string                      `json:"comparison_unavailable,omitempty"`
	RelationshipInvalidated bool                        `json:"relationship_invalidated,omitempty"`
	FullName                string                      `json:"full_name"`
	URL                     string                      `json:"url"`
	CompareURL              string                      `json:"compare_url"`
	Owner                   string                      `json:"owner"`
	Stars                   int                         `json:"stars"`
	Forks                   int                         `json:"forks"`
	OpenIssues              int                         `json:"open_issues"`
	Language                string                      `json:"language,omitempty"`
	PushedAt                string                      `json:"pushed_at"`
	// CreatedAt is omitted rather than emitted as the zero time. Not every
	// provider path supplies it, and "0001-01-01T00:00:00Z" reads as real data.
	CreatedAt string `json:"created_at,omitempty"`

	// Enriched means the compare ran. A last-touch skip can still supply
	// branch divergence, with files_unfetched and no file totals.
	Enriched bool `json:"enriched"`

	Heat        ExportHeat        `json:"heat"`
	Rank        *ExportRank       `json:"rank,omitempty"`
	Components  []ExportComponent `json:"components,omitempty"`
	Divergence  *ExportDiv        `json:"divergence,omitempty"`
	LoneWolf    *ExportLoneWolf   `json:"lone_wolf,omitempty"`
	WhyDistinct []string          `json:"why_distinct"`

	// Cluster + novelty fields (T9). Cluster fields use omitempty +
	// clusterId-presence gating: a fork without a clusterId has NO cluster
	// fields in JSON; a clustered fork with zero novelty has noveltyScore: 0
	// (gated at the serializer level in cmd/spn/forks.go for the NDJSON path).
	// In this snake_case-style export, all cluster fields use omitempty so
	// consumers can distinguish "not computed" from "computed and zero".
	ClusterID          string  `json:"cluster_id,omitempty"`
	ClusterLabel       string  `json:"cluster_label,omitempty"`
	NoveltyScore       float64 `json:"novelty_score,omitempty"`
	ClusterMemberCount int     `json:"cluster_member_count,omitempty"`
	ChangeImpact       float64 `json:"change_impact,omitempty"`

	// Sibling fields identify forks carrying the SAME work, which is common in a
	// fork network: a popular fork gets re-forked, or many forks branch from one
	// pre-restructure commit and all report an identical diff. Detection runs on
	// the model (duplicates.go) and is unrelated to the embedder-backed
	// cluster_* fields above. There are two tiers:
	//
	// Confirmed (proof): the forks share commit identity — a branch fingerprint
	// ("f:") or the compared head SHA ("h:"). Only these get the
	// group/count/primary trio; the primary is the member a consumer may keep
	// when folding the rest.
	//
	// Candidate (signal): the forks merely report the same diff shape ("d:" —
	// commit, file and line counts). They get only SiblingCandidate — never a
	// primary — because equal totals do not prove equal work. Consumers must
	// verify before collapsing candidate rows.
	//
	// Rows are never dropped — collapsing is the consumer's decision.
	SiblingGroup     string `json:"sibling_group,omitempty"`
	SiblingCount     int    `json:"sibling_count,omitempty"`
	SiblingPrimary   bool   `json:"sibling_primary,omitempty"`
	SiblingCandidate string `json:"sibling_candidate,omitempty"`
}

// ExportLoneWolf is the lone wolf signal export (v2 shape).
type ExportLoneWolf struct {
	Detected          bool    `json:"detected"`
	Strength          float64 `json:"strength"`
	Archetype         string  `json:"archetype"`
	Label             string  `json:"label"`
	EffectiveContribs int     `json:"effectiveContribs"`
	MeaningfulCommits int     `json:"meaningfulCommits"`
	MNA               int     `json:"mna"`
	CommitSpanDays    float64 `json:"commitSpanDays"`
	FileSpread        float64 `json:"fileSpread"`
	RevertCount       int     `json:"revertCount"`
	IsSquash          bool    `json:"isSquash"`
	MsgQualityScore   float64 `json:"msgQualityScore"`
}

// ExportRank is the shortlist rank section, present when the fork was in
// the ranked pool at export time. Mirrors the `spn forks list --shortlist`
// record fields (docs/ranking.md).
type ExportRank struct {
	ExpectedRank float64 `json:"expected_rank"`
	PScore       float64 `json:"p_score"`
	PTopK        float64 `json:"p_top_k"`
	PFirst       float64 `json:"p_first"`
	RankLo       int     `json:"rank_lo"`
	RankHi       int     `json:"rank_hi"`
	TieBand      bool    `json:"tie_band"`
}

// ExportHeat is the heat score section.
type ExportHeat struct {
	Score      float64   `json:"score"`
	Tier       int       `json:"tier"`
	Confidence float64   `json:"confidence"`
	Trust      float64   `json:"trust,omitempty"`
	TierScores []float64 `json:"tier_scores,omitempty"`
	Penalties  []string  `json:"penalties,omitempty"`
}

// ExportComponent is one entry in the per-fork component breakdown.
type ExportComponent struct {
	Name   string  `json:"name"`
	Points float64 `json:"points"`
	Max    float64 `json:"max"`
	Raw    float64 `json:"raw"`
}

// ExportFileTotals is absent when files were never requested. Measured zeros stay visible.
type ExportFileTotals struct {
	FilesChanged int `json:"files_changed"`
	Additions    int `json:"additions"`
	Deletions    int `json:"deletions"`
}

// ExportDiv is the divergence data from compare.
type ExportDiv struct {
	FilesTruncated       bool   `json:"files_truncated,omitempty"`
	FilesTruncatedReason string `json:"files_truncated_reason,omitempty"`
	BaselineRepo         string `json:"baseline_repo,omitempty"`
	BaselineBranch       string `json:"baseline_branch,omitempty"`
	UpstreamHeadSHA      string `json:"upstream_head_sha,omitempty"`
	Source               string `json:"source,omitempty"`
	Ahead                int    `json:"ahead"`
	Behind               int    `json:"behind"`
	ComparedBranch       string `json:"compared_branch,omitempty"`
	FilesUnfetched       bool   `json:"files_unfetched,omitempty"`
	*ExportFileTotals

	// The fields below are already computed during T2 and feed the heat score,
	// but were previously dropped on the way to the export. They are what a
	// consumer needs to triage a fork without re-fetching the compare.
	//
	// Upstreamed is the strongest single signal: the fork's work is already
	// merged upstream, so its divergence is historical and not worth reviewing.
	Upstreamed   bool    `json:"upstreamed,omitempty"`
	UpstreamedPR int     `json:"upstreamed_pr,omitempty"`
	MNA          int     `json:"mna,omitempty"`
	FeatureRatio float64 `json:"feature_commit_ratio,omitempty"`
	IsBranchWork bool    `json:"is_branch_work,omitempty"`
	ActiveBranch string  `json:"active_branch,omitempty"`
	BaseSHA      string  `json:"base_sha,omitempty"`
	HeadSHA      string  `json:"head_sha,omitempty"`
}

type exportDoneMsg struct {
	path string
	err  error
}

// defaultExportPath returns a default filename for the export.
func (m *Model) defaultExportPath() string {
	if m.parent == nil {
		return "spoon-export.json"
	}
	repoName := strings.ReplaceAll(m.parent.FullName, "/", "-")
	return fmt.Sprintf("spoon-export-%s-%s.json",
		repoName, time.Now().Format("2006-01-02"))
}

// promptExportMarked stages marked forks and shows the path prompt.
func (m *Model) promptExportMarked() tea.Cmd {
	if m.parent == nil {
		return nil
	}

	var toExport []ScoredFork
	for _, f := range m.forks {
		if f.Marked {
			toExport = append(toExport, f)
		}
	}
	if len(toExport) == 0 {
		m.errMsg = "No forks marked - use Space to mark, then e to export"
		m.errMsgTime = time.Now()
		return nil
	}

	m.exportForks = toExport
	m.exportPath = m.defaultExportPath()
	m.exportCursor = len([]rune(m.exportPath))
	m.view = viewExportPath
	return nil
}

// promptExportAll stages all forks and shows the path prompt.
func (m *Model) promptExportAll() tea.Cmd {
	if m.parent == nil || len(m.forks) == 0 {
		return nil
	}

	toExport := make([]ScoredFork, len(m.forks))
	copy(toExport, m.forks)
	m.exportForks = toExport
	m.exportPath = m.defaultExportPath()
	m.exportCursor = len([]rune(m.exportPath))
	m.view = viewExportPath
	return nil
}

// handleExportPathKey handles input in the export path prompt.
func (m *Model) handleExportPathKey(key string, typed string) (tea.Model, tea.Cmd) {
	action := keymap.Dispatch(keymap.MainExport, key)
	switch action {
	case keymap.Submit:
		path := strings.TrimSpace(m.exportPath)
		if path == "" {
			m.view = viewTable
			return m, nil
		}
		cmd := m.doExport(m.exportForks, path)
		m.exportForks = nil
		m.view = viewTable
		return m, cmd
	case keymap.Back:
		m.exportForks = nil
		m.view = viewTable
	default:
		m.exportPath, m.exportCursor, _ = lineEdit(m.exportPath, m.exportCursor, action, typed)
	}
	return m, nil
}

// viewExportPath renders the export path prompt.
func (m Model) viewExportPath() string {
	var b strings.Builder
	b.WriteString("\n")
	count := len(m.exportForks)
	b.WriteString(fmt.Sprintf("  Exporting %d fork(s) to JSON\n", count))
	// Export deliberately ignores the filter -- marks are global and `E` means
	// all forks -- so say so here, where the user can still back out, rather
	// than let a filtered view imply a filtered export.
	if m.filter != "" {
		b.WriteString(fmt.Sprintf("  %s\n", m.styles().help.Render(
			fmt.Sprintf("filter %q is active but does not limit this export", m.filter))))
	}
	b.WriteString("\n")
	b.WriteString("  Save to: " + ui.Input(m.themeContext(), ui.InputState{
		Value: m.exportPath, Cursor: m.exportCursor, Focused: true, Enabled: true,
	}, ui.ContentWidth(m.width)-13) + "\n\n")
	b.WriteString("  " + ui.KeyLegend(m.themeContext(), ui.ContentWidth(m.width)-2, keymap.MainExport) + "\n")
	return b.String()
}

func (m *Model) doExport(toExport []ScoredFork, filename string) tea.Cmd {
	parent := m.parent
	auth := m.auth
	listing := exportListing(m.acquisition, len(m.forks), m.unreachable)
	rank := m.shortlist
	return func() tea.Msg {
		data := buildExport(parent, auth, toExport, listing, rank)
		jsonData, err := json.MarshalIndent(data, "", "  ")
		if err != nil {
			return exportDoneMsg{err: err}
		}

		err = os.WriteFile(filename, jsonData, 0644)
		return exportDoneMsg{path: filename, err: err}
	}
}

// ScanExport groups the selected CLI rows before building the same document as the TUI.
func ScanExport(parent *forge.ParentData, auth forge.AuthInfo, rows []ScoredFork, report *forge.AcquisitionReport, rank *forksops.RankReport, total int) ExportData {
	m := Model{forks: rows}
	m.assignDuplicateGroups()
	return buildExport(parent, auth, rows, exportListing(report, total, 0), rank)
}

func buildExport(parent *forge.ParentData, auth forge.AuthInfo, rows []ScoredFork, listing *ExportListing, rank *forksops.RankReport) ExportData {
	data := ExportData{
		Listing: listing,
		Parent: ExportParent{
			FullName:      parent.FullName,
			URL:           parent.URL,
			Stars:         parent.Stars,
			DefaultBranch: parent.DefaultBranch,
		},
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		RankReport: rank,
	}

	data.Forks = make([]ExportFork, 0, len(rows))
	for _, sf := range rows {
		data.Forks = append(data.Forks, BuildExportFork(parent, auth, sf))
		if sf.Enriched {
			data.EnrichedCount++
		}
	}
	data.TotalCount = len(data.Forks)
	data.Degraded = data.EnrichedCount < data.TotalCount
	return data
}

func (sf ScoredFork) compareURL(parent *forge.ParentData, auth forge.AuthInfo) string {
	if sf.Fork.IsRelated() {
		return ""
	}
	compareBase, compareBranch := parent.FullName, parent.DefaultBranch
	if parent.SourceFullPath != "" {
		compareBase = parent.SourceFullPath
		if parent.SourceDefaultBranch != "" {
			compareBranch = parent.SourceDefaultBranch
		}
	}

	branch := sf.Fork.DefaultBranch
	if t2 := sf.T2; t2 != nil {
		if t2.ComparedBranch != "" {
			branch = t2.ComparedBranch
		} else if t2.IsBranchWork && t2.ActiveBranch != "" {
			branch = t2.ActiveBranch
		}
	}
	return forge.CompareURL(auth.Provider, auth.Host, compareBase, compareBranch, sf.Fork.Owner, branch)
}

// BuildExportFork converts one scored row for JSON documents and NDJSON streams.
func BuildExportFork(parent *forge.ParentData, auth forge.AuthInfo, sf ScoredFork) ExportFork {
	efHeat := ExportHeat{
		Score:      sf.Heat.Score,
		Tier:       sf.Heat.Tier,
		Confidence: sf.Heat.Confidence,
		Trust:      sf.Heat.Trust,
		Penalties:  sf.Heat.Penalties,
	}
	if sf.Heat.TierScores != [3]float64{} {
		ts := sf.Heat.TierScores
		efHeat.TierScores = ts[:]
	}

	ef := ExportFork{
		Touching:                sf.Touching,
		Relationship:            sf.Fork.Relationship,
		ComparisonUnavailable:   sf.ComparisonUnavailable,
		RelationshipInvalidated: sf.RelationshipInvalidated,
		FullName:                sf.Fork.ID,
		URL:                     sf.Fork.URL,
		Owner:                   sf.Fork.Owner,
		Stars:                   sf.Fork.Stars,
		Forks:                   sf.Fork.SubForkCount,
		OpenIssues:              sf.Fork.OpenIssues,
		Language:                sf.Fork.Language,
		PushedAt:                sf.Fork.PushedAt.Format(time.RFC3339),
		CreatedAt:               formatOptionalTime(sf.Fork.CreatedAt),
		Enriched:                sf.Enriched,
		Heat:                    efHeat,
		Rank:                    exportRank(sf.Rank),
		CompareURL:              sf.compareURL(parent, auth),
	}
	ef.Divergence = forgeT2ToExportDiv(sf.T2)
	if ef.Divergence != nil && sf.T2FilesUnfetched {
		ef.Divergence.FilesUnfetched = true
		ef.Divergence.ExportFileTotals = nil
	}

	// Components (v2 point budget breakdown).
	if len(sf.Heat.Components) > 0 {
		ef.Components = make([]ExportComponent, 0, len(sf.Heat.Components))
		for _, c := range sf.Heat.Components {
			ef.Components = append(ef.Components, ExportComponent{
				Name:   c.Name,
				Points: c.Points,
				Max:    c.Max,
				Raw:    c.Raw,
			})
		}
	}

	// Cluster + novelty fields (populated only if the cluster
	// pipeline produced results for this fork).
	ef.ClusterID = sf.Heat.ClusterID
	ef.ClusterLabel = sf.Heat.ClusterLabel
	ef.NoveltyScore = sf.Heat.NoveltyScore
	ef.ClusterMemberCount = sf.Heat.ClusterMemberCount
	ef.ChangeImpact = sf.Heat.ChangeImpact

	// Lone wolf (v2)
	if sf.Heat.LoneWolfV2 != nil && sf.Heat.LoneWolfV2.Detected {
		lw := sf.Heat.LoneWolfV2
		ef.LoneWolf = &ExportLoneWolf{
			Detected:          true,
			Strength:          lw.Strength,
			Archetype:         lw.Archetype.String(),
			Label:             lw.Label,
			EffectiveContribs: lw.EffectiveContribs,
			MeaningfulCommits: lw.MeaningfulCommits,
			MNA:               lw.MNA,
			CommitSpanDays:    lw.CommitSpanDays,
			FileSpread:        lw.FileSpread,
			RevertCount:       lw.RevertCount,
			IsSquash:          lw.IsSquash,
			MsgQualityScore:   lw.MsgQualityScore,
		}
	}

	ef.WhyDistinct = GenerateWhyDistinct(sf, parent)

	// Grouping is computed on the model (duplicates.go) so the export
	// and the screen cannot disagree about what is a duplicate.
	ef.SiblingGroup = sf.SiblingGroup
	ef.SiblingCount = sf.SiblingCount
	ef.SiblingPrimary = sf.SiblingPrimary
	ef.SiblingCandidate = sf.SiblingCandidate

	return ef
}

// GenerateWhyDistinct produces human-readable reasons why a fork is distinct.
func GenerateWhyDistinct(sf ScoredFork, parent *forge.ParentData) []string {
	var reasons []string

	// From compare data
	if sf.T2 != nil {
		t2 := sf.T2
		if t2.AheadCount > 0 {
			reasons = append(reasons, fmt.Sprintf("+%d commits ahead of upstream", t2.AheadCount))
		}
		if len(t2.Diffs) > 0 {
			reasons = append(reasons, fmt.Sprintf("%d files changed", len(t2.Diffs)))
		}
		totalAdds := 0
		for _, d := range t2.Diffs {
			totalAdds += d.Additions
		}
		if totalAdds > 100 {
			reasons = append(reasons, fmt.Sprintf("+%d lines added", totalAdds))
		}
		authors := forge.UniqueAuthors(t2.Commits)
		if len(authors) == 1 {
			reasons = append(reasons, "Single contributor")
		} else if len(authors) > 1 {
			reasons = append(reasons, fmt.Sprintf("%d contributors", len(authors)))
		}
	}

	// Lone wolf (v2)
	if sf.Heat.LoneWolfV2 != nil && sf.Heat.LoneWolfV2.Detected {
		lw := sf.Heat.LoneWolfV2
		archetype := lw.Label
		if lw.Archetype.String() != "" {
			archetype = lw.Archetype.String()
		}
		reasons = append(reasons, fmt.Sprintf("%s: strength %.0f%%", archetype, lw.Strength*100))
	}

	// From fork metadata
	if sf.Fork.Stars > 0 {
		reasons = append(reasons, fmt.Sprintf("%d stars", sf.Fork.Stars))
	}
	if sf.Fork.Description != "" && parent != nil && sf.Fork.Description != parent.Description {
		reasons = append(reasons, fmt.Sprintf("Custom description: %q", truncate(sf.Fork.Description, 60)))
	}

	pushed := relativeTimeSince(sf.Fork.PushedAt)
	reasons = append(reasons, "Last pushed "+pushed)

	// Limit to 5 reasons
	if len(reasons) > 5 {
		reasons = reasons[:5]
	}

	return reasons
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

// exportRank maps the in-memory rank summary to its export shape; nil in,
// nil out, so unranked rows omit the block rather than emitting zeros.
func exportRank(r *forksops.RankStats) *ExportRank {
	if r == nil {
		return nil
	}
	return &ExportRank{
		ExpectedRank: r.ExpectedRank, PScore: r.PScore, PTopK: r.PTopK, PFirst: r.PFirst,
		RankLo: r.Lo, RankHi: r.Hi, TieBand: r.TieBand,
	}
}
