package github

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
)

const relatedWorkBudget = 5 * time.Minute
const maxRelatedRepos = 20
const relatedAPIReserve = 0.10

var relatedRepoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_.-]{1,100}$`)

// ParseRelatedRepos validates explicit names before any network or store access.
func ParseRelatedRepos(values []string) ([]string, error) {
	var result []string
	seen := map[string]bool{}
	for _, value := range values {
		if !relatedRepoPattern.MatchString(value) {
			return nil, fmt.Errorf("--related-repo requires OWNER/REPO: %q", value)
		}
		name := strings.ToLower(value)
		repo := strings.SplitN(name, "/", 2)[1]
		if repo == "." || repo == ".." {
			return nil, fmt.Errorf("invalid related repository: %q", value)
		}
		if !seen[name] {
			result = append(result, name)
			seen[name] = true
		}
	}
	if len(result) > maxRelatedRepos {
		return nil, fmt.Errorf("at most %d distinct --related-repo values are supported", maxRelatedRepos)
	}
	return result, nil
}

// ValidateRelatedTarget prevents broadcasting explicit candidates across topic runs.
func ValidateRelatedTarget(repo, forgeFlag, forgeHost string) error {
	if repo == "" || strings.HasPrefix(repo, "topic:") {
		return fmt.Errorf("--related-repo requires one explicit GitHub upstream")
	}
	if forgeFlag != "" && forgeFlag != "github" {
		return fmt.Errorf("--related-repo supports public github.com repositories only")
	}
	parsed, err := forge.Parse(forge.Config{RepoURL: repo, ForgeHost: forgeHost})
	if err != nil {
		return err
	}
	if parsed.Provider != forge.ProviderGitHub || !strings.EqualFold(parsed.Host, "github.com") {
		return fmt.Errorf("--related-repo supports public github.com repositories only")
	}
	return nil
}

// ConfigureRelatedRepos configures a single invocation; callers must call it before listing.
func (p *GHProvider) ConfigureRelatedRepos(values []string) error {
	names, err := ParseRelatedRepos(values)
	if err != nil {
		return err
	}
	if len(names) > 0 && p.status.Host != "" && !strings.EqualFold(p.status.Host, "github.com") {
		return fmt.Errorf("--related-repo supports github.com only")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.related = names
	p.relatedRemaining = make(map[string]time.Duration)
	p.relatedEvidence = make(map[string]*forge.RelationshipEvidence)
	if p.relatedGate == nil {
		p.relatedGate = make(chan struct{}, 1)
	}
	return nil
}

func (p *GHProvider) RelatedReposEnabled() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.related) > 0 || p.relatedDiscovery
}

// ExplicitRelatedReposEnabled distinguishes pinned user inputs from discovery.
func (p *GHProvider) ExplicitRelatedReposEnabled() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.related) > 0
}

func (p *GHProvider) ConfigureRelatedDiscovery(enabled bool) error {
	if enabled && p.status.Host != "" && !strings.EqualFold(p.status.Host, "github.com") {
		return fmt.Errorf("shared-ancestry discovery supports github.com only")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.relatedDiscovery = enabled
	return nil
}

func (p *GHProvider) RelatedDiscoveryEnabled() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.relatedDiscovery
}

// CloseRelatedGit stops active Git helpers and waits for scratch cleanup.
// Bubble Tea and early CLI output failures can leave command goroutines running.
func (p *GHProvider) CloseRelatedGit() {
	p.mu.Lock()
	p.relatedClosed = true
	if p.relatedCancel != nil {
		p.relatedCancel()
	}
	p.mu.Unlock()
	p.relatedGate <- struct{}{}
	<-p.relatedGate
}

func (p *GHProvider) beginRelatedGit(ctx context.Context) (context.Context, func(), error) {
	select {
	case p.relatedGate <- struct{}{}:
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.relatedClosed || ctx.Err() != nil {
		<-p.relatedGate
		return nil, nil, context.Canceled
	}
	ctx, cancel := context.WithCancel(ctx)
	p.relatedCancel = cancel
	return ctx, func() {
		cancel()
		p.mu.Lock()
		p.relatedCancel = nil
		p.mu.Unlock()
		<-p.relatedGate
	}, nil
}

func (p *GHProvider) inspectRelatedRepo(ctx context.Context, req relatedGitRequest) relatedGitResult {
	ctx, release, err := p.beginRelatedGit(ctx)
	if err != nil {
		return relatedGitResult{Status: "unverified", Reason: err.Error()}
	}
	defer release()
	p.mu.RLock()
	remaining, ok := p.relatedRemaining[req.Candidate]
	automatic := p.relatedAutomatic[req.Candidate]
	automaticRemaining := p.relatedAutomaticRemaining
	inspect := p.relatedInspect
	p.mu.RUnlock()
	if !ok {
		remaining = relatedWorkBudget
	}
	if remaining <= 0 {
		return relatedGitResult{Status: "unverified", Reason: "related repository Git budget exhausted"}
	}
	req.Budget = remaining
	if automatic {
		if automaticRemaining <= 0 {
			return relatedGitResult{Status: "unverified", Reason: "automatic discovery Git budget exhausted"}
		}
		req.Budget = min(req.Budget, automaticRemaining)
	}
	if inspect == nil {
		inspect = inspectRelated
	}
	result := inspect(ctx, req)
	p.mu.Lock()
	p.relatedRemaining[req.Candidate] = remaining - result.Elapsed
	if automatic {
		p.relatedAutomaticRemaining -= result.Elapsed
	}
	p.mu.Unlock()
	return result
}

type relatedMetadata struct {
	ForkInfo
	Private *bool `json:"private"`
	IsFork  *bool `json:"fork"`
}

func (p *GHProvider) emitRelated(ctx context.Context, owner, repo string, native []ForkInfo, report *forge.AcquisitionReport, out chan<- forge.ForkMsg) *forge.AcquisitionReport {
	p.mu.Lock()
	names := append([]string(nil), p.related...)
	discover := p.relatedDiscovery
	p.relatedEvidence = make(map[string]*forge.RelationshipEvidence)
	p.relatedRemaining = make(map[string]time.Duration)
	p.relatedAutomatic = make(map[string]bool)
	p.relatedAutomaticRemaining = relatedDiscoveryVerificationBudget
	baseline := p.sourceOwner + "/" + p.sourceRepo
	baselineBranch := p.sourceDefaultBranch
	p.mu.Unlock()
	if len(names) == 0 && !discover {
		return report
	}
	if report == nil {
		report = &forge.AcquisitionReport{}
	}
	upstream := strings.ToLower(owner + "/" + repo)
	requestedUpstream := upstream
	nativeNames := map[string]bool{upstream: true}
	nativeIDs := map[int64]bool{}
	for _, f := range native {
		nativeNames[strings.ToLower(f.FullName)] = true
		if f.ID != 0 {
			nativeIDs[f.ID] = true
		}
	}
	ctx = withRequestReserve(ctx, relatedAPIReserve)
	var root relatedMetadata
	var rootErr error
	if p.Headroom() < relatedAPIReserve {
		rootErr = forge.ErrRateReserve
	} else {
		rootErr = p.client.Get(ctx, "repos/"+upstream, &root)
	}
	p.mu.Lock()
	p.relatedUpstreamDefault = root.DefaultBranch
	p.mu.Unlock()
	if baseline == "/" {
		baseline, baselineBranch = upstream, root.DefaultBranch
	}
	if root.ID != 0 {
		nativeIDs[root.ID] = true
	}
	if root.FullName != "" {
		nativeNames[strings.ToLower(root.FullName)] = true
		if validRelatedFullName(root.FullName) {
			upstream = strings.ToLower(root.FullName)
			if strings.EqualFold(baseline, requestedUpstream) {
				baseline = upstream
			}
		}
	}
	p.mu.Lock()
	p.relatedUpstreamRequested = requestedUpstream
	p.mu.Unlock()
	manualCount := len(names)
	manualIdentities := make(map[string]bool, manualCount)
	for _, name := range names {
		manualIdentities[name] = true
	}
	if discover {
		additional, discovery := p.discoverRelated(ctx, upstream, root, rootErr, names, nativeNames, nativeIDs)
		report.RelatedDiscovery = discovery
		names = append(names, additional...)
	}
	var automaticCtx context.Context
	for i, name := range names {
		candidateCtx := ctx
		automaticBudgetExhausted := false
		if i >= manualCount {
			if automaticCtx == nil {
				var cancel context.CancelFunc
				automaticCtx, cancel = context.WithTimeout(ctx, relatedDiscoveryVerificationBudget)
				defer cancel()
			}
			candidateCtx = automaticCtx
			p.mu.RLock()
			automaticBudgetExhausted = p.relatedAutomaticRemaining <= 0
			p.mu.RUnlock()
			if candidateCtx.Err() != nil {
				report.RelatedDiscovery.VerificationSkipped++
				markDiscoveryPartial(report.RelatedDiscovery, "verification_time_limit", true)
			} else if automaticBudgetExhausted {
				report.RelatedDiscovery.VerificationSkipped++
				markDiscoveryPartial(report.RelatedDiscovery, "verification_git_budget", true)
			}
		}
		outcome := forge.RelatedRepoOutcome{Repository: name, ObservedAt: time.Now().UTC()}
		switch {
		case candidateCtx.Err() != nil:
			outcome.Status, outcome.Reason = "unverified", candidateCtx.Err().Error()
		case automaticBudgetExhausted:
			outcome.Status, outcome.Reason = "unverified", "automatic discovery Git budget exhausted"
		case nativeNames[name]:
			outcome.Status, outcome.Reason = "duplicate", "already present in the native inventory or is the upstream"
		case rootErr != nil:
			outcome.Status, outcome.Reason = "unverified", "upstream metadata unavailable: "+rootErr.Error()
		case p.Headroom() < relatedAPIReserve:
			outcome.Status, outcome.Reason = "unverified", "rate-limit reserve reached"
		case root.Private == nil || *root.Private:
			outcome.Status, outcome.Reason = "unsupported", "shared-ancestry verification requires a public upstream"
		default:
			var meta relatedMetadata
			if err := p.client.Get(candidateCtx, "repos/"+name, &meta); err != nil {
				outcome.Status, outcome.Reason = "unverified", "candidate metadata unavailable: "+err.Error()
			} else if meta.Private == nil || *meta.Private {
				outcome.Status, outcome.Reason = "unsupported", "only public candidates are supported"
			} else if nativeIDs[meta.ID] || nativeNames[strings.ToLower(meta.FullName)] {
				outcome.Status, outcome.Reason = "duplicate", "repository identity already present"
			} else if meta.IsFork == nil {
				outcome.Status, outcome.Reason = "unverified", "candidate fork metadata is missing"
			} else if *meta.IsFork {
				outcome.Status, outcome.Reason = "unsupported", "repository is marked as a native fork"
			} else if canonical, err := ParseRelatedRepos([]string{meta.FullName}); err != nil || meta.ID == 0 || meta.DefaultBranch == "" {
				outcome.Status, outcome.Reason = "unverified", "candidate metadata is incomplete"
			} else {
				candidate := canonical[0]
				outcome.Repository = candidate
				if i < manualCount {
					manualIdentities[candidate] = true
				} else if !manualIdentities[candidate] {
					p.mu.Lock()
					p.relatedAutomatic[candidate] = true
					p.mu.Unlock()
				}
				result := p.inspectRelatedRepo(candidateCtx, relatedGitRequest{Upstream: upstream, UpstreamDefault: root.DefaultBranch, Candidate: candidate, Baseline: baseline, BaselineBranch: baselineBranch, CandidateDefault: meta.DefaultBranch})
				outcome.Status, outcome.Reason = result.Status, result.Reason
				if !result.ObservedAt.IsZero() {
					outcome.ObservedAt = result.ObservedAt
				}
				if result.Evidence != nil && result.Status == "verified" {
					parts := strings.SplitN(meta.FullName, "/", 2)
					meta.Owner.Login, meta.Name = parts[0], parts[1]
					t1 := forkInfoToT1(meta.ForkInfo, nil, "", "")
					t1.Relationship = result.Evidence
					p.mu.Lock()
					p.relatedEvidence[candidate] = result.Evidence
					p.mu.Unlock()
					nativeIDs[meta.ID] = true
					nativeNames[candidate] = true
					select {
					case out <- forge.ForkMsg{Fork: t1}:
					case <-ctx.Done():
						return report
					}
				}
			}
		}
		if i >= manualCount && candidateCtx.Err() != nil {
			markDiscoveryPartial(report.RelatedDiscovery, "verification_time_limit", true)
		}
		if i >= manualCount && outcome.Status == "unverified" {
			markDiscoveryPartial(report.RelatedDiscovery, "candidate_verification_incomplete", false)
		}
		report.Related = append(report.Related, outcome)
	}
	return report
}

func (p *GHProvider) compareRelated(ctx context.Context, fork forge.T1Data) (forge.T2Data, error) {
	p.mu.RLock()
	baseline, branch := p.sourceOwner+"/"+p.sourceRepo, p.sourceDefaultBranch
	evidence := p.relatedEvidence[strings.ToLower(fork.ID)]
	upstreamDefault := p.relatedUpstreamDefault
	if evidence != nil && strings.EqualFold(baseline, p.relatedUpstreamRequested) {
		baseline = evidence.UpstreamRepo
	}
	p.mu.RUnlock()
	unavailable := func(reason string) (forge.T2Data, error) {
		return forge.T2Data{UnavailableReason: reason, CompareSource: "local_git", BaselineRepo: baseline, BaselineBranch: branch}, nil
	}
	if baseline == "/" {
		return unavailable("upstream comparison baseline unavailable")
	}
	if evidence == nil || fork.Relationship == nil || *evidence != *fork.Relationship {
		return unavailable("related repository requires current-run ancestry verification")
	}
	result := p.inspectRelatedRepo(ctx, relatedGitRequest{Upstream: evidence.UpstreamRepo, UpstreamDefault: upstreamDefault, Candidate: evidence.CandidateRepo, Baseline: baseline, BaselineBranch: branch, CandidateDefault: fork.DefaultBranch, Compare: true, Expected: evidence})
	if result.T2 != nil {
		result.T2.RelationshipInvalidated = result.Invalidated
		result.T2.RelationshipCheckedAt = result.ObservedAt
		return *result.T2, nil
	}
	reason := result.Reason
	if reason == "" {
		reason = "related comparison unavailable"
	}
	t2, err := unavailable(reason)
	t2.RelationshipInvalidated = result.Invalidated
	t2.RelationshipCheckedAt = result.ObservedAt
	return t2, err
}
