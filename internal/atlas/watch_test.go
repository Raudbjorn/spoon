package atlas

import "testing"

func TestDiffWatch(t *testing.T) {
	prev := map[string]string{"o/a": "aaa", "o/b": "bbb"}
	next := map[string]string{"o/a": "ccc", "o/c": "ddd"}
	got := DiffWatch(prev, next)
	if len(got.Moved) != 1 || got.Moved[0] != "o/a" {
		t.Fatalf("moved %+v", got.Moved)
	}
	if len(got.Added) != 1 || got.Added[0] != "o/c" {
		t.Fatalf("added %+v", got.Added)
	}
	if len(got.Gone) != 1 || got.Gone[0] != "o/b" {
		t.Fatalf("gone %+v", got.Gone)
	}
}
