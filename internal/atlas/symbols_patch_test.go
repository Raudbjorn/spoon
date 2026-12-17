package atlas

import "testing"

func TestAddedPythonNames(t *testing.T) {
	patch := "diff --git a/a.py b/a.py\n--- a/a.py\n+++ b/a.py\n@@ -0,0 +1,2 @@\n+def turbo(x):\n+    return x\n"
	got := addedPythonNames(patch)
	if len(got) != 1 || got[0] != "turbo" {
		t.Fatalf("%v", got)
	}
}
