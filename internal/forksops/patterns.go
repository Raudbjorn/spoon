package forksops

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/pattern"
	"github.com/svnbjrn/spoon/internal/repo"
)

// Only the directory cache supports file-path lookup. Its key omits host
// and network root, so skip custom hosts and mid-network seeds.
func patternCentrality(ctx context.Context, provider forge.Forge, parent forge.ParentData, owner, name string, opts ClusterOptions) *repo.DirectoryCentrality {
	auth, err := provider.Auth(ctx)
	if err != nil || auth.Provider != forge.ProviderGitHub || opts.CentralityBackend == "mdg" ||
		(auth.Host != "" && auth.Host != forge.DefaultHost(auth.Provider)) ||
		(parent.SourceFullPath != "" && !strings.EqualFold(parent.SourceFullPath, owner+"/"+name)) {
		return nil
	}
	if c, ok := repo.LoadCache("github", owner, name); ok && c.Provider == "github" && c.Owner == owner && c.Repo == name {
		return &c
	}
	return nil
}

// Profiles depend on the run clock and available files, even on cluster cache hits.
func addPatternProfiles(ctx context.Context, results []Result, now time.Time, centrality *repo.DirectoryCentrality, opts ClusterOptions) {
	const batchSize = 128 // bound the extra digest and vector memory on large networks
	for batch := range slices.Chunk(results, batchSize) {
		var profiles []*pattern.Profile
		var digests []string
		for i := range batch {
			if ctx.Err() != nil {
				return
			}
			r := &batch[i]
			if r.Err != nil {
				continue
			}
			t2 := r.T2
			if r.T2FilesUnfetched {
				t2 = nil
			}
			p := pattern.Analyze(pattern.Inputs{T2: t2, Now: now, Centrality: centrality})
			r.Pattern = p
			if t2 == nil || !t2.Performed {
				continue
			}
			digest, gap := pattern.BuildDigest(t2)
			if gap != "" {
				p.Unavailable = append(p.Unavailable, gap)
			}
			if digest == "" {
				p.Unavailable = append(p.Unavailable, "empty change digest (force-pair classification unavailable)")
				continue
			}
			profiles = append(profiles, p)
			digests = append(digests, digest)
		}
		if opts.Categorize && opts.Embedder != nil && len(digests) > 0 {
			pairs, err := pattern.EmbedForcePairs(ctx, opts.Embedder, digests)
			if ctx.Err() != nil {
				return
			}
			if err == nil {
				for i, p := range profiles {
					p.ForcePairMethod, p.ForcePairs = pattern.MethodEmbedding, pairs[i]
				}
				continue
			}
			for _, p := range profiles {
				p.Unavailable = append(p.Unavailable, "force-pair embedding failed (using keywords)")
			}
		}
		for i, p := range profiles {
			p.ForcePairMethod, p.ForcePairs = pattern.MethodKeyword, pattern.KeywordForcePairs(digests[i])
		}
	}
}
