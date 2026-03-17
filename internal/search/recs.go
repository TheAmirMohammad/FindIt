package search

import (
	"context"
	"sort"

	"github.com/amirmohammad/findit/internal/catalog"
	"github.com/amirmohammad/findit/internal/store"
)

// Rec is a recommended item with the signal that produced it.
type Rec struct {
	Item   catalog.Item `json:"item"`
	Score  float64      `json:"score"`
	Source string       `json:"source"` // coview | similar | popular
}

// Similar fuses co-view counts and embedding neighbours of one item (RRF).
// Items without an embedding fall back to co-view only (cold start).
func (e *Engine) Similar(ctx context.Context, id string, limit int) ([]Rec, error) {
	vec, err := e.st.Embedding(ctx, id)
	if err != nil {
		return nil, err
	}
	return e.fuseRecs(ctx, []string{id}, vec, map[string]bool{id: true}, limit)
}

func (e *Engine) fuseRecs(ctx context.Context, seeds []string, vec []float32, exclude map[string]bool, limit int) ([]Rec, error) {
	score := map[string]float64{}
	src := map[string]string{}
	add := func(hs []store.Hit, name string) {
		i := 0
		for _, h := range hs {
			if exclude[h.ID] {
				continue
			}
			i++
			score[h.ID] += 1 / (e.cfg.RRFK + float64(i))
			if src[h.ID] == "" {
				src[h.ID] = name
			} else if src[h.ID] != name {
				src[h.ID] = "coview+similar"
			}
		}
	}
	for _, s := range seeds {
		co, err := e.st.CoViewed(ctx, s, 50)
		if err != nil {
			return nil, err
		}
		add(co, "coview")
	}
	if vec != nil {
		hs, err := e.st.Vector(ctx, vec, catalog.Filters{}, 50+len(exclude))
		if err == nil { // vector down: co-view still answers
			add(hs, "similar")
		}
	}
	return e.finish(ctx, score, src, limit)
}

func (e *Engine) finish(ctx context.Context, score map[string]float64, src map[string]string, limit int) ([]Rec, error) {
	ids := make([]string, 0, len(score))
	for id := range score {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if score[ids[i]] != score[ids[j]] {
			return score[ids[i]] > score[ids[j]]
		}
		return ids[i] < ids[j]
	})
	items, err := e.st.Get(ctx, ids)
	if err != nil {
		return nil, err
	}
	var out []Rec
	for _, id := range ids {
		if it, ok := items[id]; ok && it.InStock {
			out = append(out, Rec{it, score[id], src[id]})
			if len(out) == limit {
				break
			}
		}
	}
	return out, nil
}

// ForUser recommends from a user's recent items; new users get popular items.
func (e *Engine) ForUser(ctx context.Context, user string, limit int) ([]Rec, error) {
	recent, err := e.sig.Recent(ctx, user, e.cfg.HistoryDepth)
	if err != nil {
		return nil, err
	}
	if len(recent) > 0 {
		seen := map[string]bool{}
		var seeds []string
		for _, r := range recent {
			seen[r.Item] = true
			seeds = append(seeds, r.Item)
		}
		profile := e.profileVec(ctx, recent)
		recs, err := e.fuseRecs(ctx, seeds[:min(3, len(seeds))], profile, seen, limit)
		if err == nil && len(recs) > 0 {
			return recs, nil
		}
	}
	pop, err := e.st.Popular(ctx, limit*3)
	if err != nil {
		return nil, err
	}
	score, src := map[string]float64{}, map[string]string{}
	for i, h := range pop {
		score[h.ID], src[h.ID] = 1/(e.cfg.RRFK+float64(i+1)), "popular"
	}
	return e.finish(ctx, score, src, limit)
}
