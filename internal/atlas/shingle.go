package atlas

import "regexp"

var shingleWord = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]{2,}`)

// Jaccard is the identifier overlap of two patches. It is not an AST match.
func Jaccard(a, b string) float64 {
	left, right := words(a), words(b)
	if len(left) == 0 && len(right) == 0 {
		return 1
	}
	if len(left) == 0 || len(right) == 0 {
		return 0
	}
	n := 0
	for w := range left {
		if right[w] {
			n++
		}
	}
	return float64(n) / float64(len(left)+len(right)-n)
}

func words(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range shingleWord.FindAllString(s, 256) {
		out[w] = true
	}
	return out
}
