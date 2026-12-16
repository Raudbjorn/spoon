package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTopicIDFBeforeAcquisition(t *testing.T) {
	if os.Getenv("SPOON_TEST_TOPIC_IDF") == "1" {
		for i, arg := range os.Args {
			if arg == "--" {
				os.Args = append([]string{"spoon"}, os.Args[i+1:]...)
				main()
				return
			}
		}
		t.Fatal("missing helper argument separator")
	}
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	for _, tc := range []struct {
		args   []string
		source string
	}{
		{nil, "SPOON_TOPIC_IDF"},
		{[]string{"--topic-idf"}, "--topic-idf"},
		{[]string{"--topic-idf", missing}, "--topic-idf"},
	} {
		// A malformed repository also prevents acquisition if override validation regresses.
		args := append([]string{"-test.run=^TestTopicIDFBeforeAcquisition$", "--", "invalid/repo/extra"}, tc.args...)
		cmd := exec.CommandContext(t.Context(), os.Args[0], args...)
		cmd.Env = []string{"HOME=" + dir, "XDG_CONFIG_HOME=" + dir, "SPOON_NO_CONFIG=1", "SPOON_TEST_TOPIC_IDF=1", "SPOON_TOPIC_IDF=" + missing}
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "Error: "+tc.source) {
			t.Fatalf("args=%v err=%v output=%s", tc.args, err, out)
		}
	}
}
