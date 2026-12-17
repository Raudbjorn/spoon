package atlas

import (
	"fmt"
	"html"
	"strings"
)

// HTMLPage is one file, no external assets. The search box filters rows in the browser.
func HTMLPage(clusters []Cluster) string {
	var b strings.Builder
	b.WriteString("<!doctype html><meta charset=utf-8><title>Atlas</title><style>body{font:14px sans-serif}table{border-collapse:collapse;width:100%}td,th{border:1px solid #ccc;padding:4px;text-align:left}input{width:100%;margin:8px 0}</style>")
	b.WriteString("<h1>Atlas</h1><input id=q placeholder=search><table><thead><tr><th>Fork</th><th>Path</th><th>Anchor</th><th>Preview</th></tr></thead><tbody>")
	for _, c := range clusters {
		fork := ""
		if len(c.Forks) > 0 {
			fork = c.Forks[0]
		}
		for _, u := range c.Units {
			path := ""
			if len(u.FileOps) > 0 {
				path = u.FileOps[0].HeadPath
			}
			anchor := ""
			if len(u.UpstreamAnchors) > 0 {
				anchor = u.UpstreamAnchors[0].Symbol
			}
			fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td><td><pre>%s</pre></td></tr>", html.EscapeString(fork), html.EscapeString(path), html.EscapeString(anchor), html.EscapeString(u.PatchPreview))
		}
	}
	b.WriteString("</tbody></table><script>q.oninput=()=>{for(const r of document.querySelectorAll('tbody tr'))r.hidden=!r.innerText.toLowerCase().includes(q.value.toLowerCase())}</script>")
	return b.String()
}
