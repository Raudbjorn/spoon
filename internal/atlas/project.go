package atlas

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path"
	"strings"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/unidiff"
)

const SlicerVersion = "atlas.slicer.v3"

// ForkView is one compared fork. HeadSHA falls back to the listing tip when
// the compare withheld it.
type ForkView struct {
	ForkID       string
	HeadSHA      string
	MergeBaseSHA string
	Branch       string
	Ahead        int
	Behind       int
	Unavailable  string
	GitDir       string
	Remote       string
	Diffs        []forge.FileDiff
}

// Projection is the units and gaps for one unique head.
type Projection struct {
	Units    []ChangeUnit
	Gaps     []Gap
	Filtered []string
	// DiffSource names where the patches came from: "local_git_promisor"
	// when the local cache filled missing compare patches.
	DiffSource string
}

// Project slices one fork without aborting the rest of it when one file is
// junk or oversized. Identical heads are the caller's job to dedupe.
func Project(in ForkView) Projection {
	var out Projection
	if in.GitDir != "" && in.MergeBaseSHA != "" && in.HeadSHA != "" {
		if in.Remote != "" {
			_ = FetchHeads(context.Background(), in.GitDir, in.Remote, []string{in.HeadSHA})
		}
		beforeMissing := hasMissingPatches(in.Diffs)
		if filled, err := FillMissingPatches(context.Background(), in.GitDir, in.MergeBaseSHA, in.HeadSHA, in.Diffs); err == nil {
			in.Diffs = filled
			if beforeMissing && !hasMissingPatches(in.Diffs) {
				out.DiffSource = "local_git_promisor"
			}
		}
	}
	if len(in.Diffs) == 0 {
		out.Gaps = append(out.Gaps, gap(in, "", compareReason(in), "compare", 0))
		return out
	}
	var kept []forge.FileDiff
	for _, f := range in.Diffs {
		if junkPath(f.Path) {
			out.Filtered = append(out.Filtered, f.Path)
			continue
		}
		kept = append(kept, f)
	}
	orderSourceFirst(kept)
	var rest []forge.FileDiff
	for _, f := range kept {
		if f.Patch == "" {
			// A compare response may omit patch text for binary, generated, or
			// oversized files. Keep the file as a summary unit so the fork's
			// change is retained and no "missing patch" drop is emitted.
			u, err := fileUnit(in, f, GranularityFile)
			if err != nil {
				out.Gaps = append(out.Gaps, gap(in, f.Path, err.Error(), "slice", 0))
				continue
			}
			u.Classification = "file_summary"
			out.Units = append(out.Units, u)
			continue
		}
		if len(f.Patch) > maxPatchBytes {
			u, err := fileUnit(in, f, GranularityFile)
			if err != nil {
				out.Gaps = append(out.Gaps, gap(in, f.Path, err.Error(), "slice", 0))
				continue
			}
			out.Units = append(out.Units, u)
			continue
		}
		rest = append(rest, f)
	}
	for len(rest) > 0 {
		sliced := Slice(rest)
		for _, u := range sliced.Units {
			cu, err := fromSlice(in, u, rest)
			if err != nil {
				p := ""
				if len(u.Hunks) > 0 {
					p = u.Hunks[0].Path
				}
				out.Gaps = append(out.Gaps, gap(in, p, err.Error(), "slice", 0))
				continue
			}
			out.Units = append(out.Units, cu)
		}
		next := 0
		stopped := false
		for _, g := range sliced.Unknown {
			g.SourceFork = in.ForkID
			g.HeadSHA = in.HeadSHA
			g.Stage = "slice"
			out.Gaps = append(out.Gaps, g)
			if g.Reason == "hunk limit reached" || g.Reason == "comparison limit reached" {
				stopped = true
				for i, f := range rest {
					if f.Path == g.Path {
						if cu, err := fileUnit(in, f, GranularityFile); err != nil {
							out.Gaps = append(out.Gaps, gap(in, f.Path, err.Error(), "slice", 0))
						} else {
							out.Units = append(out.Units, cu)
						}
						next = i + 1
						break
					}
				}
			}
		}
		if !stopped {
			break
		}
		if next == 0 || next >= len(rest) {
			break
		}
		rest = rest[next:]
	}
	return out
}

func compareReason(in ForkView) string {
	switch {
	case strings.Contains(in.Unavailable, "ancestor"):
		return "no_common_ancestor"
	case strings.Contains(strings.ToLower(in.Unavailable), "private"), strings.Contains(strings.ToLower(in.Unavailable), "not found"):
		return "fork_inaccessible"
	case in.Unavailable == "not_compared":
		return "not_compared"
	case in.Unavailable != "":
		return "api_error"
	case in.Ahead == 0 && in.Behind == 0:
		return "identical_to_parent"
	case in.Ahead == 0 && in.Behind > 0:
		return "behind_only"
	default:
		return "comparison unavailable"
	}
}

func gap(in ForkView, path, reason, stage string, skipped int) Gap {
	return Gap{Path: path, Reason: reason, SourceFork: in.ForkID, HeadSHA: in.HeadSHA, Stage: stage, SkippedFiles: skipped}
}

func hasMissingPatches(diffs []forge.FileDiff) bool {
	for _, d := range diffs {
		if d.Patch == "" {
			return true
		}
	}
	return false
}

func junkPath(p string) bool {
	base := path.Base(p)
	lower := strings.ToLower(p)
	switch base {
	case "package-lock.json", "cargo.lock", "yarn.lock", "pnpm-lock.yaml", "a.out":
		return true
	}
	for _, ext := range []string{".dylib", ".so", ".dll", ".a", ".o", ".zip", ".png", ".jpg", ".jpeg", ".pdf", ".trace.gz"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	for _, part := range strings.Split(lower, "/") {
		if part == "build" || part == "dist" || part == "target" || part == ".claude" || strings.HasPrefix(part, "cmake-build") || part == ".cat-first" {
			return true
		}
	}
	return strings.Contains(lower, "/sessions/") && strings.HasSuffix(lower, ".html")
}

func orderSourceFirst(files []forge.FileDiff) {
	rank := func(p string) int {
		switch {
		case strings.HasPrefix(p, "ggml/"), strings.HasPrefix(p, "src/"), strings.HasPrefix(p, "include/"), strings.HasPrefix(p, "common/"), strings.HasPrefix(p, "tests/"), path.Base(p) == "CMakeLists.txt":
			return 0
		case strings.HasPrefix(p, "docs/"), strings.HasPrefix(p, "scripts/"):
			return 2
		default:
			return 1
		}
	}
	for i := 1; i < len(files); i++ {
		j := i
		for j > 0 && rank(files[j].Path) < rank(files[j-1].Path) {
			files[j], files[j-1] = files[j-1], files[j]
			j--
		}
	}
}

func fromSlice(in ForkView, u Unit, files []forge.FileDiff) (ChangeUnit, error) {
	byPath := map[string]forge.FileDiff{}
	for _, f := range files {
		byPath[f.Path] = f
	}
	ops, spans := opsAndSpans(u)
	id, err := UnitID(IDInput{SlicerVersion: SlicerVersion, ForkID: in.ForkID, MergeBaseSHA: in.MergeBaseSHA, HeadSHA: in.HeadSHA, FileOps: ops, Spans: spans})
	if err != nil {
		return ChangeUnit{}, err
	}
	cu := ChangeUnit{
		UnitID:           id,
		SourceFork:       in.ForkID,
		HeadSHA:          in.HeadSHA,
		MergeBaseSHA:     in.MergeBaseSHA,
		Branch:           in.Branch,
		Granularity:      granularity(u),
		FileOps:          ops,
		FileSpans:        spans,
		SliceContainment: ContainmentExact,
	}
	if cu.Granularity == GranularityFile {
		cu.SliceContainment = ContainmentClean
	}
	var class string
	var preview strings.Builder
	var rawPatch strings.Builder
	seenPatch := map[string]bool{}
	var pathOrder []string
	unitHunks := map[string]map[int]bool{}
	var patchLines int
	patchTruncated := false
	for _, h := range u.Hunks {
		if class == "" {
			class = h.Kind
		}
		if h.Anchor != "" {
			cu.UpstreamAnchors = append(cu.UpstreamAnchors, Anchor{Path: h.Path, Symbol: h.Anchor, Kind: "header"})
		}
		f := byPath[h.Path]
		if !seenPatch[h.Path] {
			seenPatch[h.Path] = true
			rawPatch.WriteString(f.Patch)
			pathOrder = append(pathOrder, h.Path)
			unitHunks[h.Path] = map[int]bool{}
		}
		unitHunks[h.Path][h.Hunk] = true
		if strings.HasSuffix(h.Path, ".py") {
			for _, name := range addedPythonNames(f.Patch) {
				cu.UpstreamAnchors = append(cu.UpstreamAnchors, Anchor{Path: h.Path, Symbol: name, Kind: "python"})
			}
		} else {
			for _, name := range AddedSymbols(f.Patch) {
				cu.UpstreamAnchors = append(cu.UpstreamAnchors, Anchor{Path: h.Path, Symbol: name, Kind: "regex"})
			}
		}
		p := Materialize(f, PreviewLineCap)
		if preview.Len() < PreviewLineCap*40 && p.Preview != "" {
			preview.WriteString(p.Preview)
		}
		if p.Lines > 0 {
			patchLines += p.Lines
			patchTruncated = patchTruncated || p.Truncated
		}
		if h.Kind == "test" {
			yes := true
			cu.HasTests = &yes
		}
	}
	if class != "" {
		cu.Classification = class
	}
	cu.PatchPayload = unitPayload(byPath, pathOrder, unitHunks)
	cu.PatchPreview = preview.String()
	// patch_oid hashes the raw forge patches, not the payload, so exact
	// duplicate detection across forks does not depend on hunk selection.
	cu.PatchOID = patchOID(rawPatch.String())
	if patchLines > 0 {
		cu.PatchLines = &patchLines
		cu.PatchTruncated = &patchTruncated
	}
	return cu, nil
}

func fileUnit(in ForkView, f forge.FileDiff, gran string) (ChangeUnit, error) {
	op := fileOp(f)
	span := FileSpan{Path: f.Path}
	cu := ChangeUnit{
		SourceFork:       in.ForkID,
		HeadSHA:          in.HeadSHA,
		MergeBaseSHA:     in.MergeBaseSHA,
		Branch:           in.Branch,
		Granularity:      gran,
		FileOps:          []FileOp{op},
		FileSpans:        []FileSpan{span},
		SliceContainment: ContainmentClean,
		Classification:   "source",
	}
	p := Materialize(f, PreviewLineCap)
	cu.PatchPayload = PatchPayload(f, nil)
	cu.PatchPreview = p.Preview
	if p.Lines > 0 {
		n := p.Lines
		cu.PatchLines = &n
	}
	trunc := p.Truncated || len(f.Patch) > maxPatchPayloadBytes
	cu.PatchTruncated = &trunc
	cu.PatchOID = patchOID(f.Patch)
	id, err := UnitID(IDInput{SlicerVersion: SlicerVersion, ForkID: in.ForkID, MergeBaseSHA: in.MergeBaseSHA, HeadSHA: in.HeadSHA, FileOps: cu.FileOps, Spans: cu.FileSpans})
	if err != nil {
		return ChangeUnit{}, err
	}
	cu.UnitID = id
	return cu, nil
}

func opsAndSpans(u Unit) ([]FileOp, []FileSpan) {
	var ops []FileOp
	var spans []FileSpan
	seen := map[string]bool{}
	for _, h := range u.Hunks {
		if !seen[h.Path] {
			seen[h.Path] = true
			op := FileOp{Op: OpModify, HeadPath: h.Path, BasePath: h.Path}
			if h.PreviousPath != "" && h.PreviousPath != h.Path {
				op.Op = OpRename
				op.BasePath = h.PreviousPath
			} else if h.OldStart == 0 {
				op.Op = OpAdd
				op.BasePath = ""
				op.BaseBlobSHA = AbsentBlob()
			} else if h.NewStart == 0 {
				op.Op = OpDelete
				op.HeadPath = ""
				op.HeadBlobSHA = AbsentBlob()
			}
			ops = append(ops, op)
		}
		var headStart, headEnd, baseStart, baseEnd *int
		if h.NewStart > 0 && h.NewLines > 0 {
			start, end := h.NewStart, h.NewStart+h.NewLines-1
			headStart, headEnd = &start, &end
		}
		if h.OldStart > 0 && h.OldLines > 0 {
			start, end := h.OldStart, h.OldStart+h.OldLines-1
			baseStart, baseEnd = &start, &end
		}
		spans = append(spans, FileSpan{Path: h.Path, HeadStart: headStart, HeadEnd: headEnd, BaseStart: baseStart, BaseEnd: baseEnd})
	}
	return ops, spans
}

func fileOp(f forge.FileDiff) FileOp {
	op := FileOp{Op: OpModify, HeadPath: f.Path, BasePath: f.Path}
	switch f.Status {
	case "added":
		op.Op = OpAdd
		op.BasePath = ""
		op.BaseBlobSHA = AbsentBlob()
	case "removed", "deleted":
		op.Op = OpDelete
		op.HeadPath = ""
		op.BasePath = f.Path
		op.HeadBlobSHA = AbsentBlob()
	case "renamed":
		op.Op = OpRename
		op.BasePath = f.PreviousPath
	}
	return op
}

// unitPayload joins the payloads of a hunk-sliced unit's files, keeping only
// the unit's own hunks. It returns "" when any file has no usable patch or the
// combined payload exceeds maxPatchPayloadBytes, so compose refuses the unit
// instead of applying part of it or emitting an oversized ledger line.
func unitPayload(byPath map[string]forge.FileDiff, paths []string, hunks map[string]map[int]bool) string {
	var b strings.Builder
	for _, p := range paths {
		f, ok := byPath[p]
		if !ok {
			return ""
		}
		one := PatchPayload(f, hunks[p])
		if one == "" {
			return ""
		}
		if b.Len()+len(one) > maxPatchPayloadBytes {
			return ""
		}
		b.WriteString(one)
	}
	return b.String()
}

func patchOID(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func intPtr(n int) *int { return &n }

// Parse status names used by tests that print hunk counts.
func HunkCount(patch string) int {
	hunks, err := unidiff.ParseHunks(patch, maxPatchBytes)
	if err != nil {
		return 0
	}
	return len(hunks)
}
