package forksops

import "github.com/svnbjrn/spoon/internal/forge"

// sameComparedTip is true only when the branch selected for compare is the
// fork's listed default tip. A side branch must not reuse that compare.
func sameComparedTip(defaultTip string, sel *forge.BranchSelection) bool {
	return sel != nil && sel.TipSHA != "" && defaultTip != "" && sel.TipSHA == defaultTip
}
