package webdiff

import "github.com/svnbjrn/spoon/internal/unidiff"

// ValidatePatch checks every declared hunk, including its context and unchanged
// gaps. Call it only after joining all pages, as page boundaries may split hunks.
func ValidatePatch(patch string) error {
	return unidiff.ValidatePatch(patch)
}
