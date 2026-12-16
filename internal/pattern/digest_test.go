package pattern

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/svnbjrn/spoon/internal/forge"
)

func TestBuildDigest(t *testing.T) {
	t2 := &forge.T2Data{
		Diffs: []forge.FileDiff{
			{Path: "README.md", Patch: "@@ -1,2 +1,3 @@\n title\n-old text\n+This fork adds a pluggable search backend.\n+[![CI](badge.svg)](link)\n"},
			{Path: "src/scan.rs"},
		},
		Commits: []forge.AheadCommit{
			{Message: "Merge branch main"},
			{Message: "extract backend interface\nbody", Files: []forge.FileDiff{
				{Path: "src/backend/mod.rs"}, {Path: "src/scan.rs"},
			}},
			{Message: "extract backend interface"},
			{Message: "add everything backend"},
		},
	}
	got, gap := BuildDigest(t2)
	want := "This fork adds a pluggable search backend.\nextract backend interface :: src/backend/mod.rs src/scan.rs\nadd everything backend\nREADME.md\nsrc/scan.rs"
	if got != want || gap != "" {
		t.Errorf("digest = %q, gap = %q", got, gap)
	}
	for _, patch := range []string{"", "@@ -1 +1 @@\n+partial", t2.Diffs[0].Patch} {
		t2.Diffs[0].Patch = patch
		t2.Diffs[0].Additions = 10
		if got, gap := BuildDigest(t2); !strings.HasPrefix(got, "extract") || gap == "" {
			t.Errorf("unavailable or partial README entered digest %q, gap = %q", got, gap)
		}
	}
}

func TestBuildDigestCaps(t *testing.T) {
	got, _ := BuildDigest(&forge.T2Data{Diffs: []forge.FileDiff{{Path: "a" + strings.Repeat("é", maxDigestBytes)}}})
	if len(got) > maxDigestBytes || !utf8.ValidString(got) || got == "" {
		t.Errorf("bad digest at UTF-8 boundary (%d bytes)", len(got))
	}
}
