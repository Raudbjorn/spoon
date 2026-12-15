// Command behavioral-embeddings measures retrieval of known same-intent PRs.
package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/svnbjrn/spoon/internal/config"
	"github.com/svnbjrn/spoon/internal/embed"
	"github.com/svnbjrn/spoon/internal/semantic"
	"github.com/svnbjrn/spoon/internal/store"
)

//go:embed features.json
var features []byte

//go:embed judgments.json
var judgments []byte

type item struct{ ID, Text, Target string }

type dataset struct {
	Documents, Queries []item
	Clipped            int
}

func corpus(limit int) (dataset, error) {
	var rows []struct {
		ID       string
		Features embed.ForkFeatures
	}
	var pairs []struct {
		A, B  string
		Label int
	}
	var d dataset
	if err := json.Unmarshal(features, &rows); err != nil {
		return d, err
	}
	if err := json.Unmarshal(judgments, &pairs); err != nil {
		return d, err
	}
	texts := map[string]string{}
	for i := range rows {
		r := &rows[i]
		if _, found := texts[r.ID]; found || r.ID == "" {
			return d, fmt.Errorf("duplicate or empty PR id %q", r.ID)
		}
		subject, _, _ := strings.Cut(r.Features.Commits, "\n")
		texts[r.ID] = strings.TrimSpace(subject + "\n" + r.Features.Paths)
	}
	seen := map[string]bool{}
	for _, p := range pairs {
		if texts[p.A] == "" || texts[p.B] == "" || p.A == p.B || p.Label < 0 || p.Label > 1 {
			return d, fmt.Errorf("invalid or missing pair %s/%s", p.A, p.B)
		}
		if !seen[p.B] {
			d.Documents = append(d.Documents, item{p.B, texts[p.B], ""})
			seen[p.B] = true
		}
		if p.Label == 1 {
			d.Queries = append(d.Queries, item{p.A, texts[p.A], p.B})
		}
	}
	// Keep both directions in the same candidate pool, outside the PR metric.
	d.Documents = append(d.Documents, item{"enable", "Enable retry for temporary connection failures", ""}, item{"disable", "Disable retry for temporary connection failures", ""})
	d.Queries = append(d.Queries, item{"probe-add", "Add retries for transient connection failures", "enable"}, item{"probe-remove", "Remove retries for transient connection failures", "disable"})
	for _, group := range [][]item{d.Documents, d.Queries} {
		for i := range group {
			text := group[i].Text
			if len(text) > limit {
				group[i].Text = strings.ToValidUTF8(text[:limit], "")
				d.Clipped++
			}
		}
	}
	return d, nil
}

func vectors(ctx context.Context, d dataset, model embed.SearchEmbedder) ([]embed.Vector, error) {
	texts := make([]string, 0, len(d.Documents)+len(d.Queries))
	for _, r := range d.Documents {
		texts = append(texts, r.Text)
	}
	if model == nil {
		// LocalEmbedder fits IDF per call. All candidates and queries must share it.
		for _, r := range d.Queries {
			texts = append(texts, r.Text)
		}
		return (embed.LocalEmbedder{}).Embed(ctx, texts)
	}
	vs, err := model.EmbedPassages(ctx, texts)
	if err != nil {
		return nil, err
	}
	for _, r := range d.Queries {
		v, err := model.EmbedQuery(ctx, r.Text)
		if err != nil {
			return nil, fmt.Errorf("query %s: %w", r.ID, err)
		}
		vs = append(vs, v)
	}
	return vs, nil
}

func ranks(d dataset, vs []embed.Vector) ([]int, error) {
	if len(vs) != len(d.Documents)+len(d.Queries) {
		return nil, errors.New("incomplete vector set")
	}
	for i, v := range vs {
		norm, err := semantic.Cosine(v, v)
		if err != nil || norm == 0 || math.IsNaN(norm) {
			return nil, fmt.Errorf("invalid vector %d", i)
		}
	}
	var result []int
	for i, q := range d.Queries {
		v := vs[len(d.Documents)+i]
		target := slices.IndexFunc(d.Documents, func(r item) bool { return r.ID == q.Target })
		if target < 0 || q.Target == q.ID {
			return nil, fmt.Errorf("invalid target for %s", q.ID)
		}
		score, err := semantic.Cosine(v, vs[target])
		if err != nil {
			return nil, err
		}
		rank := 1
		for j, candidate := range d.Documents {
			if j == target || candidate.ID == q.ID {
				continue
			}
			s, err := semantic.Cosine(v, vs[j])
			if err != nil {
				return nil, err
			}
			// Assign a tie the worst rank to avoid credit from fixture ordering.
			if s >= score {
				rank++
			}
		}
		result = append(result, rank)
	}
	return result, nil
}

// Pin the public inputs before authorizing paid uploads from a modified checkout.
var cases = []struct {
	limit int
	sha   string
}{
	{160, "a429fb41c0564c429f5e2ac97e0ead609c33f79b68a64a6177d335a155cf5518"},
	{64, "dee6301f1984d14493b3226ac3884f00c88600869d7a1633d07864ec29beaa3d"},
}

func openCache(root string) (*store.Store, error) {
	// store.Open otherwise attaches the user’s remote replica to this local file.
	if os.Getenv("TURSO_DATABASE_URL") != "" {
		return nil, errors.New("unset TURSO_DATABASE_URL to run the local-only benchmark cache")
	}
	return store.Open(filepath.Join(root, "spoon", "experiments", "retrieval", "responses.db"))
}

func voyageModel(ctx context.Context, cfg *config.Config, cache embed.ResponseCache, env map[string]string) (*embed.VoyageEmbedder, error) {
	effective := config.ResolveEffectiveConfig(cfg, nil, env)
	v := effective.Voyage
	// Validate the benchmark profile without printing arbitrary configuration values.
	if v.OutputDimension.Value != strconv.Itoa(embed.VoyageDefaultDimension) {
		return nil, fmt.Errorf("benchmark requires %s=%d", embed.VoyageDimensionEnv, embed.VoyageDefaultDimension)
	}
	if strings.TrimRight(v.BaseURL.Value, "/") != embed.VoyageDefaultBaseURL || v.EmbedModel.Value != embed.VoyageDefaultEmbedModel {
		return nil, errors.New("benchmark requires the default Voyage endpoint and model")
	}
	vc, active, err := embed.ResolveVoyageEffective(ctx, effective, false, cache, env)
	if err != nil {
		return nil, fmt.Errorf("resolve Voyage credentials and response cache: %w", err)
	}
	if !active {
		return nil, errors.New("Voyage disabled or credentials unavailable")
	}
	return embed.NewVoyageEmbedder(vc)
}

func run() error {
	backend := flag.String("backend", "lexical", "lexical, fastembed (may download a model), or voyage")
	paid := flag.Bool("allow-paid", false, "send the public benchmark to Voyage and allow billable calls")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	var model embed.SearchEmbedder
	name := embed.BuiltinModelName
	switch *backend {
	case "lexical":
	case "fastembed":
		m, err := embed.NewFastEmbedEmbedder(embed.FastEmbedConfig{})
		if err != nil {
			return err
		}
		defer m.Close()
		model, name = m, m.ModelID()
	case "voyage":
		if !*paid {
			return errors.New("Voyage requires -allow-paid")
		}
		cfg, err := config.LoadDefault()
		if err != nil {
			return errors.New("cannot load Spoon configuration")
		}
		cache, err := os.UserCacheDir()
		if err != nil {
			return err
		}
		db, err := openCache(cache)
		if err != nil {
			return err
		}
		defer db.Close()
		m, err := voyageModel(ctx, cfg, db, config.EnvironmentSnapshot())
		if err != nil {
			return err
		}
		defer m.Close()
		defer func() {
			hits, misses, dedup := m.CacheStats()
			fmt.Printf("voyage usage_tokens=%d hits=%d misses=%d deduped=%d\n", m.TokensUsed(), hits, misses, dedup)
		}()
		model, name = m, m.ModelID()
	default:
		return errors.New("unknown backend")
	}
	fmt.Printf("model=%s\n", name)
	for _, c := range cases {
		d, err := corpus(c.limit)
		if err != nil {
			return err
		}
		data, err := json.Marshal(d)
		if err != nil {
			return err
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(data))
		if digest != c.sha {
			return fmt.Errorf("unexpected corpus at %d bytes, digest %s", c.limit, digest)
		}
		fmt.Printf("max_bytes=%d corpus_sha256=%s documents=%d queries=%d clipped=%d\n", c.limit, digest, len(d.Documents), len(d.Queries), d.Clipped)
		start := time.Now()
		vs, err := vectors(ctx, d, model)
		if err != nil {
			return err
		}
		rr, err := ranks(d, vs)
		if err != nil {
			return err
		}
		elapsed := time.Since(start)
		hits, total := 0, 0
		for i, q := range d.Queries {
			fmt.Printf("%s -> %s rank=%d\n", q.ID, q.Target, rr[i])
			if !strings.HasPrefix(q.ID, "probe-") {
				total++
				if rr[i] <= 5 {
					hits++
				}
			}
		}
		fmt.Printf("hits@5=%d/%d elapsed=%s\n", hits, total, elapsed)
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
