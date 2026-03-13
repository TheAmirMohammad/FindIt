package store

import (
	"context"
	"math"
	"sort"
	"sync"

	"github.com/amirmohammad/findit/internal/catalog"
	"github.com/amirmohammad/findit/internal/embed"
	"github.com/amirmohammad/findit/internal/textnorm"
)

type doc struct {
	item  catalog.Item
	tf    map[string]float64 // title terms weigh 3, description terms 1
	dlen  float64
	vec   []float32
	views int
}

// Memory is an exact, in-process Store. ponytail: keyword search scans every doc
// (O(N)); fine for the 3k-item demo/eval catalog, use Postgres beyond that.
type Memory struct {
	mu     sync.RWMutex
	docs   map[string]*doc
	order  []string
	df     map[string]int
	avgLen float64
	co     map[string]map[string]int
	// VectorErr, when set, makes Vector fail: tests use it for the degraded path.
	VectorErr error
}

func NewMemory() *Memory {
	return &Memory{docs: map[string]*doc{}, df: map[string]int{}, co: map[string]map[string]int{}}
}

func (m *Memory) UpsertItems(_ context.Context, items []catalog.Item) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, it := range items {
		if old, ok := m.docs[it.ID]; ok {
			for t := range old.tf {
				m.df[t]--
			}
			old.item = it
			m.index(old)
			continue
		}
		d := &doc{item: it}
		m.index(d)
		m.docs[it.ID] = d
		m.order = append(m.order, it.ID)
	}
	var total float64
	for _, d := range m.docs {
		total += d.dlen
	}
	m.avgLen = total / float64(len(m.docs))
	return nil
}

func (m *Memory) index(d *doc) {
	d.tf, d.dlen = map[string]float64{}, 0
	for _, t := range textnorm.Normalize(d.item.Title) {
		d.tf[t] += 3
		d.dlen += 3
	}
	for _, t := range textnorm.Normalize(d.item.Description) {
		d.tf[t]++
		d.dlen++
	}
	for t := range d.tf {
		m.df[t]++
	}
}

func (m *Memory) SetEmbedding(_ context.Context, id string, v []float32) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.docs[id]
	if !ok {
		return ErrNotFound
	}
	d.vec = v
	return nil
}

func (m *Memory) Get(_ context.Context, ids []string) (map[string]catalog.Item, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[string]catalog.Item, len(ids))
	for _, id := range ids {
		if d, ok := m.docs[id]; ok {
			out[id] = d.item
		}
	}
	return out, nil
}

func (m *Memory) Embedding(_ context.Context, id string) ([]float32, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.docs[id]
	if !ok {
		return nil, ErrNotFound
	}
	return d.vec, nil
}

func top(hits []Hit, limit int) []Hit {
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].ID < hits[j].ID
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// Keyword is BM25 (k1=1.2, b=0.75) over a title-weighted term-frequency field.
func (m *Memory) Keyword(_ context.Context, terms []string, f catalog.Filters, limit int) ([]Hit, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := float64(len(m.docs))
	var hits []Hit
	for _, id := range m.order {
		d := m.docs[id]
		var s float64
		for _, t := range terms {
			tf := d.tf[t]
			if tf == 0 {
				continue
			}
			df := float64(m.df[t])
			idf := math.Log(1 + (n-df+0.5)/(df+0.5))
			s += idf * tf * 2.2 / (tf + 1.2*(0.25+0.75*d.dlen/m.avgLen))
		}
		if s > 0 && f.Match(&d.item) {
			hits = append(hits, Hit{id, s})
		}
	}
	return top(hits, limit), nil
}

func (m *Memory) Vector(_ context.Context, v []float32, f catalog.Filters, limit int) ([]Hit, error) {
	if m.VectorErr != nil {
		return nil, m.VectorErr
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	var hits []Hit
	for _, id := range m.order {
		d := m.docs[id]
		if d.vec != nil && f.Match(&d.item) {
			hits = append(hits, Hit{id, float64(embed.Cosine(v, d.vec))})
		}
	}
	return top(hits, limit), nil
}

func (m *Memory) AddCoView(_ context.Context, a, b string) error {
	if a == b {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range [][2]string{{a, b}, {b, a}} {
		if m.co[p[0]] == nil {
			m.co[p[0]] = map[string]int{}
		}
		m.co[p[0]][p[1]]++
	}
	return nil
}

func (m *Memory) CoViewed(_ context.Context, id string, limit int) ([]Hit, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var hits []Hit
	for b, n := range m.co[id] {
		hits = append(hits, Hit{b, float64(n)})
	}
	return top(hits, limit), nil
}

func (m *Memory) RecordView(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if d, ok := m.docs[id]; ok {
		d.views++
		return nil
	}
	return ErrNotFound
}

func (m *Memory) Popular(_ context.Context, limit int) ([]Hit, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var hits []Hit
	for id, d := range m.docs {
		if d.views > 0 && d.item.InStock {
			hits = append(hits, Hit{id, float64(d.views)})
		}
	}
	return top(hits, limit), nil
}

func (m *Memory) Vocabulary(context.Context) (map[string]int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[string]int, len(m.df))
	for t, n := range m.df {
		if n > 0 {
			out[t] = n
		}
	}
	return out, nil
}

func (m *Memory) Ping(context.Context) error { return nil }

func (m *Memory) Embeddings(_ context.Context, ids []string) (map[string][]float32, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := map[string][]float32{}
	for _, id := range ids {
		if d, ok := m.docs[id]; ok && d.vec != nil {
			out[id] = d.vec
		}
	}
	return out, nil
}
