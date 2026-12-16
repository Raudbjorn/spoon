package eval

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
)

// GoldRow is one labelled fork range from experiments/started/feature-atlas/gold.tsv.
type GoldRow struct {
	ID        string
	Split     string
	Files     string
	Units     string
	Roles     string
	Rationale string
}

// LoadGold reads the pilot TSV. It rejects a duplicate id and an incomplete annotation.
func LoadGold(path string) ([]GoldRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comma = '\t'
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return nil, err
	}
	required := []string{"id", "split", "files", "units", "roles", "rationale"}
	col := map[string]int{}
	for i, h := range header {
		col[h] = i
	}
	for _, req := range required {
		if _, ok := col[req]; !ok {
			return nil, fmt.Errorf("missing required column %q", req)
		}
	}
	var rows []GoldRow
	seen := map[string]bool{}
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		for _, req := range required {
			if col[req] >= len(rec) {
				return nil, fmt.Errorf("record too short: missing column %q", req)
			}
		}
		row := GoldRow{
			ID: rec[col["id"]], Split: rec[col["split"]], Files: rec[col["files"]],
			Units: rec[col["units"]], Roles: rec[col["roles"]], Rationale: rec[col["rationale"]],
		}
		if seen[row.ID] || len(row.Units) != len(row.Files) || len(row.Units) != len(row.Roles) || row.Rationale == "" || (row.Split != "dev" && row.Split != "test") {
			return nil, fmt.Errorf("invalid annotation %s", row.ID)
		}
		letter := false
		for _, u := range row.Units {
			if u != '?' && u != '-' && (u < 'A' || u > 'E') {
				return nil, fmt.Errorf("invalid annotation %s", row.ID)
			}
			if unicode.IsUpper(u) {
				letter = true
			}
		}
		for _, role := range row.Roles {
			if !strings.ContainsRune("STCDGLX", role) {
				return nil, fmt.Errorf("invalid annotation %s", row.ID)
			}
		}
		if !letter {
			return nil, fmt.Errorf("invalid annotation %s", row.ID)
		}
		seen[row.ID] = true
		rows = append(rows, row)
	}
	return rows, nil
}

// ScoreFork is B-cubed precision, recall and F1 for one fork.
// Question marks and dashes are excluded. A short prediction is an error.
func ScoreFork(units string, predicted []string) (precision, recall, f1 float64, err error) {
	runes := []rune(units)
	if len(predicted) != len(runes) {
		return 0, 0, 0, fmt.Errorf("incomplete prediction")
	}
	type pair struct{ u, v string }
	var pairs []pair
	actual := map[string]int{}
	proposed := map[string]int{}
	common := map[pair]int{}
	for i, u := range runes {
		if u == '?' || u == '-' {
			continue
		}
		v := predicted[i]
		p := pair{string(u), v}
		pairs = append(pairs, p)
		actual[p.u]++
		proposed[p.v]++
		common[p]++
	}
	if len(pairs) == 0 {
		return 0, 0, 0, fmt.Errorf("no labelled positions")
	}
	var ps, rs float64
	for _, p := range pairs {
		ps += float64(common[p]) / float64(proposed[p.v])
		rs += float64(common[p]) / float64(actual[p.u])
	}
	precision = ps / float64(len(pairs))
	recall = rs / float64(len(pairs))
	f1 = 2 * precision * recall / (precision + recall)
	return precision, recall, f1, nil
}

// Macro averages per-fork scores. predictions must cover every row in the split.
func Macro(rows []GoldRow, predictions map[string][]string, split string) (precision, recall, f1 float64, n int, err error) {
	var ps, rs, fs []float64
	for _, row := range rows {
		if row.Split != split {
			continue
		}
		pred, ok := predictions[row.ID]
		if !ok {
			return 0, 0, 0, 0, fmt.Errorf("missing prediction %s", row.ID)
		}
		p, r, f, err := ScoreFork(row.Units, pred)
		if err != nil {
			return 0, 0, 0, 0, fmt.Errorf("%s: %w", row.ID, err)
		}
		ps = append(ps, p)
		rs = append(rs, r)
		fs = append(fs, f)
	}
	if len(fs) == 0 {
		return 0, 0, 0, 0, fmt.Errorf("no rows in %s", split)
	}
	return mean(ps), mean(rs), mean(fs), len(fs), nil
}

func mean(xs []float64) float64 {
	var s float64
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

// Format4 matches score.py's four-decimal print.
func Format4(v float64) string { return fmt.Sprintf("%.4f", v) }

// Chars splits a gold letter string into the prediction shape score.py zips.
func Chars(s string) []string {
	runes := []rune(s)
	out := make([]string, len(runes))
	for i, r := range runes {
		out[i] = string(r)
	}
	return out
}

// NoiseCounts treats a dash as the positive class and a letter as negative.
// Question marks are skipped. predicted true means "called noise".
func NoiseCounts(units string, predicted []bool) (tp, fp, fn, support int, err error) {
	runes := []rune(units)
	if len(predicted) != len(runes) {
		return 0, 0, 0, 0, fmt.Errorf("incomplete prediction")
	}
	for i, u := range runes {
		var positive bool
		switch u {
		case '-':
			positive = true
		case '?':
			continue
		default:
			positive = false
		}
		support++
		switch {
		case positive && predicted[i]:
			tp++
		case !positive && predicted[i]:
			fp++
		case positive && !predicted[i]:
			fn++
		}
	}
	return tp, fp, fn, support, nil
}

// PilotDecisions is the frozen inspection panel. It is not a precision target.
type PilotDecisions struct {
	Convergence []struct {
		Pair, Decision, Retrieved string
	} `json:"convergence"`
	Drift []struct {
		IDs, Declaration, Outcome string
	} `json:"drift"`
	Hotspots []struct {
		Symbol          string
		Retained        int
		RelatedExcluded string `json:"related_excluded"`
	} `json:"hotspots"`
	Pairing []struct {
		Donor, Receiver, Outcome string
	} `json:"pairing"`
}

func LoadPilotDecisions(path string) (PilotDecisions, error) {
	var d PilotDecisions
	raw, err := os.ReadFile(path)
	if err != nil {
		return d, err
	}
	err = json.Unmarshal(raw, &d)
	return d, err
}
