// eval builds a judged query set from the synthetic catalog's hidden attributes and
// compares retrieval strategies offline. Judgments come from generator ground truth,
// not from the engine, but the set is synthetic: see README limitations.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"sort"
	"strings"

	"github.com/amirmohammad/findit/internal/catalog"
	"github.com/amirmohammad/findit/internal/evalx"
	"github.com/amirmohammad/findit/internal/search"
)

type Judged struct {
	ID    string         `json:"id"`
	Kind  string         `json:"kind"`
	Query string         `json:"query"`
	User  string         `json:"user,omitempty"`
	Rel   map[string]int `json:"relevant"` // item id -> grade (2 exact, 1 right type only)
}

var kinds = []string{"exact", "typo", "synonym", "price", "personalized"}

func typo(w string, r *rand.Rand) string {
	b := []rune(w)
	i := 1 + r.IntN(len(b)-2)
	if r.IntN(2) == 0 {
		return string(append(b[:i:i], b[i+1:]...)) // drop a letter
	}
	b[i], b[i+1] = b[i+1], b[i]
	return string(b)
}

func build(items []catalog.Item, perKind int, seed uint64) []Judged {
	r := rand.New(rand.NewPCG(seed, 99))
	var out []Judged
	grade := func(match func(catalog.Item) int, typ string) map[string]int {
		m := map[string]int{}
		for _, it := range items {
			if it.Attrs["type"] == typ {
				if g := match(it); g > 0 {
					m[it.ID] = g
				}
			}
		}
		return m
	}
	// eligible: single-word type names long enough to typo
	var types []catalog.ProductType
	for _, t := range catalog.Types {
		if !strings.Contains(t.Name, " ") && !strings.Contains(t.Alt, " ") && len(t.Name) >= 5 {
			types = append(types, t)
		}
	}
	for _, kind := range kinds {
		for n := 0; n < perKind; n++ {
			t := types[r.IntN(len(types))]
			color := catalog.Colors[r.IntN(len(catalog.Colors))]
			q := Judged{ID: fmt.Sprintf("%s-%02d", kind, n), Kind: kind}
			switch kind {
			case "exact":
				q.Query = color + " " + t.Name
				q.Rel = grade(func(it catalog.Item) int {
					if it.Attrs["color"] == color {
						return 2
					}
					return 1
				}, t.Name)
			case "typo":
				q.Query = color + " " + typo(t.Name, r)
				q.Rel = grade(func(it catalog.Item) int {
					if it.Attrs["color"] == color {
						return 2
					}
					return 1
				}, t.Name)
			case "synonym":
				q.Query = color + " " + t.Alt
				q.Rel = grade(func(it catalog.Item) int {
					if it.Attrs["color"] == color {
						return 2
					}
					return 1
				}, t.Name)
			case "price":
				cap := (t.LoEUR + (t.HiEUR-t.LoEUR)/3) / 5 * 5
				if cap < 10 {
					cap = 10
				}
				q.Query = fmt.Sprintf("%s under %d", t.Name, cap)
				q.Rel = grade(func(it catalog.Item) int {
					if it.PriceCents <= cap*100 {
						return 2
					}
					return 0
				}, t.Name)
			case "personalized":
				q.Query = t.Name
				q.User = "eval-" + color
				q.Rel = grade(func(it catalog.Item) int {
					if it.Attrs["color"] == color {
						return 2
					}
					return 1
				}, t.Name)
			}
			if len(q.Rel) == 0 {
				n--
				continue
			}
			out = append(out, q)
		}
	}
	return out
}

type spec struct {
	name string
	o    search.Options
}

func main() {
	n := flag.Int("items", 3000, "catalog size")
	seed := flag.Uint64("seed", 42, "seed")
	per := flag.Int("per-kind", 12, "queries per kind")
	k := flag.Int("k", 10, "cutoff")
	flag.Parse()
	items := catalog.Generate(*n, *seed)
	eng, st, sg := search.Demo(items)
	ctx := context.Background()
	// behavioural signals: replay synthetic sessions (co-view + popularity)
	for _, s := range catalog.GenerateSessions(items, 40, 25, *seed) {
		for i, it := range s.Items {
			_ = st.RecordView(ctx, it)
			for _, p := range s.Items[:i] {
				_ = st.AddCoView(ctx, p, it)
			}
		}
	}
	// personalization users: 6 purchases of their favourite colour, random types
	r := rand.New(rand.NewPCG(*seed, 5))
	for _, c := range catalog.Colors {
		var pool []catalog.Item
		for _, it := range items {
			if it.Attrs["color"] == c {
				pool = append(pool, it)
			}
		}
		for i := 0; i < 6; i++ {
			_ = sg.PushRecent(ctx, "eval-"+c, pool[r.IntN(len(pool))].ID, "purchase")
		}
	}
	qs := build(items, *per, *seed)
	b, _ := json.MarshalIndent(qs, "", " ")
	_ = os.WriteFile("evals/judged_queries.json", b, 0o644)

	specs := []spec{
		{"keyword_raw", search.Options{Strategy: search.Keyword}},
		{"keyword", search.Options{Strategy: search.Keyword, Rewrite: true}},
		{"vector", search.Options{Strategy: search.Vector, Rewrite: true}},
		{"hybrid", search.Options{Strategy: search.Hybrid, Rewrite: true}},
		{"hybrid_personalized", search.Options{Strategy: search.Personalized, Rewrite: true}},
	}
	type agg struct{ rec, ndcg, n float64 }
	res := map[string]map[string]*agg{} // strategy -> kind|all -> agg
	for _, sp := range specs {
		res[sp.name] = map[string]*agg{}
		for _, q := range qs {
			o := sp.o
			o.User = q.User
			rk, err := eng.Rank(ctx, q.Query, catalog.Filters{}, o)
			var ids []string
			if err == nil {
				for _, x := range rk.Results {
					ids = append(ids, x.Item.ID)
				}
			}
			for _, key := range []string{q.Kind, "ALL"} {
				a := res[sp.name][key]
				if a == nil {
					a = &agg{}
					res[sp.name][key] = a
				}
				a.rec += evalx.Recall(ids, q.Rel, *k)
				a.ndcg += evalx.NDCG(ids, q.Rel, *k)
				a.n++
			}
		}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "# Offline relevance evaluation\n\nGenerated by `go run ./cmd/eval` (items=%d, seed=%d, %d judged queries, k=%d). Cells: Recall@%d / NDCG@%d, mean over queries.\n\n", *n, *seed, len(qs), *k, *k, *k)
	cols := append(append([]string{}, kinds...), "ALL")
	sb.WriteString("| strategy |")
	for _, c := range cols {
		fmt.Fprintf(&sb, " %s |", c)
	}
	sb.WriteString("\n|---|" + strings.Repeat("---|", len(cols)) + "\n")
	out := map[string]map[string][2]float64{}
	for _, sp := range specs {
		fmt.Fprintf(&sb, "| %s |", sp.name)
		out[sp.name] = map[string][2]float64{}
		for _, c := range cols {
			a := res[sp.name][c]
			fmt.Fprintf(&sb, " %.3f / %.3f |", a.rec/a.n, a.ndcg/a.n)
			out[sp.name][c] = [2]float64{a.rec / a.n, a.ndcg / a.n}
		}
		sb.WriteString("\n")
	}
	counts := map[string]int{}
	for _, q := range qs {
		counts[q.Kind]++
	}
	var ks []string
	for k, v := range counts {
		ks = append(ks, fmt.Sprintf("%s=%d", k, v))
	}
	sort.Strings(ks)
	fmt.Fprintf(&sb, "\nQueries per kind: %s.\n", strings.Join(ks, ", "))
	_ = os.WriteFile("evals/REPORT.md", []byte(sb.String()), 0o644)
	jb, _ := json.MarshalIndent(out, "", " ")
	_ = os.WriteFile("evals/report.json", jb, 0o644)
	fmt.Print(sb.String())
	if len(qs) < 50 {
		log.Fatal("need >= 50 judged queries")
	}
}
