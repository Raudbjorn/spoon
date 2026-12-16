package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/svnbjrn/spoon/internal/embed"
)

func TestRetrievalCorpus(t *testing.T) {
	for _, c := range cases {
		limit := c.limit
		d, err := corpus(limit)
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Documents) != 46 || len(d.Queries) != 29 || d.Clipped == 0 {
			t.Fatalf("unexpected coverage at %d bytes", limit)
		}
		b, err := json.Marshal(d)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(b)) != c.sha {
			t.Fatalf("benchmark changed at %d bytes", limit)
		}
		var texts []string
		for _, rows := range [][]item{d.Documents, d.Queries} {
			for _, r := range rows {
				if len(r.Text) > limit || r.Text == "" || !utf8.ValidString(r.Text) {
					t.Fatalf("invalid text for %s", r.ID)
				}
				texts = append(texts, r.Text)
			}
		}
		vs, err := vectors(context.Background(), d, nil)
		if err != nil {
			t.Fatal(err)
		}
		want, err := (embed.LocalEmbedder{}).Embed(context.Background(), texts)
		if err != nil || !reflect.DeepEqual(vs, want) {
			t.Fatal("queries and candidates need one common IDF batch")
		}
		if _, err := ranks(d, vs); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRetrievalRanks(t *testing.T) {
	d := dataset{Documents: []item{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}}, Queries: []item{{ID: "a", Target: "b"}}}
	vs := []embed.Vector{{1, 0}, {1, 1}, {1, 1}, {1, 0}, {1, 0}}
	got, err := ranks(d, vs)
	// Exclude self, put the closer candidate and the tie ahead of the target.
	if err != nil || len(got) != 1 || got[0] != 3 {
		t.Fatalf("ranks %v, err %v", got, err)
	}
	if _, err := ranks(d, vs[:4]); err == nil {
		t.Fatal("scored incomplete results")
	}
	vs[1] = embed.Vector{0, 0}
	if _, err := ranks(d, vs); err == nil {
		t.Fatal("accepted zero vector")
	}
}

func TestCacheIsLocalOnly(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TURSO_DATABASE_URL", "invalid://example.invalid")
	if db, err := openCache(root); err == nil || db != nil {
		t.Fatal("configured replica accepted")
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatal("replica check must precede cache creation")
	}
	t.Setenv("TURSO_DATABASE_URL", "")
	db, err := openCache(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestVoyageDimensionError(t *testing.T) {
	const invalid = "malformed-value"
	_, err := voyageModel(t.Context(), nil, nil, map[string]string{embed.VoyageDimensionEnv: invalid, embed.VoyageAPIKeyEnv: "fixture"})
	if err == nil || !strings.Contains(err.Error(), embed.VoyageDimensionEnv) || strings.Contains(err.Error(), invalid) {
		t.Fatalf("expected redacted dimension diagnostic, got %v", err)
	}
}
