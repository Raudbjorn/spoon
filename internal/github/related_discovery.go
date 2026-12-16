package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
)

const (
	relatedDiscoverySearchBudget       = time.Minute
	relatedDiscoveryVerificationBudget = time.Minute
	relatedDiscoveryMaxQueries         = 4
	relatedDiscoveryMaxPages           = 2
	relatedDiscoveryPageSize           = 100
	relatedDiscoveryMaxCandidates      = 20
	relatedDiscoveryMaxResponseBytes   = 4 << 20
)

type relatedCommitSearch struct {
	Total      *int  `json:"total_count"`
	Incomplete *bool `json:"incomplete_results"`
	Items      []struct {
		SHA        string          `json:"sha"`
		Repository relatedMetadata `json:"repository"`
	} `json:"items"`
}

func markDiscoveryPartial(report *forge.RelatedDiscoveryReport, reason string, truncated bool) {
	report.Status = "partial"
	report.Truncated = report.Truncated || truncated
	for _, existing := range report.Reasons {
		if existing == reason {
			return
		}
	}
	report.Reasons = append(report.Reasons, reason)
}

// discoverRelated finds candidates only. Every returned name still needs fresh
// metadata and reachable shared-ancestor verification before admission.
func (p *GHProvider) discoverRelated(ctx context.Context, upstream string, root relatedMetadata, rootErr error, manual []string, nativeNames map[string]bool, nativeIDs map[int64]bool) (names []string, report *forge.RelatedDiscoveryReport) {
	report = &forge.RelatedDiscoveryReport{Enabled: true, Scope: "github_default_branch_index", Status: "searched"}
	defer func() {
		sort.Strings(names)
		report.Candidates = len(names)
	}()
	if rootErr != nil {
		reason := "upstream_metadata_unavailable"
		switch {
		case errors.Is(rootErr, forge.ErrRateReserve):
			reason = "rate_reserve"
		case errors.Is(rootErr, context.Canceled):
			reason = "canceled"
		case errors.Is(rootErr, context.DeadlineExceeded):
			reason = "time_limit"
		}
		report.Status, report.Reasons = "unavailable", []string{reason}
		return
	}
	if root.Private == nil || *root.Private {
		report.Status, report.Reasons = "unsupported", []string{"public_upstream_required"}
		return
	}
	if root.DefaultBranch == "" {
		report.Status, report.Reasons = "unavailable", []string{"upstream_default_branch_missing"}
		return
	}
	ctx, cancel := context.WithTimeout(ctx, relatedDiscoverySearchBudget)
	defer cancel()
	ctx = withRequestReserve(ctx, relatedAPIReserve)
	p.mu.RLock()
	seedFn := p.relatedSeeds
	p.mu.RUnlock()
	if seedFn == nil {
		seedFn = inspectRelatedSeeds
	}
	if ctx.Err() != nil {
		markDiscoveryPartial(report, "search_time_limit_or_canceled", true)
		return
	}
	gitCtx, release, err := p.beginRelatedGit(ctx)
	if err != nil {
		markDiscoveryPartial(report, "search_time_limit_or_canceled", true)
		return
	}
	seeds := func() relatedSeedResult {
		defer release()
		return seedFn(gitCtx, relatedGitRequest{Upstream: upstream, UpstreamDefault: root.DefaultBranch, Budget: relatedSeedBudget})
	}()
	if seeds.Incomplete {
		report.Incomplete = true
		markDiscoveryPartial(report, "seed_history_incomplete", false)
		if seeds.Reason != "" {
			markDiscoveryPartial(report, seeds.Reason, false)
		}
	}
	if len(seeds.SHAs) == 0 {
		report.Status = "unavailable"
		report.Reasons = append(report.Reasons, "no_ancestor_seeds")
		return
	}
	seenNames, seenIDs := make(map[string]bool), make(map[int64]bool)
	for name := range nativeNames {
		seenNames[strings.ToLower(name)] = true
	}
	for id := range nativeIDs {
		seenIDs[id] = true
	}
	for _, name := range manual {
		seenNames[name] = true
	}
	seenSeeds := make(map[string]bool)
	for _, sha := range seeds.SHAs {
		sha = strings.ToLower(sha)
		if seenSeeds[sha] {
			continue
		}
		if !validRelatedSHA(sha) {
			markDiscoveryPartial(report, "invalid_ancestor_seed", false)
			continue
		}
		seenSeeds[sha] = true
		if report.Queries >= relatedDiscoveryMaxQueries {
			markDiscoveryPartial(report, "query_limit", true)
			break
		}
		for page := 1; page <= relatedDiscoveryMaxPages; page++ {
			if ctx.Err() != nil {
				markDiscoveryPartial(report, "search_time_limit_or_canceled", true)
				return
			}
			if p.Headroom() < relatedAPIReserve {
				markDiscoveryPartial(report, "rate_reserve", true)
				return
			}
			if page == 1 {
				report.Queries++
			}
			report.Pages++
			matches, next, err := p.searchRelatedCommits(ctx, sha, page)
			if err != nil {
				reason := "search_unavailable"
				if errors.Is(err, forge.ErrRateReserve) {
					reason = "rate_reserve"
				} else if ctx.Err() != nil {
					reason = "search_time_limit_or_canceled"
				}
				markDiscoveryPartial(report, reason, true)
				return
			}
			report.RawMatches += len(matches.Items)
			if *matches.Incomplete {
				report.Incomplete = true
				markDiscoveryPartial(report, "search_index_incomplete", false)
			}
			sort.Slice(matches.Items, func(i, j int) bool {
				return strings.ToLower(matches.Items[i].Repository.FullName) < strings.ToLower(matches.Items[j].Repository.FullName)
			})
			for _, item := range matches.Items {
				meta := item.Repository
				name := strings.ToLower(meta.FullName)
				if seenNames[name] || seenIDs[meta.ID] {
					continue
				}
				if item.SHA != sha {
					markDiscoveryPartial(report, "search_hash_mismatch", false)
					continue
				}
				if meta.Private == nil || meta.IsFork == nil || meta.ID == 0 || !validRelatedFullName(name) {
					markDiscoveryPartial(report, "search_repository_metadata_missing", false)
					continue
				}
				if *meta.Private || *meta.IsFork {
					continue
				}
				if len(names) == relatedDiscoveryMaxCandidates {
					markDiscoveryPartial(report, "candidate_limit", true)
					return
				}
				seenNames[name], seenIDs[meta.ID] = true, true
				names = append(names, name)
			}
			if !next {
				break
			}
			if page == relatedDiscoveryMaxPages {
				markDiscoveryPartial(report, "page_limit", true)
			}
		}
	}
	return
}

func (p *GHProvider) searchRelatedCommits(ctx context.Context, sha string, page int) (relatedCommitSearch, bool, error) {
	query := url.Values{"q": {"hash:" + sha + " is:public"}, "per_page": {strconv.Itoa(relatedDiscoveryPageSize)}, "page": {strconv.Itoa(page)}}
	resp, err := p.client.GetRaw(ctx, "search/commits?"+query.Encode())
	if err != nil {
		return relatedCommitSearch{}, false, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, relatedDiscoveryMaxResponseBytes+1))
	if err != nil {
		return relatedCommitSearch{}, false, err
	}
	if len(body) > relatedDiscoveryMaxResponseBytes {
		return relatedCommitSearch{}, false, fmt.Errorf("commit search response exceeds size limit")
	}
	var result relatedCommitSearch
	if err := json.Unmarshal(body, &result); err != nil {
		return result, false, err
	}
	if result.Total == nil || result.Incomplete == nil || *result.Total < 0 || len(result.Items) > relatedDiscoveryPageSize {
		return result, false, fmt.Errorf("invalid commit search response")
	}
	// Rebuild the bounded next request locally; never follow a response URL with
	// the client's credentials. Total also covers servers omitting Link.
	next := nextPageURL(resp.Header.Get("Link")) != "" || *result.Total > page*relatedDiscoveryPageSize
	return result, next, nil
}
