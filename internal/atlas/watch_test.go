package atlas

import "testing"

func TestChangedHeads(t *testing.T) {
	prev := map[string]string{"a/x": "1", "b/y": "2"}
	next := map[string]string{"a/x": "1", "b/y": "9", "c/z": "3"}
	got := ChangedHeads(prev, next)
	if len(got) != 2 || got[0] != "b/y" || got[1] != "c/z" {
		t.Fatalf("%v", got)
	}
}
