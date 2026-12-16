package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/atlas"
	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/unidiff"
)

// Keep old and new calls separate. A selector alone cannot identify its receiver.
type callKey struct {
	scope, name string
	method      bool
}

type callIndex struct {
	targets map[callKey][]int // 0 for a declaration outside all changed rows
	sites   map[callKey][]int
}

func newCalls() *callIndex {
	return &callIndex{map[callKey][]int{}, map[callKey][]int{}}
}

type names map[string]bool

func (n names) single() string {
	if len(n) == 1 {
		for name := range n {
			return name
		}
	}
	return ""
}

func receiver(expr ast.Expr) string {
	switch v := expr.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.StarExpr:
		return receiver(v.X)
	case *ast.IndexExpr:
		return receiver(v.X)
	case *ast.IndexListExpr:
		return receiver(v.X)
	case *ast.ParenExpr:
		return receiver(v.X)
	}
	return ""
}

// rows maps changed lines on one side to one-based hunk IDs across the range.
func inspectSide(src []byte, scope string, rows map[int]int, touched []names, calls *callIndex) error {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "", src, parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	scope += "/" + f.Name.Name
	// Git uses physical coordinates even for files with //line directives.
	line := func(pos token.Pos) int { return fs.PositionFor(pos, false).Line }
	record := func(node ast.Node, name string) int {
		first, last := line(node.Pos()), line(node.End())
		hunk := 0
		for i := first; i <= last; i++ {
			if id := rows[i]; id != 0 {
				touched[id-1][name] = true
				if hunk != 0 && hunk != id {
					hunk = -1 // no unique target hunk
				} else {
					hunk = id
				}
			}
		}
		return hunk
	}
	for _, d := range f.Decls {
		switch v := d.(type) {
		case *ast.FuncDecl:
			name := v.Name.Name
			if v.Recv != nil {
				if len(v.Recv.List) != 1 {
					continue
				}
				typ := receiver(v.Recv.List[0].Type)
				if typ == "" {
					continue
				}
				name = typ + "." + name
			}
			id := record(v, name)
			if calls != nil {
				key := callKey{scope, v.Name.Name, v.Recv != nil}
				calls.targets[key] = append(calls.targets[key], id)
			}
		case *ast.GenDecl:
			for _, s := range v.Specs {
				switch spec := s.(type) {
				case *ast.TypeSpec:
					record(spec, spec.Name.Name)
				case *ast.ValueSpec:
					for _, ident := range spec.Names {
						record(spec, ident.Name)
					}
				}
			}
		}
	}
	if calls != nil {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if id := rows[line(call.Lparen)]; id != 0 {
				var key callKey
				switch fn := call.Fun.(type) {
				case *ast.Ident:
					key = callKey{scope, fn.Name, false}
				case *ast.SelectorExpr:
					key = callKey{scope, fn.Sel.Name, true}
				default:
					return true
				}
				calls.sites[key] = append(calls.sites[key], id)
			}
			return true
		})
	}
	return nil
}

// Only link uniquely located callees. Keep the minimum group ID for stability.
func (c *callIndex) link(groups []int) int {
	n := 0
	for key, sites := range c.sites {
		targets := c.targets[key]
		if len(targets) != 1 || targets[0] <= 0 {
			continue
		}
		for _, site := range sites {
			a, b := groups[site-1], groups[targets[0]-1]
			if a == b {
				continue
			}
			n++
			for i, g := range groups {
				if g == max(a, b) {
					groups[i] = min(a, b)
				}
			}
		}
	}
	return n
}

func TestSpanEvidence(t *testing.T) {
	const old = `package p
//line virtual.go:40
func (x *A[T]) Run() {}
func (y B) Run() {}
func Gone() {}
func Caller() { a.Run(); Gone() }
`
	touched := []names{{}, {}, {}, {}}
	calls := newCalls()
	if err := inspectSide([]byte(old), "old", map[int]int{3: 1, 4: 2, 5: 3, 6: 4}, touched, calls); err != nil {
		t.Fatal(err)
	}
	if touched[0].single() != "A.Run" || touched[1].single() != "B.Run" || touched[2].single() != "Gone" {
		t.Fatal(touched)
	}
	groups := []int{1, 2, 3, 4}
	if calls.link(groups) != 1 || !slices.Equal(groups, []int{1, 2, 3, 3}) {
		t.Fatalf("ambiguous Run must abstain, deleted Gone must link: %v", groups)
	}
	if err := inspectSide(nil, "new", map[int]int{1: 1}, touched, calls); err == nil || touched[0].single() != "A.Run" {
		t.Fatal("missing source must be reported and supply no new evidence")
	}
}

type goRange struct {
	id, order string
	files     []forge.FileDiff
	blobs     [][2][]byte
}

var headerLine = regexp.MustCompile(`(?m)^@@ [^\n]*? @@[^\n]*`)

// Replay the unmodified grouping function. Its only use of declaration names
// is an equality check within a file. Synthetic headers encode that equality.
func (r goRange) run(t testing.TB, mode string, log bool) []int {
	files := slices.Clone(r.files)
	var calls *callIndex
	if mode == "calls" {
		calls = newCalls()
	}
	offsets := make(map[string]int)
	order := ""
	touched := make([]names, len(r.order))
	for i, f := range files {
		start := len(order)
		if _, seen := offsets[f.Path]; seen {
			t.Fatalf("%s: duplicate file %s", r.id, f.Path)
		}
		offsets[f.Path] = start
		hunks, err := unidiff.ParseHunks(f.Patch, 64<<10)
		if err != nil {
			t.Fatal(err)
		}
		order += strings.Repeat(string(rune('a'+i)), len(hunks))
		if !strings.HasPrefix(r.order, order) {
			t.Fatalf("%s: file order mismatch", r.id)
		}
		if mode == "headers" {
			continue
		}
		rows := [2]map[int]int{{}, {}}
		for j, h := range hunks {
			id := start + j + 1
			touched[id-1] = names{}
			for _, l := range h.Lines {
				switch l.Kind {
				case '-':
					rows[0][l.OldLine] = id
				case '+':
					rows[1][l.NewLine] = id
				}
			}
		}
		for side, blob := range r.blobs[i] {
			if blob == nil && len(rows[side]) == 0 {
				continue
			}
			if err := inspectSide(blob, fmt.Sprintf("%d/%s", side, path.Dir(f.Path)), rows[side], touched, calls); err != nil {
				t.Fatalf("%s %s side %d: %v", r.id, f.Path, side, err)
			}
		}
		ids := map[string]int{}
		j := 0
		files[i].Patch = headerLine.ReplaceAllStringFunc(f.Patch, func(header string) string {
			h := hunks[j]
			all := touched[start+j]
			j++
			name := all.single()
			if log && mode == "spans" {
				before := unidiff.AnchorFor(h)
				t.Logf("audit %s %s %d header=%q hit=%t names=%d single=%q", r.id, f.Path, j, before, all[before], len(all), name)
			}
			prefix, _, _ := strings.Cut(header, " @@")
			if name == "" {
				return prefix + " @@"
			}
			if ids[name] == 0 {
				ids[name] = len(ids) + 1
			}
			return fmt.Sprintf("%s @@ func Symbol%d()", prefix, ids[name])
		})
		if j != len(hunks) {
			t.Fatal("hunk header mismatch")
		}
	}
	if order != r.order {
		t.Fatalf("%s: incomplete input", r.id)
	}
	result := atlas.Slice(files)
	if len(result.Unknown) != 0 {
		t.Fatal(result.Unknown)
	}
	groups := make([]int, len(order))
	for i, u := range result.Units {
		for _, h := range u.Hunks {
			groups[offsets[h.Path]+h.Hunk-1] = i + 1
		}
	}
	if slices.Contains(groups, 0) {
		t.Fatal("missing assignment")
	}
	if calls != nil {
		merged := calls.link(groups)
		if log {
			t.Logf("calls %s merged=%d", r.id, merged)
		}
	}
	return groups
}

// Only read trusted local object databases. No checkout or lazy object fetch.
func gitBytes(t testing.TB, dir string, args ...string) []byte {
	t.Helper()
	const maxBytes = 4 << 20
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-lazy-fetch", "--no-replace-objects", "-C", dir}, args...)...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(io.LimitReader(out, maxBytes+1))
	if err != nil || len(data) > maxBytes {
		cancel()
	}
	wait := cmd.Wait()
	if err != nil || wait != nil || len(data) > maxBytes {
		t.Fatalf("%s git %v: read=%v exit=%v bytes=%d", dir, args, err, wait, len(data))
	}
	return data
}

func goRanges(t testing.TB) []goRange {
	root := os.Getenv("ATLAS_STUDY")
	if root == "" {
		t.Skip("set ATLAS_STUDY to the prepared local object databases")
	}
	data, err := os.Open("gold.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	reader := csv.NewReader(data)
	reader.Comma = '\t'
	rows, err := reader.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var ranges []goRange
	expected := strings.Fields("202 203 206 207 208 210 213 214")
	sha := regexp.MustCompile(`^[a-f0-9]{40}$`)
	count, size, patches := 0, 0, 0
	for _, row := range rows {
		if len(row) < 6 || !slices.Contains(expected, row[0]) {
			continue
		}
		if len(ranges) >= len(expected) || expected[len(ranges)] != row[0] {
			t.Fatalf("unexpected or duplicate range %s", row[0])
		}
		if !sha.MatchString(row[2]) || !sha.MatchString(row[3]) {
			t.Fatal("expected pinned commit IDs")
		}
		dir := filepath.Join(root, row[0])
		diff := gitBytes(t, dir, "diff", "--no-ext-diff", "--no-textconv", "--no-renames",
			"--diff-algorithm=myers", "-O/dev/null", "--default-prefix", "--no-color",
			"--inter-hunk-context=0", "-U3", row[2], row[3], "--")
		patches += len(diff)
		files, err := unidiff.Parse(bytes.NewReader(diff), 64<<10)
		if err != nil {
			t.Fatal(err)
		}
		if len(files) == 0 || len(files) > len(row[5]) {
			t.Fatalf("%s: unexpected file count", row[0])
		}
		r := goRange{row[0], row[5], files, make([][2][]byte, len(files))}
		for i, f := range files {
			for side, rev := range row[2:4] {
				if (side == 0 && f.Status == "added") || (side == 1 && f.Status == "removed") {
					continue
				}
				blob := gitBytes(t, dir, "cat-file", "blob", rev+":"+f.Path)
				r.blobs[i][side] = blob
				size += len(blob)
				count++
			}
		}
		ranges = append(ranges, r)
	}
	if len(ranges) != len(expected) {
		t.Fatalf("expected eight pinned Go ranges, got %d", len(ranges))
	}
	t.Logf("diff bytes=%d blobs=%d source bytes=%d", patches, count, size)
	return ranges
}

func TestGoSpanStudy(t *testing.T) {
	ranges := goRanges(t)
	for _, mode := range []string{"headers", "spans", "calls"} {
		results := map[string][]int{}
		for _, r := range ranges {
			results[r.id] = r.run(t, mode, true)
		}
		line, err := json.Marshal(results)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("predictions %s %s", mode, line)
	}
}

func BenchmarkGoSpanStudy(b *testing.B) {
	ranges := goRanges(b)
	for _, mode := range []string{"headers", "spans", "calls"} {
		b.Run(mode, func(b *testing.B) {
			for b.Loop() {
				for _, r := range ranges {
					r.run(b, mode, false)
				}
			}
		})
	}
}
