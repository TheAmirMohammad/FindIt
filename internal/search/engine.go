// Package search is the retrieval pipeline: query rewrite -> concurrent keyword and
// vector retrieval -> reciprocal-rank fusion -> optional personalization -> snapshot.
package search

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/amirmohammad/findit/internal/catalog"
	"github.com/amirmohammad/findit/internal/embed"
	"github.com/amirmohammad/findit/internal/metrics"
	"github.com/amirmohammad/findit/internal/query"
	"github.com/amirmohammad/findit/internal/signals"
	"github.com/amirmohammad/findit/internal/store"
)

type Strategy string

const (
	Keyword      Strategy = "keyword"
	Vector       Strategy = "vector"
	Hybrid       Strategy = "hybrid"
	Personalized Strategy = "hybrid_personalized"
)

func ParseStrategy(s string) (Strategy, bool) {
	switch Strategy(s) {
	case Keyword, Vector, Hybrid, Personalized:
		return Strategy(s), true
	}
	return "", false
}

var ErrUnavailable = errors.New("no retrieval component available")

type Config struct {
	Candidates   int           // per-retriever candidate depth
	RRFK         float64       // reciprocal-rank-fusion constant
	Lambda       float64       // personalization weight (same units as an RRF contribution)
	SnapshotSize int           // ranked results kept for paging
	SnapshotTTL  time.Duration // cache + cursor lifetime
	HistoryDepth int
}

func DefaultConfig() Config {
	return Config{Candidates: 100, RRFK: 60, Lambda: 0.03, SnapshotSize: 200, SnapshotTTL: 60 * time.Second, HistoryDepth: 10}
}

type Engine struct {
	st  store.Store
	sig signals.Signals
	emb embed.Embedder
	rw  *query.Rewriter
	cfg Config
}

func New(st store.Store, sig signals.Signals, emb embed.Embedder, rw *query.Rewriter, cfg Config) *Engine {
	return &Engine{st: st, sig: sig, emb: emb, rw: rw, cfg: cfg}
}

// SetRewriter swaps the rewriter (e.g. after a vocabulary refresh).
func (e *Engine) SetRewriter(rw *query.Rewriter) { e.rw = rw }

// Breakdown is the per-signal contribution to one result's final score.
type Breakdown struct {
	KeywordRank  int     `json:"keyword_rank,omitempty"` // 1-based, 0 = not retrieved
	KeywordScore float64 `json:"keyword_score,omitempty"`
	KeywordRRF   float64 `json:"keyword_rrf"`
	VectorRank   int     `json:"vector_rank,omitempty"`
	VectorScore  float64 `json:"vector_score,omitempty"`
	VectorRRF    float64 `json:"vector_rrf"`
	Personal     float64 `json:"personalization"`
	Final        float64 `json:"final"`
}

// Why renders the breakdown as one human line.
func (b Breakdown) Why() string {
	var p []string
	if b.KeywordRank > 0 {
		p = append(p, fmt.Sprintf("keyword rank %d (+%.4f)", b.KeywordRank, b.KeywordRRF))
	}
	if b.VectorRank > 0 {
		p = append(p, fmt.Sprintf("vector rank %d (+%.4f)", b.VectorRank, b.VectorRRF))
	}
	if b.Personal != 0 {
		p = append(p, fmt.Sprintf("personalization %+.4f", b.Personal))
	}
	return strings.Join(p, ", ") + fmt.Sprintf(" = %.4f", b.Final)
}

type Result struct {
	Item      catalog.Item `json:"item"`
	Breakdown Breakdown    `json:"scores"`
}

// Ranked is a complete ranking plus the evidence of how it was produced.
type Ranked struct {
	Strategy Strategy        `json:"strategy"`
	Rewrite  query.Rewritten `json:"rewrite"`
	Filters  catalog.Filters `json:"filters"`
	Degraded []string        `json:"degraded,omitempty"`
	Keyword  []store.Hit     `json:"keyword_candidates,omitempty"`
	Vector   []store.Hit     `json:"vector_candidates,omitempty"`
	Results  []Result        `json:"results"`
}

type Options struct {
	Strategy Strategy
	User     string
	Rewrite  bool // false = raw query, no typo/synonym/price handling (baseline)
}

func mergeFilters(explicit, inferred catalog.Filters) catalog.Filters {
	f := explicit
	if f.MaxCents == nil {
		f.MaxCents = inferred.MaxCents
	}
	if f.InStock == nil {
		f.InStock = inferred.InStock
	}
	return f
}

func timed(stage string, start time.Time) {
	metrics.StageSeconds.WithLabelValues(stage).Observe(time.Since(start).Seconds())
}

// Rank runs the pipeline without paging.
func (e *Engine) Rank(ctx context.Context, q string, explicit catalog.Filters, o Options) (*Ranked, error) {
	if o.Strategy == "" {
		o.Strategy = Hybrid
	}
	t0 := time.Now()
	var rw query.Rewritten
	if o.Rewrite {
		rw = e.rw.Rewrite(q)
	} else {
		rw = query.Raw(q)
	}
	f := mergeFilters(explicit, rw.Filters)
	rk := &Ranked{Strategy: o.Strategy, Rewrite: rw, Filters: f}
	timed("rewrite", t0)

	wantKW := o.Strategy != Vector
	wantVec := o.Strategy != Keyword
	var wg sync.WaitGroup
	var kwErr, vecErr error
	if wantKW {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer timed("keyword", time.Now())
			rk.Keyword, kwErr = e.st.Keyword(ctx, rw.Terms, f, e.cfg.Candidates)
		}()
	}
	if wantVec {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer timed("vector", time.Now())
			if rw.Text == "" {
				return
			}
			var v []float32
			if v, vecErr = e.emb.Embed(ctx, rw.Text); vecErr == nil {
				rk.Vector, vecErr = e.st.Vector(ctx, v, f, e.cfg.Candidates)
			}
		}()
	}
	wg.Wait()
	if kwErr != nil {
		rk.Degraded = append(rk.Degraded, "keyword")
		metrics.Degraded.WithLabelValues("keyword").Inc()
	}
	if vecErr != nil {
		rk.Degraded = append(rk.Degraded, "vector")
		metrics.Degraded.WithLabelValues("vector").Inc()
	}
	if (!wantKW || kwErr != nil) && (!wantVec || vecErr != nil) {
		return nil, fmt.Errorf("%w: keyword=%v vector=%v", ErrUnavailable, kwErr, vecErr)
	}

	t1 := time.Now()
	bd := map[string]*Breakdown{}
	get := func(id string) *Breakdown {
		if bd[id] == nil {
			bd[id] = &Breakdown{}
		}
		return bd[id]
	}
	for i, h := range rk.Keyword {
		b := get(h.ID)
		b.KeywordRank, b.KeywordScore, b.KeywordRRF = i+1, h.Score, 1/(e.cfg.RRFK+float64(i+1))
	}
	for i, h := range rk.Vector {
		b := get(h.ID)
		b.VectorRank, b.VectorScore, b.VectorRRF = i+1, h.Score, 1/(e.cfg.RRFK+float64(i+1))
	}
	ids := make([]string, 0, len(bd))
	for id, b := range bd {
		b.Final = b.KeywordRRF + b.VectorRRF
		ids = append(ids, id)
	}
	if o.Strategy == Personalized && o.User != "" {
		if err := e.personalize(ctx, o.User, ids, bd); err != nil {
			rk.Degraded = append(rk.Degraded, "personalization")
			metrics.Degraded.WithLabelValues("personalization").Inc()
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := bd[ids[i]].Final, bd[ids[j]].Final
		if a != b {
			return a > b
		}
		return ids[i] < ids[j]
	})
	items, err := e.st.Get(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if it, ok := items[id]; ok {
			rk.Results = append(rk.Results, Result{it, *bd[id]})
		}
	}
	timed("fuse", t1)
	return rk, nil
}

// personalize adds Lambda * cosine(candidate, user profile). The profile is the
// normalised sum of recent-item embeddings weighted by event type and recency.
// New users (no history) and items without embeddings get 0: cold start is a no-op.
func (e *Engine) personalize(ctx context.Context, user string, ids []string, bd map[string]*Breakdown) error {
	defer timed("personalize", time.Now())
	recent, err := e.sig.Recent(ctx, user, e.cfg.HistoryDepth)
	if err != nil || len(recent) == 0 {
		return err
	}
	profile := e.profileVec(ctx, recent)
	if profile == nil {
		return nil
	}
	cv, err := e.st.Embeddings(ctx, ids)
	if err != nil {
		return err
	}
	for id, v := range cv {
		b := bd[id]
		b.Personal = e.cfg.Lambda * float64(embed.Cosine(profile, v))
		b.Final += b.Personal
	}
	return nil
}

// Page is one slice of a stable (snapshotted) ranking.
type Page struct {
	Results    []Result        `json:"results"`
	Total      int             `json:"total"`
	NextCursor string          `json:"next_cursor,omitempty"`
	Degraded   []string        `json:"degraded,omitempty"`
	Rewrite    query.Rewritten `json:"-"`
	Cached     bool            `json:"cached"`
}

type snapshot struct {
	Results  []Result `json:"r"`
	Degraded []string `json:"d,omitempty"`
}

var ErrBadCursor = errors.New("bad cursor")

func cacheID(q string, f catalog.Filters, o Options) string {
	j, _ := json.Marshal([]any{q, f, o})
	s := sha256.Sum256(j)
	return hex.EncodeToString(s[:8])
}

func randID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Search returns one page. The first page ranks and stores a snapshot; the cursor
// pages through that frozen snapshot so rankings cannot shift between pages.
// Identical first-page requests within SnapshotTTL are served from the snapshot.
func (e *Engine) Search(ctx context.Context, q string, f catalog.Filters, o Options, cursor string, limit int) (*Page, error) {
	if cursor != "" {
		id, offStr, ok := strings.Cut(cursor, ".")
		off, err := strconv.Atoi(offStr)
		if !ok || err != nil || off < 0 {
			return nil, ErrBadCursor
		}
		s, err := e.load(ctx, id)
		if err != nil {
			return nil, err
		}
		return slice(s, id, off, limit, true), nil
	}
	if o.Strategy == "" {
		o.Strategy = Hybrid
	}
	id := cacheID(q, f, o)
	if s, err := e.load(ctx, id); err == nil {
		metrics.CacheResults.WithLabelValues("hit").Inc()
		return slice(s, id, 0, limit, true), nil
	}
	metrics.CacheResults.WithLabelValues("miss").Inc()
	rk, err := e.Rank(ctx, q, f, o)
	if err != nil {
		return nil, err
	}
	if len(rk.Results) > e.cfg.SnapshotSize {
		rk.Results = rk.Results[:e.cfg.SnapshotSize]
	}
	s := &snapshot{rk.Results, rk.Degraded}
	if len(rk.Degraded) > 0 {
		id = randID() // never serve a degraded ranking from the shared cache key
	}
	data, _ := json.Marshal(s)
	if err := e.sig.SaveSnapshot(ctx, id, data, e.cfg.SnapshotTTL); err != nil {
		return nil, err
	}
	p := slice(s, id, 0, limit, false)
	p.Rewrite = rk.Rewrite
	return p, nil
}

func (e *Engine) load(ctx context.Context, id string) (*snapshot, error) {
	b, err := e.sig.LoadSnapshot(ctx, id)
	if err != nil {
		return nil, err
	}
	var s snapshot
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func slice(s *snapshot, id string, off, limit int, cached bool) *Page {
	off = min(off, len(s.Results))
	end := min(off+limit, len(s.Results))
	p := &Page{Results: s.Results[off:end], Total: len(s.Results), Degraded: s.Degraded, Cached: cached}
	if end < len(s.Results) {
		p.NextCursor = fmt.Sprintf("%s.%d", id, end)
	}
	return p
}

// profileVec is the unit-normalised, event- and recency-weighted sum of the
// embeddings of recent items; nil if none has an embedding.
func (e *Engine) profileVec(ctx context.Context, recent []signals.Interaction) []float32 {
	hist := make([]string, len(recent))
	for i, r := range recent {
		hist[i] = r.Item
	}
	hv, err := e.st.Embeddings(ctx, hist)
	if err != nil {
		return nil
	}
	profile := make([]float32, embed.Dim)
	var any bool
	for i, r := range recent {
		if v, ok := hv[r.Item]; ok {
			w := float32(catalog.Weight(r.Type) * math.Pow(0.9, float64(i)))
			for d := range profile {
				profile[d] += w * v[d]
			}
			any = true
		}
	}
	if !any {
		return nil
	}
	var n float64
	for _, x := range profile {
		n += float64(x * x)
	}
	if n == 0 {
		return nil
	}
	n = math.Sqrt(n)
	for d := range profile {
		profile[d] /= float32(n)
	}
	return profile
}
