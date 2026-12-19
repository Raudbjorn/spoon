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
// Arena adds --run/--timeout validation errors; all arena sites are structured data.
// Moving change-unit projection and render helpers to internal/app/forks shifts
// forks.go sites up; each site keeps its call form and stream kind.
var approvedOutputSites = map[string]StreamKind{
	"arena_check.go:23:call:Emit":         StreamData,
	"arena_check.go:32:call:Emit":         StreamData,
	"arena_check.go:39:call:Emit":         StreamData,
	"arena_check.go:49:call:Emit":         StreamData,
	"arena_check.go:52:call:Emit":         StreamData,
	"arena_check.go:62:call:NewEncoder":   StreamData,
	"atlas_view.go:20:call:WriteString":   StreamData,
	"atlas_view.go:24:call:WriteString":   StreamData,
	"atlas_view.go:28:call:NewEncoder":    StreamData,
	"atlas_view.go:32:call:WriteLedger":   StreamData,
	"compose_cmd.go:16:call:Emit":         StreamData,
	"compose_cmd.go:30:call:Emit":         StreamData,
	"compose_cmd.go:40:call:Emit":         StreamData,
	"compose_cmd.go:49:call:Emit":         StreamData,
	"compose_cmd.go:55:call:Emit":         StreamData,
	"compose_cmd.go:59:call:Emit":         StreamData,
	"compose_cmd.go:64:call:Emit":         StreamData,
	"compose_cmd.go:68:call:Emit":         StreamData,
	"compose_cmd.go:70:call:NewEncoder":   StreamData,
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
	"forks.go:123:call:Emit":              StreamData,
	"forks.go:154:call:Emit":              StreamData,
	"forks.go:248:call:Emit":              StreamData,
	"forks.go:254:call:Emit":              StreamData,
	"forks.go:261:call:Emit":              StreamData,
	"forks.go:266:call:Emit":              StreamData,
	"forks.go:291:call:Emit":              StreamData,
	"forks.go:294:call:Emit":              StreamData,
	"forks.go:304:call:Emit":              StreamData,
	"forks.go:317:call:Emit":              StreamData,
	"forks.go:322:call:Emit":              StreamData,
	"forks.go:333:call:Emit":              StreamData,
	"forks.go:343:call:Emit":              StreamData,
	"forks.go:348:call:Emit":              StreamData,
	"forks.go:353:call:Emit":              StreamData,
	"forks.go:358:call:Emit":              StreamData,
	"forks.go:363:call:Emit":              StreamData,
	"forks.go:368:call:Emit":              StreamData,
	"forks.go:373:call:Emit":              StreamData,
	"forks.go:378:call:Emit":              StreamData,
	"forks.go:383:call:Emit":              StreamData,
	"forks.go:390:call:Emit":              StreamData,
	"forks.go:399:call:Emit":              StreamData,
	"forks.go:404:call:Emit":              StreamData,
	"forks.go:410:call:Emit":              StreamData,
	"forks.go:419:call:Emit":              StreamData,
	"forks.go:425:call:Emit":              StreamData,
	"forks.go:433:call:Emit":              StreamData,
	"forks.go:438:call:Emit":              StreamData,
	"forks.go:443:call:Emit":              StreamData,
	"forks.go:448:call:Emit":              StreamData,
	"forks.go:454:call:Emit":              StreamData,
	"forks.go:459:call:Emit":              StreamData,
	"forks.go:464:call:Emit":              StreamData,
	"forks.go:469:call:Emit":              StreamData,
	"forks.go:474:call:Emit":              StreamData,
	"forks.go:481:call:Emit":              StreamData,
	"forks.go:486:call:Emit":              StreamData,
	"forks.go:492:call:Emit":              StreamData,
	"forks.go:498:call:Emit":              StreamData,
	"forks.go:503:call:Emit":              StreamData,
	"forks.go:508:call:Emit":              StreamData,
	"forks.go:513:call:Emit":              StreamData,
	"forks.go:518:call:Emit":              StreamData,
	"forks.go:524:call:Emit":              StreamData,
	"forks.go:554:call:Emit":              StreamData,
	"forks.go:562:call:Emit":              StreamData,
	"forks.go:567:call:Emit":              StreamData,
	"forks.go:573:call:Emit":              StreamData,
	"forks.go:582:call:Emit":              StreamData,
	"forks.go:586:call:Emit":              StreamData,
	"forks.go:591:call:Emit":              StreamData,
	"forks.go:596:call:Emit":              StreamData,
	"forks.go:601:call:Emit":              StreamData,
	"forks.go:606:call:Emit":              StreamData,
	"forks.go:611:call:Emit":              StreamData,
	"forks.go:616:call:Emit":              StreamData,
	"forks.go:621:call:Emit":              StreamData,
	"forks.go:628:call:Emit":              StreamData,
	"forks.go:631:call:Emit":              StreamData,
	"forks.go:634:call:Emit":              StreamData,
	"forks.go:643:call:Emit":              StreamData,
	"forks.go:646:call:Emit":              StreamData,
	"forks.go:652:call:Emit":              StreamData,
	"forks.go:656:call:Emit":              StreamData,
	"forks.go:661:call:Emit":              StreamData,
	"forks.go:666:call:Emit":              StreamData,
	"forks.go:679:call:Emit":              StreamData,
	"forks.go:684:call:Emit":              StreamData,
	"forks.go:687:call:Emit":              StreamData,
	"forks.go:705:call:Emit":              StreamData,
	"forks.go:710:call:Emit":              StreamData,
	"forks.go:713:call:Emit":              StreamData,
	"forks.go:716:call:Emit":              StreamData,
	"forks.go:719:call:Emit":              StreamData,
	"forks.go:722:call:Emit":              StreamData,
	"forks.go:726:call:Emit":              StreamData,
	"forks.go:729:call:Emit":              StreamData,
	"forks.go:732:call:Emit":              StreamData,
	"forks.go:743:call:Emit":              StreamData,
	"forks.go:750:call:Emit":              StreamData,
	"forks.go:795:call:WriteNDJSON":       StreamData,
	"forks.go:862:call:NewTextHandler":    StreamData,
	"forks.go:877:call:WriteNDJSON":       StreamData,
	"forks.go:887:call:Emit":              StreamData,
	"forks.go:925:call:Emit":              StreamData,
	"forks.go:950:call:Emit":              StreamData,
	"forks.go:960:call:Emit":              StreamData,
	"forks.go:972:call:WriteNDJSON":       StreamData,
	"forks.go:999:call:Emit":              StreamData,
	"forks.go:1002:call:Emit":             StreamData,
	"forks.go:1012:call:Emit":             StreamData,
	"forks.go:1026:call:Emit":             StreamData,
	"forks.go:1059:call:Emit":             StreamData,
	"forks.go:1072:call:Emit":             StreamData,
	"forks.go:1098:call:Emit":             StreamData,
	"forks.go:1131:call:add":              StreamData,
	"forks.go:1136:call:Emit":             StreamData,
	"forks.go:1145:call:Emit":             StreamData,
	"forks.go:1150:call:Emit":             StreamData,
	"forks.go:1152:call:finish":           StreamData,
	"forks.go:1153:call:Emit":             StreamData,
	"forks.go:1157:call:WriteNDJSON":      StreamData,
	"forks.go:1348:call:WriteNDJSON":      StreamData,
	"forks.go:1376:call:WriteNDJSON":      StreamData,
	"forks.go:1399:call:WriteNDJSON":      StreamData,
	"forks.go:1415:call:WriteNDJSON":      StreamData,
	"forks.go:1432:call:WriteNDJSON":      StreamData,
	"forks.go:1496:call:WriteNDJSON":      StreamData,
	"forks.go:1504:call:WriteNDJSON":      StreamData,
	"forks.go:1815:call:Emit":             StreamData,
	"forks.go:1834:call:WriteNDJSON":      StreamData,
	"forks.go:1858:call:Emit":             StreamData,
	"forks.go:1862:call:Emit":             StreamData,
	"forks.go:1953:call:WriteNDJSON":      StreamData,
	"forks.go:1996:call:WriteNDJSON":      StreamData,
	"forks.go:2007:call:WriteNDJSON":      StreamData,
	"forks.go:2037:call:WriteNDJSON":      StreamData,
	"forks.go:2069:call:WriteNDJSON":      StreamData,
	"forks.go:2089:call:WriteNDJSON":      StreamData,
	"forks.go:2106:call:WriteNDJSON":      StreamData,
	"forks.go:2165:call:Emit":             StreamData,
	"forks.go:2179:call:WriteNDJSON":      StreamData,
	"forks.go:2224:call:Emit":             StreamData,
	"forks.go:2233:call:Emit":             StreamData,
	"forks.go:2237:call:WriteNDJSON":      StreamData,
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
	"port_cmd.go:15:call:Emit":            StreamData,
	"port_cmd.go:23:call:Emit":            StreamData,
	"port_cmd.go:31:call:Emit":            StreamData,
	"port_cmd.go:38:call:Emit":            StreamData,
	"port_cmd.go:44:call:Emit":            StreamData,
	"port_cmd.go:48:call:Emit":            StreamData,
	"port_cmd.go:53:call:Emit":            StreamData,
	"port_cmd.go:56:call:NewEncoder":      StreamData,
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
	"serve_mcp_cmd.go:18:call:Emit":       StreamData,
	"serve_mcp_cmd.go:22:call:Emit":       StreamData,
	"serve_mcp_cmd.go:29:call:NewEncoder": StreamData,
	"serve_mcp_cmd.go:43:call:Emit":       StreamData,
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
