package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestProductionWritesUseTypedOutput is the canonical inventory of cmd/spn's
// actual writer boundaries and writer handoffs, including output.go. A new
// boundary fails until it receives a deliberate StreamKind disposition here.
func TestProductionWritesUseTypedOutput(t *testing.T) {
	_, here, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	dir := filepath.Dir(here)
	fset := token.NewFileSet()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		got = append(got, outputSites(file, fset)...)
	}
	sort.Strings(got)
	want := make([]string, 0, len(approvedOutputSites))
	for site, kind := range approvedOutputSites {
		if kind != StreamData && kind != StreamHuman && kind != StreamError {
			t.Fatalf("invalid stream classification for %s: %q", site, kind)
		}
		want = append(want, site+"|"+string(kind))
	}
	sort.Strings(want)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("unreviewed output boundary inventory:\n%s\n\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Exact locations make a new same-named helper, imported writer, composite
// handoff, or direct write an explicit review event rather than an inherited
// default. Structured records and agentio envelopes are data; the four
// presentation routes identify the only human/error text currently emitted.
// Persisting before failed-result skips moves the CSV warning site without changing its stream kind.
// Keeping epsilon presence in ClusterOptions shifts later forks.go sites by one line; stream kinds are unchanged.
// Related discovery adds an opt-in and structured diagnostics; line shifts below
// preserve existing stream kinds. Its configuration error is also structured data.
// Export adds only structured errors and JSON or NDJSON data handoffs.
var approvedOutputSites = map[string]StreamKind{
	"arena_check.go:14:call:Emit":         StreamData,
	"arena_check.go:16:call:NewEncoder":   StreamData,
	"atlas_view.go:20:call:WriteString":   StreamData,
	"atlas_view.go:24:call:WriteString":   StreamData,
	"atlas_view.go:28:call:NewEncoder":    StreamData,
	"atlas_view.go:32:call:WriteLedger":   StreamData,
	"equiv_cmd.go:14:call:Emit":           StreamData,
	"equiv_cmd.go:18:call:Emit":           StreamData,
	"equiv_cmd.go:23:call:Emit":           StreamData,
	"equiv_cmd.go:25:call:Fprintln":       StreamData,
	"eval.go:106:call:Emit":               StreamData,
	"eval.go:111:call:Emit":               StreamData,
	"eval.go:116:call:Emit":               StreamData,
	"eval.go:122:call:Emit":               StreamData,
	"eval.go:134:call:Emit":               StreamData,
	"eval.go:137:call:Emit":               StreamData,
	"eval.go:143:call:Emit":               StreamData,
	"eval.go:146:call:Emit":               StreamData,
	"eval.go:153:call:Emit":               StreamData,
	"eval.go:157:call:Emit":               StreamData,
	"eval.go:160:call:Emit":               StreamData,
	"eval.go:163:call:Emit":               StreamData,
	"eval.go:168:call:Emit":               StreamData,
	"eval.go:174:call:Emit":               StreamData,
	"eval.go:178:call:Emit":               StreamData,
	"eval.go:182:call:Emit":               StreamData,
	"eval.go:214:call:Emit":               StreamData,
	"eval.go:222:call:Emit":               StreamData,
	"eval.go:224:call:Emit":               StreamData,
	"eval.go:252:call:Emit":               StreamData,
	"eval.go:274:call:Emit":               StreamData,
	"eval.go:60:call:Emit":                StreamData,
	"eval.go:66:call:Emit":                StreamData,
	"eval.go:74:call:Emit":                StreamData,
	"eval.go:79:call:Emit":                StreamData,
	"eval.go:83:call:Emit":                StreamData,
	"eval.go:88:call:Emit":                StreamData,
	"eval.go:94:call:Emit":                StreamData,
	"eval.go:99:call:Emit":                StreamData,
	"export_patches.go:12:call:Emit":      StreamData,
	"export_patches.go:16:call:Emit":      StreamData,
	"export_patches.go:21:call:Emit":      StreamData,
	"export_patches.go:24:call:Emit":      StreamData,
	"forks.go:1004:call:Emit":             StreamData,
	"forks.go:1018:call:Emit":             StreamData,
	"forks.go:1051:call:Emit":             StreamData,
	"forks.go:1064:call:Emit":             StreamData,
	"forks.go:1090:call:Emit":             StreamData,
	"forks.go:1123:call:add":              StreamData,
	"forks.go:1128:call:Emit":             StreamData,
	"forks.go:1137:call:Emit":             StreamData,
	"forks.go:1142:call:Emit":             StreamData,
	"forks.go:1144:call:finish":           StreamData,
	"forks.go:1145:call:Emit":             StreamData,
	"forks.go:1149:call:WriteNDJSON":      StreamData,
	"forks.go:123:call:Emit":              StreamData,
	"forks.go:1340:call:WriteNDJSON":      StreamData,
	"forks.go:1368:call:WriteNDJSON":      StreamData,
	"forks.go:1391:call:WriteNDJSON":      StreamData,
	"forks.go:1407:call:WriteNDJSON":      StreamData,
	"forks.go:1424:call:WriteNDJSON":      StreamData,
	"forks.go:144:call:Emit":              StreamData,
	"forks.go:1488:call:WriteNDJSON":      StreamData,
	"forks.go:1496:call:WriteNDJSON":      StreamData,
	"forks.go:1925:call:Emit":             StreamData,
	"forks.go:1944:call:WriteNDJSON":      StreamData,
	"forks.go:1968:call:Emit":             StreamData,
	"forks.go:1972:call:Emit":             StreamData,
	"forks.go:2063:call:WriteNDJSON":      StreamData,
	"forks.go:2106:call:WriteNDJSON":      StreamData,
	"forks.go:2117:call:WriteNDJSON":      StreamData,
	"forks.go:2147:call:WriteNDJSON":      StreamData,
	"forks.go:2179:call:WriteNDJSON":      StreamData,
	"forks.go:2199:call:WriteNDJSON":      StreamData,
	"forks.go:2216:call:WriteNDJSON":      StreamData,
	"forks.go:2275:call:Emit":             StreamData,
	"forks.go:2289:call:WriteNDJSON":      StreamData,
	"forks.go:2334:call:Emit":             StreamData,
	"forks.go:2343:call:Emit":             StreamData,
	"forks.go:2347:call:WriteNDJSON":      StreamData,
	"forks.go:238:call:Emit":              StreamData,
	"forks.go:244:call:Emit":              StreamData,
	"forks.go:251:call:Emit":              StreamData,
	"forks.go:256:call:Emit":              StreamData,
	"forks.go:282:call:Emit":              StreamData,
	"forks.go:296:call:Emit":              StreamData,
	"forks.go:309:call:Emit":              StreamData,
	"forks.go:314:call:Emit":              StreamData,
	"forks.go:325:call:Emit":              StreamData,
	"forks.go:335:call:Emit":              StreamData,
	"forks.go:340:call:Emit":              StreamData,
	"forks.go:345:call:Emit":              StreamData,
	"forks.go:350:call:Emit":              StreamData,
	"forks.go:355:call:Emit":              StreamData,
	"forks.go:360:call:Emit":              StreamData,
	"forks.go:365:call:Emit":              StreamData,
	"forks.go:370:call:Emit":              StreamData,
	"forks.go:375:call:Emit":              StreamData,
	"forks.go:382:call:Emit":              StreamData,
	"forks.go:391:call:Emit":              StreamData,
	"forks.go:396:call:Emit":              StreamData,
	"forks.go:402:call:Emit":              StreamData,
	"forks.go:411:call:Emit":              StreamData,
	"forks.go:417:call:Emit":              StreamData,
	"forks.go:425:call:Emit":              StreamData,
	"forks.go:430:call:Emit":              StreamData,
	"forks.go:435:call:Emit":              StreamData,
	"forks.go:440:call:Emit":              StreamData,
	"forks.go:446:call:Emit":              StreamData,
	"forks.go:451:call:Emit":              StreamData,
	"forks.go:456:call:Emit":              StreamData,
	"forks.go:461:call:Emit":              StreamData,
	"forks.go:466:call:Emit":              StreamData,
	"forks.go:473:call:Emit":              StreamData,
	"forks.go:478:call:Emit":              StreamData,
	"forks.go:484:call:Emit":              StreamData,
	"forks.go:490:call:Emit":              StreamData,
	"forks.go:495:call:Emit":              StreamData,
	"forks.go:500:call:Emit":              StreamData,
	"forks.go:505:call:Emit":              StreamData,
	"forks.go:510:call:Emit":              StreamData,
	"forks.go:516:call:Emit":              StreamData,
	"forks.go:546:call:Emit":              StreamData,
	"forks.go:554:call:Emit":              StreamData,
	"forks.go:559:call:Emit":              StreamData,
	"forks.go:565:call:Emit":              StreamData,
	"forks.go:574:call:Emit":              StreamData,
	"forks.go:578:call:Emit":              StreamData,
	"forks.go:583:call:Emit":              StreamData,
	"forks.go:588:call:Emit":              StreamData,
	"forks.go:593:call:Emit":              StreamData,
	"forks.go:598:call:Emit":              StreamData,
	"forks.go:603:call:Emit":              StreamData,
	"forks.go:608:call:Emit":              StreamData,
	"forks.go:613:call:Emit":              StreamData,
	"forks.go:620:call:Emit":              StreamData,
	"forks.go:623:call:Emit":              StreamData,
	"forks.go:626:call:Emit":              StreamData,
	"forks.go:635:call:Emit":              StreamData,
	"forks.go:638:call:Emit":              StreamData,
	"forks.go:644:call:Emit":              StreamData,
	"forks.go:648:call:Emit":              StreamData,
	"forks.go:653:call:Emit":              StreamData,
	"forks.go:658:call:Emit":              StreamData,
	"forks.go:671:call:Emit":              StreamData,
	"forks.go:676:call:Emit":              StreamData,
	"forks.go:679:call:Emit":              StreamData,
	"forks.go:697:call:Emit":              StreamData,
	"forks.go:702:call:Emit":              StreamData,
	"forks.go:705:call:Emit":              StreamData,
	"forks.go:708:call:Emit":              StreamData,
	"forks.go:711:call:Emit":              StreamData,
	"forks.go:714:call:Emit":              StreamData,
	"forks.go:718:call:Emit":              StreamData,
	"forks.go:721:call:Emit":              StreamData,
	"forks.go:724:call:Emit":              StreamData,
	"forks.go:735:call:Emit":              StreamData,
	"forks.go:742:call:Emit":              StreamData,
	"forks.go:787:call:WriteNDJSON":       StreamData,
	"forks.go:854:call:NewTextHandler":    StreamData,
	"forks.go:869:call:WriteNDJSON":       StreamData,
	"forks.go:879:call:Emit":              StreamData,
	"forks.go:917:call:Emit":              StreamData,
	"forks.go:942:call:Emit":              StreamData,
	"forks.go:952:call:Emit":              StreamData,
	"forks.go:964:call:WriteNDJSON":       StreamData,
	"forks.go:991:call:Emit":              StreamData,
	"forks.go:994:call:Emit":              StreamData,
	"main.go:103:call:Emit":               StreamData,
	"main.go:109:call:writeError":         StreamError,
	"main.go:112:call:writeError":         StreamError,
	"main.go:131:call:Run":                StreamData,
	"main.go:58:call:Emit":                StreamData,
	"main.go:62:call:Emit":                StreamData,
	"main.go:65:call:Emit":                StreamData,
	"main.go:69:call:writeHuman":          StreamHuman,
	"main.go:72:call:writeHuman":          StreamHuman,
	"main.go:77:call:Emit":                StreamData,
	"mcp_cmd.go:13:call:Emit":             StreamData,
	"mcp_cmd.go:17:call:Emit":             StreamData,
	"mcp_cmd.go:22:call:Emit":             StreamData,
	"mcp_cmd.go:24:call:Write":            StreamData,
	"output.go:110:call:WriteJSON":        StreamData,
	"output.go:114:call:WriteNDJSON":      StreamData,
	"output.go:118:call:Emit":             StreamData,
	"output.go:124:call:NewWriter":        StreamData,
	"output.go:128:call:Write":            StreamData,
	"output.go:132:call:Flush":            StreamData,
	"output.go:138:return":                StreamData,
	"output.go:97:call:Write":             StreamData,
	"pr.go:46:call:Bootstrap":             StreamError,
	"pr.go:58:call:Emit":                  StreamData,
	"pr.go:65:call:Emit":                  StreamData,
	"pr.go:71:call:Emit":                  StreamData,
	"pr.go:85:call:WriteJSON":             StreamData,
	"pr.go:86:call:Emit":                  StreamData,
	"rate_limit.go:29:call:WriteNDJSON":   StreamData,
	"repo.go:105:call:Emit":               StreamData,
	"repo.go:108:call:Emit":               StreamData,
	"repo.go:114:call:Emit":               StreamData,
	"repo.go:117:call:Emit":               StreamData,
	"repo.go:122:call:Emit":               StreamData,
	"repo.go:130:call:Emit":               StreamData,
	"repo.go:132:call:WriteJSON":          StreamData,
	"repo.go:133:call:Emit":               StreamData,
	"repo.go:140:call:Emit":               StreamData,
	"repo.go:148:call:Emit":               StreamData,
	"repo.go:151:call:WriteJSON":          StreamData,
	"repo.go:152:call:Emit":               StreamData,
	"repo.go:59:call:Bootstrap":           StreamError,
	"repo.go:71:call:Emit":                StreamData,
	"repo.go:80:call:Emit":                StreamData,
	"repo.go:91:call:Emit":                StreamData,
	"repo.go:98:call:Emit":                StreamData,
	"search_ledger.go:14:call:Emit":       StreamData,
	"search_ledger.go:18:call:Emit":       StreamData,
	"search_ledger.go:23:call:Emit":       StreamData,
	"search_ledger.go:25:call:NewEncoder": StreamData,
	"search_ledger.go:29:call:Emit":       StreamData,
	"search.go:108:call:Emit":             StreamData,
	"search.go:113:call:Emit":             StreamData,
	"search.go:119:call:Emit":             StreamData,
	"search.go:122:call:Emit":             StreamData,
	"search.go:128:call:Emit":             StreamData,
	"search.go:131:call:Emit":             StreamData,
	"search.go:137:call:Emit":             StreamData,
	"search.go:142:call:Emit":             StreamData,
	"search.go:151:call:Emit":             StreamData,
	"search.go:158:call:Emit":             StreamData,
	"search.go:167:call:Emit":             StreamData,
	"search.go:179:call:Emit":             StreamData,
	"search.go:186:call:Emit":             StreamData,
	"search.go:205:call:Emit":             StreamData,
	"search.go:207:call:Emit":             StreamData,
	"search.go:211:call:Emit":             StreamData,
	"search.go:241:call:Emit":             StreamData,
	"search.go:392:call:WriteNDJSON":      StreamData,
	"search.go:409:call:WriteNDJSON":      StreamData,
	"search.go:420:call:WriteNDJSON":      StreamData,
	"search.go:440:call:WriteNDJSON":      StreamData,
	"search.go:447:call:WriteNDJSON":      StreamData,
	"search.go:77:call:Emit":              StreamData,
	"search.go:82:call:Emit":              StreamData,
	"search.go:88:call:Emit":              StreamData,
	"search.go:92:call:Emit":              StreamData,
	"search.go:97:call:Emit":              StreamData,
	"threads.go:108:call:Emit":            StreamData,
	"threads.go:117:call:Emit":            StreamData,
	"threads.go:121:call:Emit":            StreamData,
	"threads.go:124:call:Emit":            StreamData,
	"threads.go:130:call:Emit":            StreamData,
	"threads.go:142:call:Emit":            StreamData,
	"threads.go:149:call:Emit":            StreamData,
	"threads.go:175:call:WriteJSON":       StreamData,
	"threads.go:176:call:Emit":            StreamData,
	"threads.go:238:call:Emit":            StreamData,
	"threads.go:247:call:Emit":            StreamData,
	"threads.go:251:call:Emit":            StreamData,
	"threads.go:254:call:Emit":            StreamData,
	"threads.go:260:call:Emit":            StreamData,
	"threads.go:279:call:WriteNull":       StreamData,
	"threads.go:285:call:WriteJSON":       StreamData,
	"threads.go:286:call:Emit":            StreamData,
	"threads.go:299:call:Emit":            StreamData,
	"threads.go:314:call:Emit":            StreamData,
	"threads.go:320:call:Emit":            StreamData,
	"threads.go:326:call:Emit":            StreamData,
	"threads.go:333:call:Emit":            StreamData,
	"threads.go:340:call:Emit":            StreamData,
	"threads.go:347:call:Emit":            StreamData,
	"threads.go:354:call:Emit":            StreamData,
	"threads.go:359:call:Emit":            StreamData,
	"threads.go:363:call:Emit":            StreamData,
	"threads.go:366:call:Emit":            StreamData,
	"threads.go:369:call:Emit":            StreamData,
	"threads.go:374:call:Emit":            StreamData,
	"threads.go:385:call:Emit":            StreamData,
	"threads.go:390:call:Emit":            StreamData,
	"threads.go:404:call:WriteJSON":       StreamData,
	"threads.go:405:call:Emit":            StreamData,
	"threads.go:420:call:Emit":            StreamData,
	"threads.go:426:call:Emit":            StreamData,
	"threads.go:438:call:Emit":            StreamData,
	"threads.go:447:call:Emit":            StreamData,
	"threads.go:452:call:Emit":            StreamData,
	"threads.go:459:call:Emit":            StreamData,
	"threads.go:46:call:Bootstrap":        StreamError,
	"threads.go:464:call:Emit":            StreamData,
	"threads.go:469:call:Emit":            StreamData,
	"threads.go:503:call:WriteJSON":       StreamData,
	"threads.go:504:call:Emit":            StreamData,
	"threads.go:521:call:Emit":            StreamData,
	"threads.go:524:call:Emit":            StreamData,
	"threads.go:530:call:Emit":            StreamData,
	"threads.go:548:call:WriteJSON":       StreamData,
	"threads.go:549:call:Emit":            StreamData,
	"threads.go:563:call:Emit":            StreamData,
	"threads.go:566:call:Emit":            StreamData,
	"threads.go:572:call:Emit":            StreamData,
	"threads.go:58:call:Emit":             StreamData,
	"threads.go:586:call:WriteJSON":       StreamData,
	"threads.go:587:call:Emit":            StreamData,
	"threads.go:615:call:Emit":            StreamData,
	"threads.go:620:call:Emit":            StreamData,
	"threads.go:629:call:Emit":            StreamData,
	"threads.go:635:call:Emit":            StreamData,
	"threads.go:642:call:Emit":            StreamData,
	"threads.go:647:call:Emit":            StreamData,
	"threads.go:669:call:Emit":            StreamData,
	"threads.go:673:call:Emit":            StreamData,
	"threads.go:676:call:Emit":            StreamData,
	"threads.go:708:call:WriteJSON":       StreamData,
	"threads.go:709:call:Emit":            StreamData,
	"threads.go:789:call:Emit":            StreamData,
	"threads.go:79:call:Emit":             StreamData,
	"threads.go:794:call:Emit":            StreamData,
	"threads.go:799:call:Emit":            StreamData,
	"threads.go:804:call:Emit":            StreamData,
	"threads.go:808:call:Emit":            StreamData,
	"threads.go:811:call:Emit":            StreamData,
	"threads.go:818:call:Emit":            StreamData,
	"threads.go:822:call:Emit":            StreamData,
	"threads.go:830:call:Emit":            StreamData,
	"threads.go:844:call:Emit":            StreamData,
	"threads.go:846:call:WriteJSON":       StreamData,
	"threads.go:847:call:Emit":            StreamData,
	"threads.go:98:call:Emit":             StreamData,
	"validate_cmd.go:14:call:Emit":        StreamData,
	"validate_cmd.go:18:call:Emit":        StreamData,
	"validate_cmd.go:23:call:Emit":        StreamData,
	"validate_cmd.go:25:call:NewEncoder":  StreamData,
	"watch_diff.go:14:call:Emit":          StreamData,
	"watch_diff.go:18:call:Emit":          StreamData,
	"watch_diff.go:22:call:Emit":          StreamData,
	"watch_diff.go:24:call:NewEncoder":    StreamData,
}

func TestOutputInventoryRejectsNegativeFixtures(t *testing.T) {
	for _, source := range []string{
		`package p; import "io"; func f(w io.Writer) { w.Write([]byte("x")) }`,
		`package p; import "io"; type Options struct { Logger io.Writer }; func f(stderr io.Writer) { _ = Options{Logger: stderr} }`,
		`package p; import ioAlias "io"; func handoff(stderr ioAlias.Writer) ioAlias.Writer { return stderr }`,
		`package p; import "fmt"; import "os"; func f() { fmt.Fprintln(os.Stdout, "raw") }`,
		`package p; import "io"; import external "example.test/external"; func f(stderr io.Writer) { external.Log(stderr) }`,
		`package p; import "io"; type E struct{}; func (E) Emit(io.Writer) {}; func f(stderr io.Writer) { E{}.Emit(stderr) }`,
		`package p; import "io"; import external "example.test/external"; func f(stderr io.Writer) { e := external.New(); e.Emit(stderr) }`,
		`package p; import "io"; type W = io.Writer; func f(stderr W) { stderr.Write([]byte("x")) }`,
		`package p; import "io"; import external "example.test/external"; func f(stderr io.Writer) { var e external.E; e.Emit(stderr) }`,
		`package p; import "io"; func outer(stderr io.Writer) { func(w io.Writer) { w.Write([]byte("x")) }(stderr) }`,
		`package p; import "io"; func outer() { func(w io.Writer) { x := w; x.Write([]byte("x")) }(nil) }`,
	} {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "output.go", source, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := outputSites(file, fset); len(got) == 0 {
			t.Fatalf("fixture escaped output inventory: %s", source)
		}
	}
}

func outputSites(file *ast.File, fset *token.FileSet) []string {
	imports := importAliases(file)
	ioNames := imports["io"]
	writerTypes := writerTypeNames(file, ioNames)
	var sites []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		sites = append(sites, outputSitesInBlock(
			fn.Body,
			writerParameters(fn, ioNames, writerTypes),
			ioNames,
			writerTypes,
			fset,
		)...)
	}
	return sites
}
func outputSitesInBlock(body *ast.BlockStmt, writers map[string]bool, ioNames, writerTypes map[string]bool, fset *token.FileSet) []string {
	propagateWriterAliases(body, writers)
	var sites []string
	ast.Inspect(body, func(node ast.Node) bool {
		if literal, ok := node.(*ast.FuncLit); ok {
			literalWriters := cloneWriterSet(writers)
			addWriterParameters(literalWriters, literal.Type.Params, ioNames, writerTypes)
			sites = append(sites, outputSitesInBlock(
				literal.Body,
				literalWriters,
				ioNames,
				writerTypes,
				fset,
			)...)
			return false
		}
		form := ""
		kind := StreamData
		switch node := node.(type) {
		case *ast.AssignStmt:
			for i, rhs := range node.Rhs {
				if i < len(node.Lhs) && writerValue(rhs, writers) {
					if _, alias := node.Lhs[i].(*ast.Ident); !alias {
						form = "assignment"
					}
				}
			}
		case *ast.CompositeLit:
			for _, elt := range node.Elts {
				if value, ok := elt.(*ast.KeyValueExpr); ok && writerValue(value.Value, writers) {
					form = "composite"
				}
			}
		case *ast.ReturnStmt:
			for _, result := range node.Results {
				if writerValue(result, writers) {
					form = "return"
				}
			}
		case *ast.CallExpr:
			if presentationKind, ok := presentationCallKind(node); ok {
				form, kind = "call:"+callName(node), presentationKind
			} else if isWriterBoundaryCall(node, writers) {
				form = "call:" + callName(node)
				if callName(node) == "Bootstrap" {
					kind = StreamError
				}
			}
		}
		if form != "" {
			position := fset.Position(node.Pos())
			sites = append(sites, filepath.Base(position.Filename)+":"+strconv.Itoa(position.Line)+":"+form+"|"+string(kind))
		}
		return true
	})
	return sites
}

func importAliases(file *ast.File) map[string]map[string]bool {
	imports := make(map[string]map[string]bool)
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		name := filepath.Base(path)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name == "_" || name == "." {
			continue
		}
		if imports[path] == nil {
			imports[path] = make(map[string]bool)
		}
		imports[path][name] = true
	}
	return imports
}
func writerParameters(fn *ast.FuncDecl, ioNames, writerTypes map[string]bool) map[string]bool {
	return writerParametersFromFields(fn.Type.Params, ioNames, writerTypes)
}

func writerParametersFromFields(params *ast.FieldList, ioNames, writerTypes map[string]bool) map[string]bool {
	writers := make(map[string]bool)
	addWriterParameters(writers, params, ioNames, writerTypes)
	return writers
}

func addWriterParameters(writers map[string]bool, params *ast.FieldList, ioNames, writerTypes map[string]bool) {
	if params == nil {
		return
	}
	for _, field := range params.List {
		if !isWriterType(field.Type, ioNames, writerTypes) {
			continue
		}
		for _, name := range field.Names {
			writers[name.Name] = true
		}
	}
}

func writerTypeNames(file *ast.File, ioNames map[string]bool) map[string]bool {
	names := make(map[string]bool)
	for changed := true; changed; {
		changed = false
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				typeSpec, ok := spec.(*ast.TypeSpec)
				if !ok || names[typeSpec.Name.Name] || !isWriterType(typeSpec.Type, ioNames, names) {
					continue
				}
				names[typeSpec.Name.Name] = true
				changed = true
			}
		}
	}
	return names
}

func cloneWriterSet(writers map[string]bool) map[string]bool {
	cloned := make(map[string]bool, len(writers))
	for name := range writers {
		cloned[name] = true
	}
	return cloned
}

func isWriterType(expr ast.Expr, ioNames, writerTypes map[string]bool) bool {
	switch expr := expr.(type) {
	case *ast.Ident:
		return writerTypes[expr.Name]
	case *ast.SelectorExpr:
		packageName, ok := expr.X.(*ast.Ident)
		return ok && expr.Sel.Name == "Writer" && ioNames[packageName.Name]
	case *ast.InterfaceType:
		if expr.Methods == nil {
			return false
		}
		for _, method := range expr.Methods.List {
			for _, name := range method.Names {
				if name.Name == "Write" {
					return true
				}
			}
		}
	}
	return false
}

func propagateWriterAliases(body *ast.BlockStmt, writers map[string]bool) {
	for changed := true; changed; {
		changed = false
		ast.Inspect(body, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.AssignStmt:
				for i, rhs := range node.Rhs {
					if i >= len(node.Lhs) || !writerValue(rhs, writers) {
						continue
					}
					if lhs, ok := node.Lhs[i].(*ast.Ident); ok && !writers[lhs.Name] {
						writers[lhs.Name] = true
						changed = true
					}
				}
			case *ast.ValueSpec:
				for i, rhs := range node.Values {
					if i >= len(node.Names) || !writerValue(rhs, writers) || writers[node.Names[i].Name] {
						continue
					}
					writers[node.Names[i].Name] = true
					changed = true
				}
			}
			return true
		})
	}
}

func writerValue(expr ast.Expr, writers map[string]bool) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && writers[ident.Name]
}

func presentationCallKind(call *ast.CallExpr) (StreamKind, bool) {
	name, ok := call.Fun.(*ast.Ident)
	if !ok {
		return "", false
	}
	switch name.Name {
	case "writeHuman":
		return StreamHuman, true
	case "writeError":
		return StreamError, true
	default:
		return "", false
	}
}

func isWriterBoundaryCall(call *ast.CallExpr, writers map[string]bool) bool {
	if selector, ok := call.Fun.(*ast.SelectorExpr); ok && writerValue(selector.X, writers) {
		return true
	}
	if directWriteMethod(call) {
		return true
	}
	for _, arg := range call.Args {
		if writerValue(arg, writers) || isOSStream(arg) {
			return isExternalCall(call)
		}
	}
	return false
}

func directWriteMethod(call *ast.CallExpr) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || (selector.Sel.Name != "Write" && selector.Sel.Name != "Flush") {
		return false
	}
	_, nested := selector.X.(*ast.SelectorExpr)
	return nested
}

func isExternalCall(call *ast.CallExpr) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false // local helpers are inspected at their terminal boundary.
	}
	switch receiver := selector.X.(type) {
	case *ast.Ident:
		// A selector method supplied a tracked writer. Whether receiver is an
		// import alias or a local external value, its method is a boundary;
		// package-local forwarding remains an Ident function call and is
		// inspected at its own terminal implementation.
		_ = receiver
		return true
	case *ast.CallExpr, *ast.CompositeLit:
		return true // e.g. agentio.NewError(...).Emit(stderr) or E{}.Emit(stderr)
	}
	return false
}

func isOSStream(expr ast.Expr) bool {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	packageName, ok := selector.X.(*ast.Ident)
	return ok && packageName.Name == "os" && (selector.Sel.Name == "Stdout" || selector.Sel.Name == "Stderr")
}

func callName(call *ast.CallExpr) string {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return fun.Name
	case *ast.SelectorExpr:
		return fun.Sel.Name
	default:
		return "writer-call"
	}
}
