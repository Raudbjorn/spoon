package forksops

import (
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
)

func TestSameComparedTip(t *testing.T) {
	sel := &forge.BranchSelection{TipSHA: "abc", Branch: "main"}
	if !sameComparedTip("abc", sel) {
		t.Fatal("same tip should share")
	}
	side := &forge.BranchSelection{TipSHA: "def", Branch: "feature", IsSide: true}
	if sameComparedTip("abc", side) {
		t.Fatal("side tip must not share")
	}
	if sameComparedTip("", sel) || sameComparedTip("abc", nil) {
		t.Fatal("missing tip must not share")
	}
}
