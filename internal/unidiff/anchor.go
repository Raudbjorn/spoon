package unidiff

import (
	"regexp"
	"strings"
)

const maxAnchorContextBytes = 256

var declaration = regexp.MustCompile(
	`^(?:(?:export|default|async|pub)\s+)*` +
		`(?:func(?:\s+\((?:\w+\s+)?\*?(\w+)\))?|fn|def|function|class|type|interface|struct|enum|const|let|var)\s+` +
		`([a-zA-Z_$][\w$]*)\s*(?:[({\[<:=]|(?:struct|interface|extends)\b)`)

// AnchorFor returns a candidate declaration name from Git's hunk context.
// Unrecognized or ambiguous headers supply no evidence of a symbol.
func AnchorFor(h Hunk) string {
	if len(h.Context) > maxAnchorContextBytes {
		return ""
	}
	match := declaration.FindStringSubmatch(strings.TrimSpace(h.Context))
	if match == nil {
		return ""
	}
	if match[1] != "" {
		return match[1] + "." + match[2]
	}
	return match[2]
}
