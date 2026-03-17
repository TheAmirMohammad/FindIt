package search

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/amirmohammad/findit/internal/catalog"
	"github.com/amirmohammad/findit/internal/signals"
)

func eng(t *testing.T) (*Engine, []catalog.Item) {
	items := catalog.Generate(600, 7)
	e, _, _ := Demo(items)
	return e, items
}

func TestHybridExplainSumsAndFilters(t *testing.T) {
	e, _ := eng(t)
	f, _ := catalog.ParseFilters("price=..200;available=true")
	rk, err := e.Rank(context.Background(), "red jaket", f, Options{Strategy: Hybrid, Rewrite: true})
	if err != nil || len(rk.Results) == 0 {
		t.Fatalf("%v %d", err, len(rk.Results))
	}
	for _, r := range rk.Results {
		b := r.Breakdown
		if d := b.KeywordRRF + b.VectorRRF + b.Personal - b.Final; d > 1e-12 || d < -1e-12 {
			t.Fatalf("contributions do not sum: %+v", b)
		}
		if r.Item.PriceCents > 20000 || !r.Item.InStock {
			t.Fatalf("filter leak %+v", r.Item)
		}
	}
	if len(rk.Rewrite.Notes) == 0 {
		t.Fatal("typo not noted")
	}
}

func TestDegradedWhenVectorDown(t *testing.T) {
	items := catalog.Generate(300, 7)
	e, st, _ := Demo(items)
	st.VectorErr = errors.New("pgvector down")
	p, err := e.Search(context.Background(), "sofa", catalog.Filters{}, Options{Strategy: Hybrid, Rewrite: true}, "", 5)
	if err != nil || len(p.Results) == 0 || len(p.Degraded) != 1 || p.Degraded[0] != "vector" {
		t.Fatalf("%v %+v", err, p)
	}
	for _, r := range p.Results {
		if r.Breakdown.VectorRank != 0 {
			t.Fatal("vector contributed while down")
		}
	}
	if _, err := e.Search(context.Background(), "sofa", catalog.Filters{}, Options{Strategy: Vector}, "", 5); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("vector-only must fail: %v", err)
	}
}

func TestPagingStableAcrossRankingChange(t *testing.T) {
	e, _ := eng(t)
	ctx := context.Background()
	p1, _ := e.Search(ctx, "wool", catalog.Filters{}, Options{Strategy: Hybrid, Rewrite: true}, "", 5)
	if p1.NextCursor == "" {
		t.Fatal("no cursor")
	}
	// ranking inputs change between pages: a purchase event for the user
	_ = e.sig.PushRecent(ctx, "u", p1.Results[4].Item.ID, "purchase")
	p2, err := e.Search(ctx, "wool", catalog.Filters{}, Options{}, p1.NextCursor, 5)
	if err != nil {
		t.Fatal(err)
	}
	full, _ := e.Rank(ctx, "wool", catalog.Filters{}, Options{Strategy: Hybrid, Rewrite: true})
	for i, r := range p2.Results {
		if r.Item.ID != full.Results[5+i].Item.ID {
			t.Fatalf("page 2 drifted at %d", i)
		}
	}
}

func TestCursorExpires(t *testing.T) {
	items := catalog.Generate(300, 7)
	e, _, sg := Demo(items)
	now := time.Now()
	sg.Now = func() time.Time { return now }
	p, _ := e.Search(context.Background(), "wool", catalog.Filters{}, Options{Strategy: Hybrid}, "", 3)
	now = now.Add(2 * time.Minute)
	if _, err := e.Search(context.Background(), "wool", catalog.Filters{}, Options{}, p.NextCursor, 3); !errors.Is(err, signals.ErrExpired) {
		t.Fatalf("want expired, got %v", err)
	}
	if _, err := e.Search(context.Background(), "x", catalog.Filters{}, Options{}, "garbage", 3); !errors.Is(err, ErrBadCursor) {
		t.Fatal("bad cursor")
	}
}

func TestPersonalizationMovesPreferredColorUpAndColdUserNoOp(t *testing.T) {
	e, items := eng(t)
	ctx := context.Background()
	var liked []catalog.Item
	for _, it := range items {
		if it.Attrs["color"] == "pink" && len(liked) < 5 {
			liked = append(liked, it)
		}
	}
	for _, it := range liked {
		_ = e.sig.PushRecent(ctx, "fan", it.ID, "purchase")
	}
	base, _ := e.Rank(ctx, "wool", catalog.Filters{}, Options{Strategy: Hybrid, Rewrite: true})
	pers, _ := e.Rank(ctx, "wool", catalog.Filters{}, Options{Strategy: Personalized, User: "fan", Rewrite: true})
	cold, _ := e.Rank(ctx, "wool", catalog.Filters{}, Options{Strategy: Personalized, User: "nobody", Rewrite: true})
	pink := func(r *Ranked) (n int) {
		for _, x := range r.Results[:10] {
			if x.Item.Attrs["color"] == "pink" {
				n++
			}
		}
		return
	}
	if pink(pers) <= pink(base) {
		t.Fatalf("pink in top10: personalised %d vs base %d", pink(pers), pink(base))
	}
	for i := range base.Results {
		if cold.Results[i].Item.ID != base.Results[i].Item.ID {
			t.Fatal("cold-start user changed ranking")
		}
	}
}

func TestRecsColdStart(t *testing.T) {
	e, items := eng(t)
	ctx := context.Background()
	if r, err := e.ForUser(ctx, "new", 5); err != nil || len(r) != 0 {
		t.Fatalf("no popularity yet: %v %d", err, len(r))
	}
	a, b := items[0].ID, items[1].ID
	_ = e.st.AddCoView(ctx, a, b)
	sim, err := e.Similar(ctx, a, 5)
	if err != nil || len(sim) == 0 {
		t.Fatal("similar empty", err)
	}
	for _, s := range sim {
		if s.Item.ID == a || !s.Item.InStock {
			t.Fatal("bad rec", s.Item.ID)
		}
	}
}

func BenchmarkHybridSearch(b *testing.B) {
	e, _, _ := Demo(catalog.Generate(3000, 42))
	ctx := context.Background()
	for i := 0; i < b.N; i++ {
		if _, err := e.Rank(ctx, "red jaket under 100", catalog.Filters{}, Options{Strategy: Hybrid, Rewrite: true}); err != nil {
			b.Fatal(err)
		}
	}
}
