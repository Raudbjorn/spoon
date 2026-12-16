// Replay bounded local Git diffs in the order of the annotation manifest.
package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"github.com/svnbjrn/spoon/internal/atlas"
	"github.com/svnbjrn/spoon/internal/unidiff"
)

func replay(dir string, manifest io.Reader) (map[string][]int, error) {
	table := csv.NewReader(manifest)
	table.Comma = '\t'
	rows, err := table.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 || len(rows[0]) < 6 || rows[0][0] != "id" || rows[0][5] != "files" {
		return nil, fmt.Errorf("expected gold.tsv")
	}
	out := make(map[string][]int)
	idPattern := regexp.MustCompile("^[0-9]{3}$")
	for _, r := range rows[1:] {
		id := r[0]
		if !idPattern.MatchString(id) || out[id] != nil {
			return nil, fmt.Errorf("bad range ID %q", id)
		}
		patch, err := readPatch(filepath.Join(dir, id, "public.diff"))
		if err != nil {
			return nil, err
		}
		files, err := unidiff.Parse(bytes.NewReader(patch), 64<<10)
		if err != nil {
			return nil, err
		}
		seen := make(map[string]bool)
		for _, f := range files {
			if seen[f.Path] {
				return nil, fmt.Errorf("%s: repeated path %q", id, f.Path)
			}
			seen[f.Path] = true
		}
		result := atlas.Slice(files)
		if len(result.Unknown) > 0 {
			return nil, fmt.Errorf("%s: %v", id, result.Unknown)
		}
		type key struct {
			path string
			hunk int
		}
		unit := make(map[key]int)
		for i, u := range result.Units {
			for _, h := range u.Hunks {
				unit[key{h.Path, h.Hunk}] = i + 1
			}
		}
		counts := make([]int, len(files))
		for _, letter := range r[5] {
			i := int(letter - 'a')
			if i < 0 || i >= len(files) {
				return nil, fmt.Errorf("%s: unexpected file", id)
			}
			counts[i]++
			label := unit[key{files[i].Path, counts[i]}]
			if label == 0 {
				return nil, fmt.Errorf("%s: missing hunk", id)
			}
			out[id] = append(out[id], label)
		}
		if len(unit) != len(out[id]) {
			return nil, fmt.Errorf("%s: annotation count mismatch", id)
		}
	}
	return out, nil
}

func readPatch(name string) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const limit = 4 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if len(data) > limit {
		return nil, fmt.Errorf("oversized patch %s", name)
	}
	return data, err
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: replay DIRECTORY <gold.tsv")
		os.Exit(2)
	}
	results, err := replay(os.Args[1], os.Stdin)
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(results)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
