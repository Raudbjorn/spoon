package pattern

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
)

var (
	fixShaped = regexp.MustCompile(`(?i)\b(fix(es|ed)?|bug|crash|hotfix|regress(ion|ed)?|workaround|broken|repair|leak|race|oops|typo)\b`)
	revertRE  = regexp.MustCompile(`(?i)^\s*revert\b`)
	// subjectNoise strips numbers and punctuation so recurring fix subjects
	// normalize to the same key ("fix token refresh (#12)" == "Fix token refresh").
	subjectNoise = regexp.MustCompile(`[^a-z\s]+`)
)

// fix-tail and quiet thresholds for the aliveness verdict. The verdict is
// conservative by design: insufficient-evidence is the default, and both
// LIVING and DEAD must be earned by cited signals.
const (
	minCommitsForVerdict = 3
	fixTailWindow        = 4
	settledQuietDays     = 30
	abandonedQuietDays   = 60
	livingMaxFixTail     = 0.25
	deadMinFixTail       = 0.75
	reeruptionGapDays    = 7
)

// analyzeCommits derives the aliveness verdict and misfit list from the
// fork's ahead-commits. Returns the populated Aliveness, the misfits, and
// any unavailable-signal notes.
func analyzeCommits(commits []forge.AheadCommit, now time.Time) (Aliveness, []Misfit, []string) {
	var unavailable []string
	a := Aliveness{Verdict: VerdictInsufficient, QuietDays: -1}

	ordered := make([]forge.AheadCommit, 0, len(commits))
	for _, c := range commits {
		if strings.TrimSpace(c.Message) == "" {
			continue
		}
		ordered = append(ordered, c)
	}
	if len(ordered) == 0 {
		unavailable = append(unavailable, "no ahead-commit messages (aliveness unavailable)")
		return a, nil, unavailable
	}

	hasTimestamps := false
	for _, c := range ordered {
		if !c.Timestamp.IsZero() {
			hasTimestamps = true
			break
		}
	}
	if hasTimestamps {
		sort.SliceStable(ordered, func(i, j int) bool {
			return ordered[i].Timestamp.Before(ordered[j].Timestamp)
		})
		last := ordered[len(ordered)-1].Timestamp
		a.QuietDays = int(now.Sub(last).Hours() / 24)
		if a.QuietDays < 0 {
			a.QuietDays = 0
		}
	} else {
		unavailable = append(unavailable, "commit timestamps missing (quiet/settle signals unavailable)")
	}

	for _, c := range ordered {
		if revertRE.MatchString(c.Message) {
			a.RevertCount++
		}
	}

	window := fixTailWindow
	if len(ordered) < window {
		window = len(ordered)
	}
	tail := ordered[len(ordered)-window:]
	fixInTail := 0
	for _, c := range tail {
		if fixShaped.MatchString(c.Message) {
			fixInTail++
		}
	}
	a.FixTailRatio = float64(fixInTail) / float64(window)

	misfits, reeruptions, noteUnavailable := detectReeruption(ordered)
	a.ReeruptionCount = reeruptions
	unavailable = append(unavailable, noteUnavailable...)
	for _, c := range ordered {
		if revertRE.MatchString(c.Message) {
			misfits = append(misfits, Misfit{
				Kind:     "revert",
				Evidence: evidenceLine(c),
				Count:    1,
			})
		}
	}

	if len(ordered) < minCommitsForVerdict {
		a.Signals = append(a.Signals,
			fmt.Sprintf("only %d ahead commit(s): too little record to judge the correction loop", len(ordered)))
		return a, misfits, unavailable
	}

	// DEAD: forces still erupting, by evidence.
	switch {
	case a.RevertCount >= 2:
		a.Verdict = VerdictDead
		a.Signals = append(a.Signals,
			fmt.Sprintf("%d reverts in the ahead set: corrections being undone", a.RevertCount))
	case a.ReeruptionCount >= 1 && a.FixTailRatio >= 0.5:
		a.Verdict = VerdictDead
		a.Signals = append(a.Signals,
			fmt.Sprintf("%d re-erupting correction(s) and a fix-shaped tail (%.0f%%): the same misfit keeps re-lighting", a.ReeruptionCount, a.FixTailRatio*100))
	case a.FixTailRatio >= deadMinFixTail && hasTimestamps && a.QuietDays >= abandonedQuietDays:
		a.Verdict = VerdictDead
		a.Signals = append(a.Signals,
			fmt.Sprintf("record ends mid-conflict: last %d commits are fix-shaped, then %dd of silence", window, a.QuietDays))
	}

	// LIVING: corrections stopped and stayed stopped.
	if a.Verdict == VerdictInsufficient &&
		hasTimestamps &&
		a.FixTailRatio <= livingMaxFixTail &&
		a.QuietDays >= settledQuietDays &&
		a.RevertCount == 0 &&
		a.ReeruptionCount == 0 {
		a.Verdict = VerdictLiving
		a.Signals = append(a.Signals,
			fmt.Sprintf("settled: no fix-shaped tail, no re-eruption, quiet for %dd after the change", a.QuietDays))
	}

	return a, misfits, unavailable
}

// detectReeruption finds corrections that re-erupt. With per-commit files it
// works at path level (the strong signal); without them it falls back to
// recurring normalized fix subjects and says so.
func detectReeruption(ordered []forge.AheadCommit) ([]Misfit, int, []string) {
	hasFiles := false
	for _, c := range ordered {
		if len(c.Files) > 0 {
			hasFiles = true
			break
		}
	}

	if !hasFiles {
		var unavailable []string
		unavailable = append(unavailable, "per-commit files not fetched (path-level re-eruption unavailable; using fix-subject recurrence)")
		subjectCount := make(map[string]int)
		subjectSample := make(map[string]string)
		for _, c := range ordered {
			if !fixShaped.MatchString(c.Message) {
				continue
			}
			key := normalizeSubject(c.Message)
			if key == "" {
				continue
			}
			subjectCount[key]++
			if _, ok := subjectSample[key]; !ok {
				subjectSample[key] = firstLine(c.Message)
			}
		}
		var misfits []Misfit
		reeruptions := 0
		for key, n := range subjectCount {
			if n < 2 {
				continue
			}
			reeruptions++
			misfits = append(misfits, Misfit{
				Kind:     "recurring-fix-subject",
				Evidence: fmt.Sprintf("%q recurs %d times", subjectSample[key], n),
				Count:    n,
			})
		}
		sortMisfits(misfits)
		return misfits, reeruptions, unavailable
	}

	// Path-level: a path corrected by ≥2 fix-shaped commits, separated by a
	// non-fix commit or by reeruptionGapDays, is a re-eruption.
	type touch struct {
		index int
		when  time.Time
		sha   string
	}
	fixTouches := make(map[string][]touch)
	for i, c := range ordered {
		if !fixShaped.MatchString(c.Message) {
			continue
		}
		for _, f := range c.Files {
			if f.Path == "" {
				continue
			}
			fixTouches[f.Path] = append(fixTouches[f.Path], touch{index: i, when: c.Timestamp, sha: shortSHA(c.SHA)})
		}
	}
	var misfits []Misfit
	reeruptions := 0
	for path, touches := range fixTouches {
		if len(touches) < 2 {
			continue
		}
		separated := false
		for k := 1; k < len(touches); k++ {
			prev, cur := touches[k-1], touches[k]
			if cur.index-prev.index > 1 {
				separated = true
				break
			}
			if !prev.when.IsZero() && !cur.when.IsZero() &&
				cur.when.Sub(prev.when) >= reeruptionGapDays*24*time.Hour {
				separated = true
				break
			}
		}
		if !separated {
			continue
		}
		reeruptions++
		shas := make([]string, 0, len(touches))
		for _, t := range touches {
			if t.sha != "" {
				shas = append(shas, t.sha)
			}
		}
		misfits = append(misfits, Misfit{
			Kind:     "re-eruption",
			Evidence: fmt.Sprintf("%s corrected by %d separate fix commits (%s)", path, len(touches), strings.Join(shas, ", ")),
			Count:    len(touches),
		})
	}
	sortMisfits(misfits)
	return misfits, reeruptions, nil
}

// analyzeSeams groups the diff by directory, ranks by share of the change,
// and cross-references upstream centrality when available.
func analyzeSeams(diffs []forge.FileDiff, centrality CentralityScorer) ([]Seam, float64, []string) {
	if len(diffs) == 0 {
		return nil, 0, []string{"no file diffs (seam analysis unavailable)"}
	}
	type dirAgg struct {
		change int
		paths  []string
	}
	byDir := make(map[string]*dirAgg)
	total := 0
	for _, d := range diffs {
		if d.Path == "" {
			continue
		}
		change := d.Additions + d.Deletions
		if change <= 0 {
			change = 1 // renames/mode changes still mark the seam
		}
		dir := seamDir(d.Path)
		agg := byDir[dir]
		if agg == nil {
			agg = &dirAgg{}
			byDir[dir] = agg
		}
		agg.change += change
		agg.paths = append(agg.paths, d.Path)
		total += change
	}
	if total == 0 {
		return nil, 0, []string{"diff stats empty (seam analysis unavailable)"}
	}

	seams := make([]Seam, 0, len(byDir))
	var unknownDirs []string
	for dir, agg := range byDir {
		s := Seam{Dir: dir, Share: float64(agg.change) / float64(total)}
		if centrality != nil {
			score := centrality.ScoreFork(agg.paths)
			// A score of exactly 0 means none of the seam's paths exist in
			// the upstream's centrality table — the fork created the
			// directory, or the table is thin. That is "unknown", not
			// "measured peripheral"; absence is not zero.
			if score > 0 {
				s.Centrality = score
				s.CentralityKnown = true
			} else {
				unknownDirs = append(unknownDirs, dir)
			}
		}
		seams = append(seams, s)
	}
	sort.Strings(unknownDirs)
	sort.Slice(seams, func(i, j int) bool {
		if seams[i].Share == seams[j].Share {
			return seams[i].Dir < seams[j].Dir
		}
		return seams[i].Share > seams[j].Share
	})
	concentration := seams[0].Share
	if len(seams) > maxSeams {
		seams = seams[:maxSeams]
	}
	var unavailable []string
	if centrality == nil {
		unavailable = append(unavailable, "upstream centrality unavailable (seam centrality and scale-by-centrality unavailable)")
	} else if len(unknownDirs) > 0 {
		unavailable = append(unavailable,
			fmt.Sprintf("seam(s) absent from upstream centrality (new directory, or thin data): %s", strings.Join(unknownDirs, ", ")))
	}
	return seams, concentration, unavailable
}

const maxSeams = 3

// scale thresholds on centrality-weighted impact of the top seam.
const (
	structuralImpact = 0.5
	subsystemImpact  = 0.15
	breadthSubsystem = 5 // distinct dirs, when centrality is unavailable
)

var peripheralDir = regexp.MustCompile(`(?i)^(docs?|examples?|\.github|ci|test|tests|testdata|locales?|po)(/|$)`)

// classifyScale places the change on the language's gradient of scales. It
// uses the strongest *known* centrality across the reported seams — a change
// reaches as deep as its most central seam, even when most of its bulk lands
// in a directory the upstream has never seen (a fork growing a new subsystem
// still wires it into core files somewhere). When no seam has known
// centrality, breadth and path shape are all that is left, and the basis
// says so.
func classifyScale(seams []Seam, dirCount int) (scale, basis string) {
	if len(seams) == 0 {
		return "", ""
	}
	maxKnown, anyKnown := 0.0, false
	for _, s := range seams {
		if s.CentralityKnown {
			anyKnown = true
			if s.Centrality > maxKnown {
				maxKnown = s.Centrality
			}
		}
	}
	if anyKnown {
		switch {
		case maxKnown >= structuralImpact:
			return ScaleStructural, "centrality"
		case maxKnown >= subsystemImpact:
			return ScaleSubsystem, "centrality"
		default:
			return ScaleLocal, "centrality"
		}
	}
	allPeripheral := true
	for _, s := range seams {
		if !peripheralDir.MatchString(s.Dir) {
			allPeripheral = false
			break
		}
	}
	if allPeripheral {
		return ScaleLocal, "breadth-only"
	}
	if dirCount >= breadthSubsystem {
		return ScaleSubsystem, "breadth-only"
	}
	return ScaleLocal, "breadth-only"
}

func seamDir(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) <= 1 {
		return "./"
	}
	depth := 2
	if len(parts)-1 < depth {
		depth = len(parts) - 1
	}
	return strings.Join(parts[:depth], "/") + "/"
}

func normalizeSubject(msg string) string {
	s := strings.ToLower(firstLine(msg))
	s = subjectNoise.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(s), " ")
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func evidenceLine(c forge.AheadCommit) string {
	if sha := shortSHA(c.SHA); sha != "" {
		return fmt.Sprintf("%s %s", sha, firstLine(c.Message))
	}
	return firstLine(c.Message)
}

func sortMisfits(misfits []Misfit) {
	sort.Slice(misfits, func(i, j int) bool {
		if misfits[i].Count == misfits[j].Count {
			return misfits[i].Evidence < misfits[j].Evidence
		}
		return misfits[i].Count > misfits[j].Count
	})
}
