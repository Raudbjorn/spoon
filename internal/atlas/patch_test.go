package atlas

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
)

func TestMaterializeAppliesAndTruncates(t *testing.T) {
	f := forge.FileDiff{Path: "a.go", Patch: "@@ -1,2 +1,2 @@\n-a\n+b\n x\n@@ -3,1 +3,1 @@\n-c\n+d\n"}
	full := Materialize(f, 0)
	if full.Err != "" || full.Truncated || full.Lines != 4 {
		t.Fatalf("%+v", full)
	}
	if err := applyCheck(t, "a.go", "a\nx\nc\n", full.Preview); err != nil {
		t.Fatalf("%v\npatch:\n%s", err, full.Preview)
	}
	short := Materialize(f, 2)
	if !short.Truncated || short.Lines != 2 {
		t.Fatalf("%+v", short)
	}
	if err := applyCheck(t, "a.go", "a\nx\nc\n", short.Preview); err != nil {
		t.Fatalf("%v\npatch:\n%s", err, short.Preview)
	}
}

func TestNoNewlineMarkerIsKept(t *testing.T) {
	f := forge.FileDiff{Path: "a.go", Patch: "@@ -1,1 +1,1 @@\n-a\n+b\n\\ No newline at end of file\n"}
	p := Materialize(f, 0)
	if !strings.Contains(p.Preview, "\\ No newline at end of file\n") {
		t.Fatalf("%s", p.Preview)
	}
}

func TestMissingPatchIsAGap(t *testing.T) {
	p := Materialize(forge.FileDiff{Path: "a.go"}, 80)
	if p.Err == "" || p.Truncated || p.Preview != "" {
		t.Fatalf("%+v", p)
	}
}

func applyCheck(t *testing.T, name, body, patch string) error {
	t.Helper()
	dir := t.TempDir()
	cmd := func(args ...string) error {
		c := exec.Command("git", args...)
		c.Dir = dir
		var env []string
		for _, kv := range os.Environ() {
			if len(kv) >= 4 && kv[:4] == "GIT_" {
				continue
			}
			env = append(env, kv)
		}
		c.Env = append(env, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		out, err := c.CombinedOutput()
		if err != nil {
			return fmtError(args, out, err)
		}
		return nil
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		return err
	}
	if err := cmd("init"); err != nil {
		return err
	}
	if err := cmd("add", name); err != nil {
		return err
	}
	if err := cmd("-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-m", "base"); err != nil {
		return err
	}
	path := filepath.Join(dir, "p.diff")
	if err := os.WriteFile(path, []byte(patch), 0o644); err != nil {
		return err
	}
	if err := cmd("apply", "--check", "--unidiff-zero", path); err != nil {
		raw, _ := os.ReadFile(filepath.Join(dir, name))
		return fmt.Errorf("%w\nfile %q", err, raw)
	}
	return nil
}

func fmtError(args []string, out []byte, err error) error {
	return fmt.Errorf("git %v: %w: %s", args, err, out)
}
