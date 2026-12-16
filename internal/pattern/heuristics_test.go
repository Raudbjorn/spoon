package pattern

import (
	"strings"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/repo"
)

var testNow = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

func commit(sha, msg string, daysAgo int, files ...string) forge.AheadCommit {
	c := forge.AheadCommit{
		SHA:       sha,
		Message:   msg,
		Timestamp: testNow.Add(-time.Duration(daysAgo) * 24 * time.Hour),
	}
	for _, f := range files {
		c.Files = append(c.Files, forge.FileDiff{Path: f, Additions: 5, Deletions: 1})
	}
	return c
}

func TestAnalyzeNilT2RecordsGap(t *testing.T) {
	p := Analyze(Inputs{Now: testNow})
	if p == nil {
		t.Fatal("Analyze returned nil")
	}
	if p.Aliveness.Verdict != VerdictInsufficient {
		t.Errorf("verdict = %q, want %q", p.Aliveness.Verdict, VerdictInsufficient)
	}
	if len(p.Unavailable) == 0 {
		t.Error("nil T2 must be recorded in Unavailable, not silently zero")
	}
}

func TestAlivenessLivingWhenSettled(t *testing.T) {
	t2 := &forge.T2Data{
		Performed: true, AheadCount: 3,
		Commits: []forge.AheadCommit{
			commit("a1", "add provider registry", 120, "internal/reg/reg.go"),
			commit("a2", "wire registry into router", 110, "internal/router/route.go"),
			commit("a3", "document registry usage", 100, "docs/registry.md"),
		},
		Diffs: []forge.FileDiff{{Path: "internal/reg/reg.go", Additions: 100, Deletions: 2}},
	}
	p := Analyze(Inputs{T2: t2, Now: testNow})
	if p.Aliveness.Verdict != VerdictLiving {
		t.Errorf("verdict = %q, want %q (signals: %v)", p.Aliveness.Verdict, VerdictLiving, p.Aliveness.Signals)
	}
	if p.Aliveness.QuietDays < 90 {
		t.Errorf("QuietDays = %d, want >= 90", p.Aliveness.QuietDays)
	}
}

func TestAlivenessDeadOnReeruptionWithFixTail(t *testing.T) {
	t2 := &forge.T2Data{
		Performed: true, AheadCount: 4,
		Commits: []forge.AheadCommit{
			commit("a1", "fix token refresh", 60, "internal/auth/token.go"),
			commit("a2", "add streaming support", 50, "internal/stream/s.go"),
			commit("a3", "fix token refresh again", 40, "internal/auth/token.go"),
			commit("a4", "fix race in token refresh", 10, "internal/auth/token.go"),
		},
	}
	p := Analyze(Inputs{T2: t2, Now: testNow})
	if p.Aliveness.Verdict != VerdictDead {
		t.Errorf("verdict = %q, want %q (signals: %v)", p.Aliveness.Verdict, VerdictDead, p.Aliveness.Signals)
	}
	if p.Aliveness.ReeruptionCount != 1 {
		t.Errorf("ReeruptionCount = %d, want 1", p.Aliveness.ReeruptionCount)
	}
	found := false
	for _, m := range p.Misfits {
		if m.Kind == "re-eruption" && strings.Contains(m.Evidence, "internal/auth/token.go") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected re-eruption misfit citing the path, got %+v", p.Misfits)
	}
}

func TestAlivenessDeadOnDoubleRevert(t *testing.T) {
	t2 := &forge.T2Data{
		Performed: true, AheadCount: 4,
		Commits: []forge.AheadCommit{
			commit("a1", "add cache layer", 90),
			commit("a2", `Revert "add cache layer"`, 80),
			commit("a3", "add cache layer take two", 70),
			commit("a4", `Revert "add cache layer take two"`, 60),
		},
	}
	p := Analyze(Inputs{T2: t2, Now: testNow})
	if p.Aliveness.Verdict != VerdictDead {
		t.Errorf("verdict = %q, want %q", p.Aliveness.Verdict, VerdictDead)
	}
	if p.Aliveness.RevertCount != 2 {
		t.Errorf("RevertCount = %d, want 2", p.Aliveness.RevertCount)
	}
}

func TestAlivenessInsufficientOnTinyRecord(t *testing.T) {
	t2 := &forge.T2Data{
		Performed: true, AheadCount: 1,
		Commits: []forge.AheadCommit{commit("a1", "fix typo", 5)},
	}
	p := Analyze(Inputs{T2: t2, Now: testNow})
	if p.Aliveness.Verdict != VerdictInsufficient {
		t.Errorf("verdict = %q, want %q", p.Aliveness.Verdict, VerdictInsufficient)
	}
}

func TestReeruptionFallsBackToSubjectsWithoutFiles(t *testing.T) {
	t2 := &forge.T2Data{
		Performed: true, AheadCount: 3,
		Commits: []forge.AheadCommit{
			{SHA: "a1", Message: "fix crash on empty input (#1)", Timestamp: testNow.Add(-50 * 24 * time.Hour)},
			{SHA: "a2", Message: "add feature x", Timestamp: testNow.Add(-40 * 24 * time.Hour)},
			{SHA: "a3", Message: "Fix crash on empty input", Timestamp: testNow.Add(-30 * 24 * time.Hour)},
		},
	}
	p := Analyze(Inputs{T2: t2, Now: testNow})
	if p.Aliveness.ReeruptionCount != 1 {
		t.Errorf("ReeruptionCount = %d, want 1 (subject-level)", p.Aliveness.ReeruptionCount)
	}
	gapNoted := false
	for _, u := range p.Unavailable {
		if strings.Contains(u, "per-commit files") {
			gapNoted = true
		}
	}
	if !gapNoted {
		t.Errorf("missing per-commit files must be recorded in Unavailable, got %v", p.Unavailable)
	}
}

func TestSeamsConcentrationAndScale(t *testing.T) {
	t2 := &forge.T2Data{
		Performed: true, AheadCount: 3,
		Commits: []forge.AheadCommit{
			commit("a1", "rework router core", 100),
			commit("a2", "more router work", 95),
			commit("a3", "router docs", 90),
		},
		Diffs: []forge.FileDiff{
			{Path: "internal/router/route.go", Additions: 400, Deletions: 100},
			{Path: "internal/router/match.go", Additions: 200, Deletions: 50},
			{Path: "docs/router.md", Additions: 30, Deletions: 0},
		},
	}
	cen := &repo.DirectoryCentrality{DirScore: map[string]float64{"internal/router/": 0.8, "docs/": 0.05}}
	p := Analyze(Inputs{T2: t2, Now: testNow, Centrality: cen})

	if len(p.Seams) == 0 || p.Seams[0].Dir != "internal/router/" {
		t.Fatalf("top seam = %+v, want internal/router/", p.Seams)
	}
	if !p.Seams[0].CentralityKnown || p.Seams[0].Centrality != 0.8 {
		t.Errorf("top seam centrality = %+v, want known 0.8", p.Seams[0])
	}
	if p.SeamConcentration < 0.9 {
		t.Errorf("SeamConcentration = %f, want > 0.9 (750 of 780 lands on one seam)", p.SeamConcentration)
	}
	if p.Scale != ScaleStructural || p.ScaleBasis != "centrality" {
		t.Errorf("scale = %q/%q, want %q/centrality", p.Scale, p.ScaleBasis, ScaleStructural)
	}
}

func TestNewSeamIsUnknownNotZero(t *testing.T) {
	// A fork that grows a new directory (unknown to upstream centrality) and
	// wires it into a core file: the new seam must be reported as
	// centrality-unknown — not "known, zero" — and the scale must come from
	// the strongest KNOWN seam, not get dragged to local by the new one.
	t2 := &forge.T2Data{
		Performed: true, AheadCount: 3,
		Commits: []forge.AheadCommit{
			commit("a1", "add everything-search backend", 100),
			commit("a2", "wire backend into scan entry point", 95),
			commit("a3", "backend docs", 90),
		},
		Diffs: []forge.FileDiff{
			{Path: "src/newbackend/engine.go", Additions: 700, Deletions: 0},
			{Path: "src/newbackend/query.go", Additions: 100, Deletions: 0},
			{Path: "src/main.go", Additions: 50, Deletions: 10},
		},
	}
	cen := &repo.DirectoryCentrality{DirScore: map[string]float64{"src/": 0.6}}
	p := Analyze(Inputs{T2: t2, Now: testNow, Centrality: cen})

	if len(p.Seams) < 2 {
		t.Fatalf("seams = %+v, want 2", p.Seams)
	}
	top := p.Seams[0]
	if top.Dir != "src/newbackend/" || top.CentralityKnown {
		t.Errorf("top seam = %+v, want src/newbackend/ with CentralityKnown=false", top)
	}
	if p.Scale != ScaleStructural || p.ScaleBasis != "centrality" {
		t.Errorf("scale = %q/%q, want %q/centrality from the known src/ seam", p.Scale, p.ScaleBasis, ScaleStructural)
	}
	noted := false
	for _, u := range p.Unavailable {
		if strings.Contains(u, "absent from upstream centrality") {
			noted = true
		}
	}
	if !noted {
		t.Errorf("unknown seam must be recorded in Unavailable, got %v", p.Unavailable)
	}
}

func TestScaleWithoutCentralityIsBreadthOnlyAndRecorded(t *testing.T) {
	t2 := &forge.T2Data{
		Performed: true, AheadCount: 0,
		Diffs: []forge.FileDiff{
			{Path: "docs/a.md", Additions: 10},
			{Path: "docs/b.md", Additions: 10},
		},
	}
	p := Analyze(Inputs{T2: t2, Now: testNow})
	if p.Scale != ScaleLocal || p.ScaleBasis != "breadth-only" {
		t.Errorf("scale = %q/%q, want %q/breadth-only", p.Scale, p.ScaleBasis, ScaleLocal)
	}
	noted := false
	for _, u := range p.Unavailable {
		if strings.Contains(u, "centrality unavailable") {
			noted = true
		}
	}
	if !noted {
		t.Errorf("missing centrality must be recorded in Unavailable, got %v", p.Unavailable)
	}
}

func TestIncompleteEvidenceDoesNotAssertNegativeSignals(t *testing.T) {
	t2 := &forge.T2Data{
		Commits:    []forge.AheadCommit{commit("a", "one", 80), commit("b", "two", 70), commit("c", "three", 60)},
		Diffs:      []forge.FileDiff{{Path: "src/a.go", Additions: 10}},
		AheadCount: 3,
	}
	for _, tc := range []string{"unperformed", "partial", "missing timestamp", "missing message"} {
		switch tc {
		case "partial":
			t2.Performed, t2.FilesTruncated, t2.AheadCount = true, true, 5
		case "missing timestamp":
			t2.AheadCount = 3
			t2.Commits[0].Timestamp = time.Time{}
		case "missing message":
			t2.Commits[0] = commit("a", " ", 80)
		}
		p := Analyze(Inputs{T2: t2, Now: testNow})
		if len(p.Unavailable) == 0 || p.Aliveness.Verdict != VerdictInsufficient || p.Aliveness.CommitSignals != nil || p.Scale != "" || p.Seams != nil {
			t.Fatalf("%s: %+v", tc, p)
		}
	}
}

func TestPartialFilesFallBackToSubjects(t *testing.T) {
	t2 := &forge.T2Data{Performed: true, AheadCount: 3, Commits: []forge.AheadCommit{
		commit("a", "fix race #12", 50, "src/a.go"), commit("b", "docs", 45), commit("c", "fix race #15", 40),
	}}
	p := Analyze(Inputs{T2: t2, Now: testNow})
	if len(p.Misfits) != 1 || p.Misfits[0].Kind != "recurring-fix-subject" || p.Aliveness.Verdict != VerdictDead {
		t.Fatalf("incomplete per-commit files hid recurrence: %+v", p)
	}
}

func TestScaleIncludesSmallCoreSeam(t *testing.T) {
	t2 := &forge.T2Data{Performed: true}
	for _, path := range []string{"docs/a", "docs/b", "docs/c", "docs/d", "src/core"} {
		t2.Diffs = append(t2.Diffs, forge.FileDiff{Path: path + "/x", Additions: 1})
	}
	p := Analyze(Inputs{T2: t2, Now: testNow, Centrality: &repo.DirectoryCentrality{DirScore: map[string]float64{"src/core/": .8}}})
	if len(p.Seams) != maxSeams || p.Scale != ScaleStructural || p.ScaleBasis != "centrality" {
		t.Fatalf("lost low-volume core seam: %+v", p)
	}
}

func TestCappedMergeBaseWalkDoesNotImplyCompleteHistory(t *testing.T) {
	// Gitea reports the observed length as AheadCount when it cannot reach
	// a merge base. A separate history flag distinguishes a file-only cap.
	t2 := &forge.T2Data{Performed: true, FilesTruncated: true, CommitsTruncated: true, AheadCount: 3, Commits: []forge.AheadCommit{
		commit("a", "one", 80), commit("b", "two", 70), commit("c", "three", 60),
	}}
	p := Analyze(Inputs{T2: t2, Now: testNow})
	if p.Aliveness.Verdict != VerdictInsufficient || p.Aliveness.CommitSignals != nil {
		t.Fatalf("judged a partial walk: %+v", p.Aliveness)
	}
	t2.CommitsTruncated = false
	t2.BaseSHA, t2.HeadSHA = "base", "c"
	p = Analyze(Inputs{T2: t2, Now: testNow})
	if p.Aliveness.Verdict != VerdictLiving || p.Seams != nil {
		t.Fatalf("lost valid history under a file-only cap: %+v", p)
	}
}

func TestAnalyzePreservesComparisonOrderAndMessages(t *testing.T) {
	t2 := &forge.T2Data{Performed: true, AheadCount: 2, Commits: []forge.AheadCommit{
		commit("b", "add cache\nbody", 10), commit("a", "fix refresh", 20),
	}}
	Analyze(Inputs{T2: t2, Now: testNow})
	if t2.Commits[0].SHA != "b" || t2.Commits[0].Message != "add cache\nbody" {
		t.Fatal("profile changed the comparison shared with export and persistence")
	}
}

func TestMixedSeamKeepsKnownCoreImpact(t *testing.T) {
	// A fake maximum-based scorer hid the directory backend's averaging of
	// known and unknown paths within a single two-level display group.
	t2 := &forge.T2Data{Performed: true, Diffs: []forge.FileDiff{
		{Path: "src/runtime/core/main.go", Additions: 2},
		{Path: "src/runtime/new/new.go", Additions: 3},
	}}
	c := &repo.DirectoryCentrality{DirScore: map[string]float64{"src/runtime/": .3, "src/runtime/core/": .8}}
	p := Analyze(Inputs{T2: t2, Now: testNow, Centrality: c})
	if len(p.Seams) != 1 || !p.Seams[0].CentralityKnown || p.Seams[0].Centrality != .8 || p.Scale != ScaleStructural ||
		!strings.Contains(strings.Join(p.Unavailable, " "), "absent from upstream centrality") {
		t.Fatalf("missing directory changed the known impact or hid coverage: %+v", p)
	}
}

func TestFileCapWithoutBasePreservesHistory(t *testing.T) {
	t2 := &forge.T2Data{Performed: true, FilesTruncated: true, AheadCount: 3, Commits: []forge.AheadCommit{
		commit("a", "one", 80), commit("b", "two", 70), commit("c", "three", 60),
	}}
	p := Analyze(Inputs{T2: t2, Now: testNow})
	if p.Aliveness.Verdict != VerdictLiving || p.Seams != nil {
		t.Fatalf("lost valid history under a file-only cap: %+v", p)
	}
}
