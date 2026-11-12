package tui

import "github.com/svnbjrn/spoon/internal/forge"

func relatedReposEnabled(provider forge.Forge) bool {
	configured, ok := provider.(interface{ RelatedReposEnabled() bool })
	return ok && configured.RelatedReposEnabled()
}

func explicitRelatedReposEnabled(provider forge.Forge) bool {
	configured, ok := provider.(interface{ ExplicitRelatedReposEnabled() bool })
	return ok && configured.ExplicitRelatedReposEnabled()
}

func relatedDiscoveryEnabled(provider forge.Forge) bool {
	configured, ok := provider.(interface{ RelatedDiscoveryEnabled() bool })
	return ok && configured.RelatedDiscoveryEnabled()
}
