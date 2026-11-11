package tui

import "github.com/svnbjrn/spoon/internal/forge"

func relatedReposEnabled(provider forge.Forge) bool {
	configured, ok := provider.(interface{ RelatedReposEnabled() bool })
	return ok && configured.RelatedReposEnabled()
}
