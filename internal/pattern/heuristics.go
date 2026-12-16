package pattern

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/repo"
)

var (
	fixShaped = regexp.MustCompile(`(?i)\b(fix(es|ed)?|bug|crash|hotfix|regress(ion|ed)?|workaround|broken|repair|leak|race|oops|typo)\b`)
	revertRE  = regexp.MustCompile(`(?i)^\s*revert\b`)
	// subjectNoise strips numbers and punctuation so recurring fix subjects
	// normalize to the same key ("fix token refresh (#12)" == "Fix token refresh").
	subjectNoise = regexp.MustCompile(`[^\pL\s]+`)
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
	a := Aliveness{Verdict: VerdictInsufficient}
	if len(commits) == 0 {
		return a, nil, []string{"no ahead-commit messages"}
	}
	ordered := slices.Clone(commits)
	for i := range ordered {
		c := &ordered[i]
		c.Message = firstLine(c.Message)
		if c.Message == "" || c.Timestamp.IsZero() {
			return a, nil, []string{"missing commit subject or timestamp (correction history unavailable)"}
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].Timestamp.Before(ordered[j].Timestamp)
	})
	last := ordered[len(ordered)-1].Timestamp
	a.CommitSignals = &CommitSignals{QuietDays: max(0, int(now.Sub(last).Hours()/24))}

	window := min(fixTailWindow, len(ordered))
	tail := ordered[len(ordered)-window:]
	fixInTail := 0
	for i := range tail {
		if fixShaped.MatchString(tail[i].Message) {
			fixInTail++
		}
	}
	a.FixTailRatio = float64(fixInTail) / float64(window)

	misfits, reeruptions, noteUnavailable := detectReeruption(ordered)
	a.ReeruptionCount = reeruptions
	unavailable = append(unavailable, noteUnavailable...)
	for i := range ordered {
		c := &ordered[i]
		if revertRE.MatchString(c.Message) {
			a.RevertCount++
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
			fmt.Sprintf("%d recurring correction(s), %.0f%% fixes in the tail", a.ReeruptionCount, a.FixTailRatio*100))
	case a.FixTailRatio >= deadMinFixTail && a.QuietDays >= abandonedQuietDays:
		a.Verdict = VerdictDead
		a.Signals = append(a.Signals,
			fmt.Sprintf("%d of the last %d commits look like fixes, then %dd of silence", fixInTail, window, a.QuietDays))
	}

	// LIVING: corrections stopped and stayed stopped.
	if a.Verdict == VerdictInsufficient &&
		a.FixTailRatio <= livingMaxFixTail &&
		a.QuietDays >= settledQuietDays &&
		a.RevertCount == 0 &&
		a.ReeruptionCount == 0 {
		a.Verdict = VerdictLiving
		a.Signals = append(a.Signals,
			fmt.Sprintf("%d fixes in the last %d commits, no observed recurrence, quiet for %dd", fixInTail, window, a.QuietDays))
	}

	return a, misfits, unavailable
}

// detectReeruption finds corrections that re-erupt. With per-commit files it
// works at path level (the strong signal); without them it falls back to
// recurring normalized fix subjects and says so.
func detectReeruption(ordered []forge.AheadCommit) ([]Misfit, int, []string) {
	hasFiles := true
	for i := range ordered {
		c := &ordered[i]
		if fixShaped.MatchString(c.Message) && len(c.Files) == 0 {
			hasFiles = false
			break
		}
	}

	if !hasFiles {
		unavailable := []string{"per-commit files incomplete (using fix-subject recurrence)"}
		subjectCount := make(map[string]int)
		subjectSample := make(map[string]string)
		for i := range ordered {
			c := &ordered[i]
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
		for key, n := range subjectCount {
			if n < 2 {
				continue
			}
			misfits = append(misfits, Misfit{
				Kind:     "recurring-fix-subject",
				Evidence: fmt.Sprintf("%q recurs %d times", subjectSample[key], n),
				Count:    n,
			})
		}
		sortMisfits(misfits)
		return misfits, len(misfits), unavailable
	}

	// Path-level: a path corrected by ≥2 fix-shaped commits, separated by a
	// non-fix commit or by reeruptionGapDays, is a re-eruption.
	type touch struct {
		nonFixCount int
		when        time.Time
		sha         string
	}
	fixTouches := make(map[string][]touch)
	nonFixCount := 0
	for i := range ordered {
		c := &ordered[i]
		if !fixShaped.MatchString(c.Message) {
			nonFixCount++
			continue
		}
		for j := range c.Files {
			path := c.Files[j].Path
			if path == "" {
				continue
			}
			fixTouches[path] = append(fixTouches[path], touch{nonFixCount: nonFixCount, when: c.Timestamp, sha: shortSHA(c.SHA)})
		}
	}
	var misfits []Misfit
	for path, touches := range fixTouches {
		if len(touches) < 2 {
			continue
		}
		separated := false
		for k := 1; k < len(touches); k++ {
			prev, cur := touches[k-1], touches[k]
			if cur.nonFixCount > prev.nonFixCount || cur.when.Sub(prev.when) >= reeruptionGapDays*24*time.Hour {
				separated = true
				break
			}
		}
		if !separated {
			continue
		}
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
	return misfits, len(misfits), nil
}

// analyzeSeams groups the diff by directory, ranks by share of the change,
// and cross-references upstream centrality when available.
func analyzeSeams(diffs []forge.FileDiff, centrality *repo.DirectoryCentrality) ([]Seam, []string) {
	if len(diffs) == 0 {
		return nil, []string{"no file diffs (seam analysis unavailable)"}
	}
	type dirAgg struct {
		change    float64
		strongest float64
	}
	byDir := make(map[string]*dirAgg)
	var total float64
	missing := 0
	for i := range diffs {
		d := &diffs[i]
		if d.Path == "" {
			continue
		}
		// Renames and mode changes still mark the seam.
		change := max(1, float64(d.Additions)+float64(d.Deletions))
		dir := seamDir(d.Path)
		agg := byDir[dir]
		if agg == nil {
			agg = &dirAgg{}
			byDir[dir] = agg
		}
		agg.change += change
		if centrality != nil {
			// Display groups can contain several parents. Missing parents
			// must not dilute the strongest observed impact.
			parent, _ := path.Split(d.Path)
			score := centrality.DirScore[parent]
			if score > 0 {
				agg.strongest = max(agg.strongest, score)
			} else {
				missing++
			}
		}
		total += change
	}
	if total == 0 {
		return nil, []string{"diff stats empty (seam analysis unavailable)"}
	}

	seams := make([]Seam, 0, len(byDir))
	for dir, agg := range byDir {
		seams = append(seams, Seam{
			Dir: dir, Share: agg.change / total,
			Centrality: agg.strongest, CentralityKnown: agg.strongest > 0,
		})
	}
	sort.Slice(seams, func(i, j int) bool {
		if seams[i].Share == seams[j].Share {
			return seams[i].Dir < seams[j].Dir
		}
		return seams[i].Share > seams[j].Share
	})
	var unavailable []string
	if centrality == nil {
		unavailable = append(unavailable, "upstream centrality unavailable (seam centrality and scale-by-centrality unavailable)")
	} else if missing > 0 {
		unavailable = append(unavailable,
			fmt.Sprintf("%d file parent(s) absent from upstream centrality", missing))
	}
	return seams, unavailable
}

const maxSeams = 3

// scale thresholds on centrality-weighted impact of the top seam.
const (
	structuralImpact = 0.5
	subsystemImpact  = 0.15
	breadthSubsystem = 5 // distinct dirs, when centrality is unavailable
)

var peripheralDir = regexp.MustCompile(`(?i)^(docs?|examples?|\.github|ci|test|tests|testdata|locales?|po)(/|$)`)

// Evaluate all seams before trimming the display to the largest three.
func classifyScale(seams []Seam) (scale, basis string) {
	var strongest float64
	allPeripheral := true
	for i := range seams {
		s := &seams[i]
		strongest = max(strongest, s.Centrality)
		allPeripheral = allPeripheral && peripheralDir.MatchString(s.Dir)
	}
	switch {
	case strongest >= structuralImpact:
		return ScaleStructural, "centrality"
	case strongest >= subsystemImpact:
		return ScaleSubsystem, "centrality"
	case strongest > 0:
		return ScaleLocal, "centrality"
	case !allPeripheral && len(seams) >= breadthSubsystem:
		return ScaleSubsystem, "breadth-only"
	default:
		return ScaleLocal, "breadth-only"
	}
}

func seamDir(path string) string {
	parts := strings.SplitN(path, "/", 3)
	if len(parts) <= 1 {
		return "./"
	}
	return strings.Join(parts[:len(parts)-1], "/") + "/"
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

func evidenceLine(c *forge.AheadCommit) string {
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
