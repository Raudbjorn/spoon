package atlas

import "testing"

func TestMarkUpstreamTagsOnlyMatchingPatchID(t *testing.T) {
	patch := "diff --git a/a.go b/a.go\nindex 1111111..2222222 100644\n--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-func Dial() {}\n+func Dial() { return }\n"
	id, err := PatchID(t.Context(), patch)
	if err != nil || id == "" {
		t.Fatal(err, id)
	}
	units := []ChangeUnit{{UnitID: "up", PatchPreview: patch}, {UnitID: "novel", PatchPreview: "not a patch"}}
	if err := MarkUpstream(t.Context(), units, map[string]bool{id: true}); err != nil {
		t.Fatal(err)
	}
	if units[0].Classification != "upstream_sync" {
		t.Fatalf("upstream unit: %+v", units[0])
	}
	if units[1].Classification == "upstream_sync" {
		t.Fatalf("novel unit was tagged: %+v", units[1])
	}
}
