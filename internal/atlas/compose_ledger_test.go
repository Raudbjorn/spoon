package atlas

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComposeFromLedgerRejectsTraversal(t *testing.T) {
	body := `{"type":"unit","unit_id":"u1","patch_preview":"patch-a\n"}` + "\n"
	_, err := ComposeFromLedger(strings.NewReader(body), t.TempDir(), []string{"../escape"})
	if err == nil {
		t.Fatal("path traversal was accepted")
	}
}

func TestComposeFromLedger(t *testing.T) {
	body := `{"type":"unit","unit_id":"u1","patch_preview":"patch-a\n"}
{"type":"unit","unit_id":"u2","patch_preview":"patch-b\n"}
`
	dir := t.TempDir()
	missing, err := ComposeFromLedger(strings.NewReader(body), dir, []string{"u1", "missing"})
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 1 || missing[0] != "missing" {
		t.Fatalf("missing %v", missing)
	}
	got, err := os.ReadFile(filepath.Join(dir, "01-u1.patch"))
	if err != nil || string(got) != "patch-a\n" {
		t.Fatalf("%v %q", err, got)
	}
}

func TestComposeFromLedgerPrefersPatchPayload(t *testing.T) {
	body := `{"type":"unit","unit_id":"u1","patch_preview":"short\n","patch_payload":"full-headered-payload\n"}` + "\n"
	dir := t.TempDir()
	missing, err := ComposeFromLedger(strings.NewReader(body), dir, []string{"u1"})
	if err != nil || len(missing) != 0 {
		t.Fatalf("missing=%v err=%v", missing, err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "01-u1.patch"))
	if err != nil || string(got) != "full-headered-payload\n" {
		t.Fatalf("%v %q", err, got)
	}
}
