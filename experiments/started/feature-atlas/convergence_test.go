package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestDirectionAndAnchor(t *testing.T) {
	for _, input := range []string{"", "not a diff"} {
		if _, err := signatures([]byte(input)); err == nil {
			t.Fatal("accepted input without files")
		}
	}
	unit := func(name, old, next string) []signature {
		patch := fmt.Sprintf("diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n@@ -1 +1 @@ func %s() {\n-%s\n+%s\n", name, old, next)
		s, err := signatures([]byte(patch))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	original := unit("Run", "readInput()", "checkLimits(requestBudget)")
	reversed := unit("Run", "checkLimits(requestBudget)", "readInput()")
	if matches := compare(original, original); len(matches) != 1 || !matches[0].candidate() {
		t.Fatal(matches)
	}
	if matches := compare(original, reversed); len(matches) != 1 || matches[0].candidate() || matches[0].Opposite == 0 {
		t.Fatal(matches)
	}
	if matches := compare(original, unit("Other", "readInput()", "checkLimits(requestBudget)")); len(matches) != 0 {
		t.Fatal(matches)
	}
	if matches := compare(original, unit("Run", "readInput()", "unrelatedWork()")); len(matches) != 1 || matches[0].candidate() {
		t.Fatal(matches)
	}
	if _, err := signatures([]byte("diff --git a/x b/x\n")); err == nil {
		t.Fatal("missing patch accepted")
	}
}

func TestConvergencePilot(t *testing.T) {
	dir := os.Getenv("ATLAS_DIFFS")
	if dir == "" {
		t.Skip("set ATLAS_DIFFS to prepared pilot data")
	}
	load := func(id string) []signature {
		patch, err := readPatch(filepath.Join(dir, id, "public.diff"))
		if err != nil {
			t.Fatal(err)
		}
		s, err := signatures(patch)
		if err != nil {
			t.Fatal(id, err)
		}
		return s
	}
	// IDs 001 and 002 share a head. Only the first survived the lineage filter.
	pairs := [][2]string{
		{"001", "003"}, {"001", "004"}, {"001", "006"}, {"003", "004"}, {"003", "006"}, {"004", "006"},
		{"004", "010"}, {"004", "012"}, {"008", "012"}, {"201", "208"}, {"204", "210"},
		{"406", "411"}, {"207", "213"},
	}
	var tp, fp, fn, tn int
	for _, pair := range pairs {
		matches := compare(load(pair[0]), load(pair[1]))
		predicted := false
		for _, m := range matches {
			t.Logf("%s/%d %s/%d %s aligned=%d opposed=%d similarity=%.3f candidate=%t", pair[0], m.Left, pair[1], m.Right, m.Anchor, m.Same, m.Opposite, m.Similarity, m.candidate())
			predicted = predicted || m.candidate()
		}
		if len(matches) == 0 {
			t.Log(pair, "no anchor join")
		}
		positive := pair == [2]string{"406", "411"} || pair == [2]string{"004", "010"}
		switch {
		case positive && predicted:
			tp++
		case positive:
			fn++
		case predicted:
			fp++
		default:
			tn++
		}
	}
	t.Logf("TP=%d FP=%d FN=%d TN=%d", tp, fp, fn, tn)
}
