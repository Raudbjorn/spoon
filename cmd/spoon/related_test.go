package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSpoonRelatedFlagsRejectBeforeAcquisition(t *testing.T) {
	if os.Getenv("SPOON_RELATED_FLAG_HELPER") == "1" {
		for i, arg := range os.Args {
			if arg == "--" {
				os.Args = append([]string{"spoon"}, os.Args[i+1:]...)
				main()
				return
			}
		}
		t.Fatal("missing helper argument separator")
	}
	for _, args := range [][]string{
		{"up/repo", "--related-repo"},
		{"up/repo", "--related-repo", "../bad"},
		{"topic:go", "--related-repo", "other/copy"},
		{"gitlab.com/up/repo", "--related-repo", "other/copy"},
		{"up/repo", "second/repo", "--related-repo", "other/copy"},
		{"--related-repo", "other/copy"},
	} {
		root := t.TempDir()
		commandArgs := append([]string{"-test.run=^TestSpoonRelatedFlagsRejectBeforeAcquisition$", "--"}, args...)
		cmd := exec.Command(os.Args[0], commandArgs...)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + root, "XDG_CONFIG_HOME=" + filepath.Join(root, "config"), "XDG_CACHE_HOME=" + filepath.Join(root, "cache"), "SPOON_NO_CONFIG=1", "SPOON_RELATED_FLAG_HELPER=1"}
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "Error:") || strings.Contains(string(out), "Unknown flag") {
			t.Fatalf("args=%v err=%v output=%s", args, err, out)
		}
	}
}
