package eval

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestScoreForkMatchesPythonCases(t *testing.T) {
	p, r, f, err := ScoreFork("AAB?-", []string{"5", "5", "7", "7", "5"})
	if err != nil || p != 1 || r != 1 || f != 1 {
		t.Fatalf("%v %v %v %v", p, r, f, err)
	}
	p, _, _, err = ScoreFork("AAB?-", Chars("AAAAA"))
	if err != nil || Format4(p) != "0.5556" {
		t.Fatalf("precision %s %v", Format4(p), err)
	}
	_, rec, _, err := ScoreFork("AAB?-", Chars("ABCDE"))
	if err != nil || Format4(rec) != "0.6667" {
		t.Fatalf("recall %s", Format4(rec))
	}
	if _, _, _, err := ScoreFork("AAB?-", Chars("AA")); err == nil {
		t.Fatal("short prediction accepted")
	}
}

func TestNoiseIsSeparateFromGrouping(t *testing.T) {
	tp, fp, fn, support, err := NoiseCounts("A-?", []bool{true, true, true})
	if err != nil || tp != 1 || fp != 1 || fn != 0 || support != 2 {
		t.Fatalf("tp=%d fp=%d fn=%d support=%d %v", tp, fp, fn, support, err)
	}
	_, _, f, err := ScoreFork("A-", []string{"1", "9"})
	if err != nil || f != 1 {
		t.Fatal("a dash was scored as a failed group")
	}
}

func TestGoldBaselines(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	path := filepath.Join(filepath.Dir(file), "..", "..", "experiments", "started", "feature-atlas", "gold.tsv")
	rows, err := LoadGold(path)
	if err != nil {
		t.Skip(err)
	}
	if len(rows) != 26 {
		t.Fatalf("rows %d", len(rows))
	}
	single := map[string][]string{}
	perFile := map[string][]string{}
	for _, row := range rows {
		single[row.ID] = Chars(strings.Repeat("A", len(row.Files)))
		perFile[row.ID] = Chars(row.Files)
		if _, _, f, err := ScoreFork(row.Units, Chars(row.Units)); err != nil || f != 1 {
			t.Fatalf("%s self-score %v", row.ID, err)
		}
	}
	_, _, f, n, err := Macro(rows, single, "test")
	if err != nil || n != 14 || Format4(f) != "0.9093" {
		t.Fatalf("whole-fork eval %s n=%d %v", Format4(f), n, err)
	}
	_, _, f, n, err = Macro(rows, perFile, "test")
	if err != nil || n != 14 || Format4(f) != "0.6259" {
		t.Fatalf("per-file eval %s n=%d %v", Format4(f), n, err)
	}
	_, _, f, _, err = Macro(rows, single, "dev")
	if err != nil || Format4(f) != "0.8900" {
		t.Fatalf("whole-fork dev %s", Format4(f))
	}
}

func TestPilotDecisionsPresent(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	d, err := LoadPilotDecisions(filepath.Join(filepath.Dir(file), "testdata", "atlas_pilot_decisions.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Convergence) != 5 || len(d.Drift) != 11 || len(d.Hotspots) != 1 || len(d.Pairing) != 4 {
		t.Fatalf("%+v", d)
	}
	edited, unchanged := 0, 0
	for _, row := range d.Drift {
		switch row.Outcome {
		case "edited":
			edited += len(splitIDs(row.IDs))
		case "unchanged":
			unchanged += len(splitIDs(row.IDs))
		default:
			t.Fatalf("outcome %s", row.Outcome)
		}
	}
	if edited != 20 || unchanged != 4 {
		t.Fatalf("drift comparisons edited=%d unchanged=%d", edited, unchanged)
	}
	if d.Hotspots[0].Symbol != "readRowGroup" || d.Hotspots[0].Retained != 4 || d.Hotspots[0].RelatedExcluded != "002" {
		t.Fatalf("%+v", d.Hotspots[0])
	}
	if d.Pairing[0].Outcome != "applies_incompatible" {
		t.Fatal(d.Pairing[0])
	}
}

func splitIDs(s string) []string { return strings.Split(s, ",") }

func TestLoadGoldRejectsMissingColumn(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gold.tsv")
	if err := os.WriteFile(path, []byte("id\tsplit\n000\tdev\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadGold(path); err == nil {
		t.Fatal("missing column accepted")
	}
}
