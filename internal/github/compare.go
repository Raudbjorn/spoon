package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	ghAPI "github.com/cli/go-gh/v2/pkg/api"
)

// FetchCompare fetches the comparison between a parent branch and a fork branch.
// Returns an empty result (not error) if the compare 404s (e.g., deleted fork).
func (c *Client) FetchCompare(ctx context.Context, parentOwner, parentRepo, parentBranch, forkOwner, forkBranch string) (CompareResult, error) {
	path := fmt.Sprintf("repos/%s/%s/compare/%s...%s:%s",
		escapeComparePathSegment(parentOwner), escapeComparePathSegment(parentRepo),
		escapeComparePathSegment(parentBranch), escapeComparePathSegment(forkOwner), escapeComparePathSegment(forkBranch))

	var result CompareResult
	err := c.Get(ctx, path, &result)
	if err != nil {
		// 404 means the fork is inaccessible — return empty, not error
		if isNotFound(err) {
			return CompareResult{}, nil
		}
		return CompareResult{}, err
	}
	return result, nil
}

// escapeComparePathSegment escapes a string for use in a GitHub compare API
// path. url.PathEscape handles most special characters, but colons are valid
// in RFC 3986 path segments and left unescaped. Since the compare URL format
// uses ":" as the delimiter between forkOwner and forkBranch (e.g.,
// "owner:branch"), an unescaped colon in a segment creates ambiguity. We
// additionally replace ":" with "%3A" after PathEscape.
func escapeComparePathSegment(s string) string {
	return strings.ReplaceAll(url.PathEscape(s), ":", "%3A")
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	var httpErr *ghAPI.HTTPError
	if ok := asHTTPError(err, &httpErr); ok {
		return httpErr.StatusCode == http.StatusNotFound
	}
	return strings.Contains(err.Error(), "404")
}

// isForbidden reports whether err represents a 403 from the GitHub API. A
// 403 typically means the resource exists but the caller cannot reach it —
// the most common causes are private forks and per-resource rate limiting.
// Both are "expected unavailability" rather than "broken", so callers that
// handle 404 as a graceful empty result should also handle 403 the same way.
func isForbidden(err error) bool {
	if err == nil {
		return false
	}
	var httpErr *ghAPI.HTTPError
	if ok := asHTTPError(err, &httpErr); ok {
		return httpErr.StatusCode == http.StatusForbidden
	}
	return strings.Contains(err.Error(), "403")
}

// asHTTPError attempts to extract an HTTPError from the error chain.
func asHTTPError(err error, target **ghAPI.HTTPError) bool {
	type httpErrorer interface {
		StatusCode() int
	}
	// go-gh returns *api.HTTPError; use errors.As pattern
	for err != nil {
		if he, ok := err.(*ghAPI.HTTPError); ok {
			*target = he
			return true
		}
		if uw, ok := err.(interface{ Unwrap() error }); ok {
			err = uw.Unwrap()
		} else {
			break
		}
	}
	return false
}
