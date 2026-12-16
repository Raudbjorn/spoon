package unidiff

import (
	"regexp"
	"strings"
)

const maxAnchorContextBytes = 256

var declaration = regexp.MustCompile(
	`^(?:(?:export|default|async|pub)\s+)*` +
		`(?:func(?:\s+\((?:\w+\s+)?\*?(\w+)\))?|fn|def|function|class|type|interface|struct|enum|(const|let|var))\s+` +
		`([a-zA-Z_$][\w$]*)\s*(?:[({\[<:=]|(?:struct|interface|extends)\b)`)

// AnchorFor returns a candidate declaration name from Git's hunk context.
// Unrecognized or ambiguous headers supply no evidence of a symbol.
func AnchorFor(h Hunk) string {
	if len(h.Context) > maxAnchorContextBytes {
		return ""
	}
	header := strings.TrimSpace(h.Context)
	match := declaration.FindStringSubmatch(header)
	if match == nil {
		return ""
	}
	if match[1] != "" {
		return match[1] + "." + match[3]
	}
	// An initializer may be followed by a second binding on the same line.
	if match[2] != "" && strings.ContainsAny(strings.TrimSuffix(header, ";"), ",;") {
		return ""
	}
	return match[3]
}
