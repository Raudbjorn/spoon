package webdiff

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/svnbjrn/spoon/internal/unidiff"
	"golang.org/x/net/html"
)

const (
	maxResponseBytes = 16 << 20        // per page
	maxTotalBytes    = 128 << 20       // cumulative across all pages
	maxPages         = 512             // bound the pagination loop
	maxFetchDuration = 2 * time.Minute // includes pacing, the API gate, and every page
)

type FilePatch struct {
	Path  string
	Patch string
}

type Client struct {
	http         *http.Client
	cookie       string
	gate         func(context.Context) error
	maxPages     int
	fetchTimeout time.Duration
	mu           sync.Mutex
	next         time.Time
}

// New builds a bounded, paced web-diff client with an optional request gate.
func New(cookie string, gate func(context.Context) error) *Client {
	return &Client{
		maxPages:     maxPages,
		fetchTimeout: maxFetchDuration,
		http: &http.Client{
			Timeout: 30 * time.Second,
			// Do not auto-follow redirects: the session cookie is a sensitive
			// header, and following a 301 to http:// or to a *.github.com host
			// would re-send it in cleartext or to an unintended origin. Surface
			// the 3xx as a non-2xx status instead so the caller records a skip
			// reason rather than leaking the cookie.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		cookie: strings.TrimSpace(cookie),
		gate:   gate,
	}
}

// minInterval paces web-diff requests at 60 RPM. These hit github.com's HTML
// endpoints with a session cookie rather than the API, so bursts are what get a
// session flagged — the spacing matters more here than for the REST client.
const minInterval = time.Second

// reserve claims the next request slot and reports how long the caller must
// sleep before using it. Slots are handed out by advancing c.next rather than
// overwriting it: concurrent callers must each take a distinct slot, otherwise
// they all sleep until roughly the same instant and then fire together, which
// is the exact burst the pacing exists to prevent.
func (c *Client) reserve(now time.Time) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.next.After(now) {
		// Queue behind the callers already holding later slots.
		wait := c.next.Sub(now)
		c.next = c.next.Add(minInterval)
		return wait
	}
	// Idle long enough that the previous slot has passed; take it now.
	c.next = now.Add(minInterval)
	return 0
}

// wait blocks until this caller owns the next request slot.
func (c *Client) wait(ctx context.Context) error {
	// Check before reserving: an already-cancelled caller must not consume a
	// slot (which would advance c.next and delay live callers), and on the
	// idle path where reserve returns 0 it must still surface the cancellation
	// rather than returning nil.
	if err := ctx.Err(); err != nil {
		return err
	}
	wait := c.reserve(time.Now())
	if wait > 0 {
		t := time.NewTimer(wait)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if c.gate != nil {
		return c.gate(ctx)
	}
	return nil
}

// Fetch scrapes the HTML diff pages for base..head. The returned bool reports
// truncation: true means a later page could not be parsed or pagination stopped
// advancing, so the caller must not persist the collected patches as whole diffs.
func (c *Client) Fetch(ctx context.Context, owner, repo, base, head string) (map[string]string, bool, error) {
	// One operation-wide budget also bounds queued pacing slots and the gate;
	// http.Client.Timeout only covers an individual HTTP exchange.
	timeout := c.fetchTimeout
	if timeout <= 0 {
		timeout = maxFetchDuration
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if c.cookie == "" {
		return nil, false, fmt.Errorf("SPOON_GH_COOKIE is empty")
	}
	start := 0
	acc := map[string]*strings.Builder{}
	var total int64
	truncated := false
	for page := 0; ; page++ {
		if page >= c.maxPages {
			// A response sequence emitting a strictly-increasing start_entry
			// (markup drift, a stale caching proxy) would otherwise loop forever.
			return nil, false, fmt.Errorf("GitHub web diff exceeded %d pages", c.maxPages)
		}
		if err := c.wait(ctx); err != nil {
			return nil, false, err
		}
		u := fmt.Sprintf("https://github.com/%s/%s/diffs/%s..%s?start_entry=%d", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(base), url.PathEscape(head), start)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, false, err
		}
		req.Header.Set("Cookie", c.cookie)
		req.Header.Set("Accept", "text/html")
		resp, err := c.http.Do(req)
		if err != nil {
			return nil, false, err
		}
		if resp.Request.URL.Host != "github.com" || strings.Contains(resp.Request.URL.Path, "/login") {
			resp.Body.Close()
			return nil, false, fmt.Errorf("GitHub web diff authentication redirect")
		}
		if resp.StatusCode/100 != 2 {
			resp.Body.Close()
			return nil, false, fmt.Errorf("GitHub web diff returned HTTP %d", resp.StatusCode)
		}
		limited := io.LimitReader(resp.Body, maxResponseBytes+1)
		body, err := io.ReadAll(limited)
		resp.Body.Close()
		if err != nil {
			return nil, false, err
		}
		if len(body) > maxResponseBytes {
			return nil, false, fmt.Errorf("GitHub web diff exceeded %d bytes", maxResponseBytes)
		}
		total += int64(len(body))
		if total > maxTotalBytes {
			return nil, false, fmt.Errorf("GitHub web diff exceeded %d total bytes", int64(maxTotalBytes))
		}
		patches, next, err := ParseHTML(bytes.NewReader(body))
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, false, ctxErr
		}
		if err != nil {
			// A later page failed to parse. We cannot tell which files are
			// complete and which had hunks spanning into the failed page, so
			// report truncation and let the caller discard rather than persist a
			// leading fragment as a whole diff. The first page still fails
			// loudly — an unparseable opening page means the scrape is unreliable.
			if len(acc) > 0 {
				truncated = true
				break
			}
			return nil, false, err
		}
		for path, patch := range patches {
			b := acc[path]
			if b == nil {
				b = &strings.Builder{}
				acc[path] = b
			}
			b.WriteString(patch)
		}
		if next < 0 {
			break
		}
		if next <= start {
			truncated = true
			break
		}
		start = next
	}
	out := make(map[string]string, len(acc))
	for path, b := range acc {
		patch := b.String()
		// A hunk can span pages; validate its context only after accumulation.
		if !truncated {
			if err := ValidatePatch(patch); err != nil {
				return nil, false, fmt.Errorf("GitHub web diff has incomplete hunks for %q: %w", path, err)
			}
		}
		out[path] = patch
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	return out, truncated, nil
}

// ParseHTML extracts page fragments and rejects unrecognized diff-table cells.
// Fragments may include hunks split across pages.
// Fetch validates complete patches after concatenation; direct callers must do the same.
func ParseHTML(r io.Reader) (map[string]string, int, error) {
	root, err := html.Parse(r)
	if err != nil {
		return nil, -1, fmt.Errorf("parse GitHub diff HTML: %w", err)
	}
	acc := map[string]*strings.Builder{}
	diffTables := findDiffTables(root)
	unparsed := map[string]bool{}
	next := -1
	nextAuthoritative := false // a rel="next" link outranks a text-"next" match
	var current string
	// Traverse iteratively with an explicit stack rather than recursing: the
	// DOM is externally supplied, and although html.Parse caps tree depth, an
	// explicit stack makes the bound a heap allocation rather than the Go stack
	// — whose exhaustion is fatal and uncatchable (#83).
	type visit struct {
		node      *html.Node
		diffTable bool
	}
	stack := []visit{{node: root}}
	for len(stack) > 0 {
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n := v.node
		if n.Type == html.ElementNode {
			if n.Data == "table" {
				v.diffTable = diffTables[n]
			}
			if path := filePath(n); path != "" {
				current = path
			}
			classes := strings.Fields(attr(n, "class"))
			if current != "" && n.Data == "td" && !slices.Contains(classes, "blob-code") && v.diffTable {
				// Gutters and empty padding carry no patch rows. Any other
				// unrecognized cell may hide even an entire context-only hunk,
				// whose loss cannot be detected from the surviving hunk counts.
				metadata := slices.Contains(classes, "blob-num") ||
					(slices.Contains(classes, "blob-code-empty") && strings.TrimSpace(text(n)) == "")
				if !metadata {
					unparsed[current] = true
				}
			}
			if current != "" && n.Data == "td" && slices.Contains(classes, "blob-code") {
				line := strings.TrimSuffix(text(n), "\n")
				if strings.ContainsRune(line, '\n') {
					return nil, -1, fmt.Errorf("GitHub web diff has multiline rows for %q", current)
				}
				b := acc[current]
				if b == nil {
					b = &strings.Builder{}
					acc[current] = b
				}
				var prefix byte
				switch {
				case slices.Contains(classes, "blob-code-addition"):
					prefix = '+'
				case slices.Contains(classes, "blob-code-deletion"):
					prefix = '-'
				case slices.Contains(classes, "blob-code-context"):
					prefix = ' '
				case slices.Contains(classes, "blob-code-hunk"):
					// Retain declared old/new row counts so missing context is
					// detectable even when the REST +/- totals still agree.
					line = strings.TrimSpace(line)
					if _, err := unidiff.ParseHunkHeader(line); err != nil {
						return nil, -1, err
					}
					b.WriteString(line)
					b.WriteByte('\n')
				default:
					return nil, -1, fmt.Errorf("GitHub web diff contains an unrecognized code row")
				}
				if prefix != 0 {
					b.WriteByte(prefix)
					b.WriteString(line)
					b.WriteByte('\n')
				}
			}
			if n.Data == "a" && !nextAuthoritative {
				rel := slices.ContainsFunc(strings.Fields(attr(n, "rel")), func(token string) bool {
					return strings.EqualFold(token, "next")
				})
				// Text-only "Next" links need a valid cursor to distinguish them
				// from unrelated navigation; rel="next" remains authoritative.
				if rel || (next < 0 && strings.EqualFold(strings.TrimSpace(text(n)), "next")) {
					parsed, err := url.Parse(attr(n, "href"))
					if err == nil {
						if value, err := strconv.Atoi(parsed.Query().Get("start_entry")); err == nil && value >= 0 {
							next = value
							nextAuthoritative = rel
						} else if rel {
							return nil, -1, fmt.Errorf("invalid GitHub web diff pagination cursor")
						}
					} else if rel {
						return nil, -1, fmt.Errorf("invalid GitHub web diff next link: %w", err)
					}
				}
			}
		}
		// Push right-to-left so the stack pops in document (pre-order) order —
		// the current-file state machine needs a file header visited before its
		// descendant blob-code cells.
		for child := n.LastChild; child != nil; child = child.PrevSibling {
			stack = append(stack, visit{node: child, diffTable: v.diffTable})
		}
	}
	// Check every listed file, even on a partly readable page: one parsed file
	// must not vouch for a sibling whose continuation went unparsed (#83).
	if !explainsItself(root, acc) {
		return nil, next, fmt.Errorf("GitHub web diff markup contained incomplete or unparseable files")
	}
	for path := range unparsed {
		// Nontextual files may put their explanation in a table cell. A
		// parsed textual hunk, however, cannot vouch for unparsed siblings.
		if patch := acc[path]; patch != nil && patch.Len() > 0 {
			return nil, next, fmt.Errorf("GitHub web diff contains an unrecognized diff cell for %q", path)
		}
	}
	out := make(map[string]string, len(acc))
	for path, b := range acc {
		out[path] = b.String()
	}
	return out, next, nil
}

// findDiffTables identifies code tables before extraction, so unreadable rows
// preceding a recognized row are checked without treating page layout as code.
func findDiffTables(root *html.Node) map[*html.Node]bool {
	tables := map[*html.Node]bool{}
	nested := map[*html.Node]bool{}
	type visit struct{ node, table, cell *html.Node }
	var candidates []visit
	stack := []visit{{node: root}}
	for len(stack) > 0 {
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n := v.node
		if n.Type == html.ElementNode {
			classes := strings.Fields(attr(n, "class"))
			if n.Data == "table" {
				if v.cell != nil {
					nested[v.cell] = true
				}
				v.table = n
				v.cell = nil
				if slices.Contains(classes, "diff-table") || slices.Contains(classes, "js-diff-table") {
					tables[n] = true
				}
			}
			if n.Data == "td" {
				v.cell = n
				if v.table != nil && !tables[v.table] {
					code := slices.Contains(classes, "blob-code") || slices.Contains(classes, "blob-num") ||
						slices.ContainsFunc(classes, func(class string) bool { return strings.HasPrefix(class, "blob-code-") })
					if code {
						tables[v.table] = true
					} else {
						candidates = append(candidates, v)
					}
				}
			}
		}
		for child := n.LastChild; child != nil; child = child.PrevSibling {
			stack = append(stack, visit{node: child, table: v.table, cell: v.cell})
		}
	}
	for _, v := range candidates {
		// Hunk text identifies classless code tables, but text aggregated
		// from a nested table must not classify its surrounding layout.
		if !tables[v.table] && !nested[v.node] && strings.HasPrefix(strings.TrimSpace(text(v.node)), "@@ -") {
			tables[v.table] = true
		}
	}
	return tables
}

// nontextualMarkers are the phrases GitHub renders in place of diff hunks for
// entries that have none: binary content, oversized files, and the rename and
// mode-only entries that a file-list page is otherwise made of.
var nontextualMarkers = []string{"binary file", "too large", "not shown", "renamed", "mode changed", "no changes"}

// nontextualMaxLen keeps an unparsed source line from counting as a
// placeholder. GitHub's placeholders are short sentences ("File renamed
// without changes", "File mode changed from 100644 to 100755"); a line of
// source that merely mentions a rename is longer, and a long one that happens
// to be short must still be rejected rather than pass the page.
const nontextualMaxLen = 80

// explainsItself requires each listed file to have parsed lines or its own
// explanation for having no textual hunks. A readable or binary sibling is
// not evidence that an otherwise unparsed file is complete.
func explainsItself(root *html.Node, patches map[string]*strings.Builder) bool {
	listed := map[string]bool{}
	explained := map[string]bool{}
	current := ""
	stack := []*html.Node{root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n.Type == html.ElementNode {
			if path := filePath(n); path != "" {
				current = path
				listed[path] = true
			}
		}
		if n.Type == html.TextNode && current != "" {
			line := strings.TrimSpace(n.Data)
			if line == "" || len(line) > nontextualMaxLen {
				goto children
			}
			lower := strings.ToLower(line)
			for _, marker := range nontextualMarkers {
				if strings.Contains(lower, marker) {
					explained[current] = true
					break
				}
			}
		}
	children:
		// Right-to-left, so the stack pops in document order: a placeholder is
		// attributed to the header that precedes it, not to the next file's.
		for child := n.LastChild; child != nil; child = child.PrevSibling {
			stack = append(stack, child)
		}
	}
	if len(listed) == 0 {
		return false
	}
	for path := range listed {
		if patch := patches[path]; patch != nil && patch.Len() > 0 {
			continue
		}
		if !explained[path] {
			return false
		}
	}
	return true
}

func filePath(n *html.Node) string {
	for _, key := range []string{"data-path", "data-file-path", "data-tagsearch-path"} {
		if value := strings.TrimSpace(attr(n, key)); value != "" {
			return value
		}
	}
	if strings.Contains(attr(n, "class"), "file-info") || strings.Contains(attr(n, "class"), "js-file-header") {
		return strings.TrimSpace(attr(n, "data-path"))
	}
	return ""
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func text(n *html.Node) string {
	// Fast paths for the common cases — a diff cell is almost always an element
	// with a single text child — so we avoid the stack-slice and Builder
	// allocations on the hot path (called for every td and a element).
	if n == nil {
		return ""
	}
	if n.FirstChild == nil {
		if n.Type == html.TextNode {
			return n.Data
		}
		return ""
	}
	if n.FirstChild.NextSibling == nil && n.FirstChild.Type == html.TextNode {
		return n.FirstChild.Data
	}
	var b strings.Builder
	// Iterative like ParseHTML's walk: this runs its own traversal over the
	// subtree handed to it, so it must not depend on Go stack depth either.
	stack := []*html.Node{n}
	for len(stack) > 0 {
		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if node.Type == html.TextNode {
			b.WriteString(node.Data)
		}
		for child := node.LastChild; child != nil; child = child.PrevSibling {
			stack = append(stack, child)
		}
	}
	return b.String()
}
