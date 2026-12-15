package unidiff

import (
	"strings"
	"testing"
)

func TestAnchorFor(t *testing.T) {
	for _, tc := range []struct{ header, want string }{
		{"func Load(ctx context.Context) error {", "Load"},
		{"func (s *Store) Load(ctx context.Context) error {", "Store.Load"},
		{"export const antipatterns = [", "antipatterns"},
		{"async def fetch(url):", "fetch"},
		{"export default function render() {", "render"},
		{"type Config struct {", "Config"},
		{"class Writer:", "Writer"},
		{"if err != nil {", ""},
		{"const a, b = 1, 2", ""},
		{"const first = 1, second = {", ""},
		{"export let first = 1, second = {", ""},
		{"var first = 1; var second = {", ""},
		{"func " + strings.Repeat("x", 1024) + "() {}", ""},
		{"", ""},
	} {
		if got := AnchorFor(Hunk{Context: tc.header}); got != tc.want {
			t.Errorf("AnchorFor(%q) = %q, want %q", tc.header, got, tc.want)
		}
	}
}
