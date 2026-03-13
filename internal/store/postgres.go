package store

import (
	"context"
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/amirmohammad/findit/internal/catalog"
	"github.com/amirmohammad/findit/internal/textnorm"
)

//go:embed schema.sql
var schema string

// Postgres is the production Store: GIN full-text search + pgvector HNSW.
type Postgres struct{ pool *pgxpool.Pool }

func NewPostgres(ctx context.Context, url string) (*Postgres, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	return &Postgres{pool: pool}, nil
}

func (p *Postgres) Close() { p.pool.Close() }

// Migrate applies the (idempotent) schema.
func (p *Postgres) Migrate(ctx context.Context) error {
	_, err := p.pool.Exec(ctx, schema)
	return err
}

func (p *Postgres) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

func (p *Postgres) UpsertItems(ctx context.Context, items []catalog.Item) error {
	b := &pgx.Batch{}
	for _, it := range items {
		b.Queue(`INSERT INTO items (id,title,description,category,brand,price_cents,in_stock,created_at,title_norm,desc_norm)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
ON CONFLICT (id) DO UPDATE SET title=EXCLUDED.title, description=EXCLUDED.description, category=EXCLUDED.category,
  brand=EXCLUDED.brand, price_cents=EXCLUDED.price_cents, in_stock=EXCLUDED.in_stock,
  title_norm=EXCLUDED.title_norm, desc_norm=EXCLUDED.desc_norm,
  embedding = CASE WHEN items.title_norm = EXCLUDED.title_norm AND items.desc_norm = EXCLUDED.desc_norm THEN items.embedding END`,
			it.ID, it.Title, it.Description, it.Category, it.Brand, it.PriceCents, it.InStock, it.CreatedAt,
			strings.Join(textnorm.Normalize(it.Title), " "), strings.Join(textnorm.Normalize(it.Description), " "))
	}
	res := p.pool.SendBatch(ctx, b)
	defer res.Close()
	for range items {
		if _, err := res.Exec(); err != nil {
			return err
		}
	}
	return nil
}

func vecLiteral(v []float32) string {
	var sb strings.Builder
	sb.WriteByte('[')
	for i, x := range v {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(strconv.FormatFloat(float64(x), 'g', 8, 32))
	}
	sb.WriteByte(']')
	return sb.String()
}

func (p *Postgres) SetEmbedding(ctx context.Context, id string, v []float32) error {
	_, err := p.pool.Exec(ctx, `UPDATE items SET embedding=$2::vector WHERE id=$1`, id, vecLiteral(v))
	return err
}

func (p *Postgres) Get(ctx context.Context, ids []string) (map[string]catalog.Item, error) {
	rows, err := p.pool.Query(ctx, `SELECT id,title,description,category,brand,price_cents,in_stock,created_at FROM items WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]catalog.Item{}
	for rows.Next() {
		var it catalog.Item
		if err := rows.Scan(&it.ID, &it.Title, &it.Description, &it.Category, &it.Brand, &it.PriceCents, &it.InStock, &it.CreatedAt); err != nil {
			return nil, err
		}
		out[it.ID] = it
	}
	return out, rows.Err()
}

func (p *Postgres) Embedding(ctx context.Context, id string) ([]float32, error) {
	var s *string
	err := p.pool.QueryRow(ctx, `SELECT embedding::text FROM items WHERE id=$1`, id).Scan(&s)
	if err == pgx.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil || s == nil {
		return nil, err
	}
	parts := strings.Split(strings.Trim(*s, "[]"), ",")
	v := make([]float32, len(parts))
	for i, x := range parts {
		f, err := strconv.ParseFloat(x, 32)
		if err != nil {
			return nil, err
		}
		v[i] = float32(f)
	}
	return v, nil
}

// where appends filter predicates; args already holds the leading params.
func where(f catalog.Filters, args []any) (string, []any) {
	var cond []string
	add := func(format string, v any) {
		args = append(args, v)
		cond = append(cond, fmt.Sprintf(format, len(args)))
	}
	if len(f.Categories) > 0 {
		add("category = ANY($%d)", f.Categories)
	}
	if f.MinCents != nil {
		add("price_cents >= $%d", *f.MinCents)
	}
	if f.MaxCents != nil {
		add("price_cents <= $%d", *f.MaxCents)
	}
	if f.InStock != nil && *f.InStock {
		cond = append(cond, "in_stock")
	}
	if len(cond) == 0 {
		return "", args
	}
	return " AND " + strings.Join(cond, " AND "), args
}

func (p *Postgres) hits(ctx context.Context, sql string, args ...any) ([]Hit, error) {
	rows, err := p.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Hit
	for rows.Next() {
		var h Hit
		if err := rows.Scan(&h.ID, &h.Score); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (p *Postgres) Keyword(ctx context.Context, terms []string, f catalog.Filters, limit int) ([]Hit, error) {
	var safe []string
	for _, t := range terms { // terms are already [letters|digits]+ from textnorm, so they are tsquery-safe
		if t != "" {
			safe = append(safe, "'"+t+"'")
		}
	}
	if len(safe) == 0 {
		return nil, nil
	}
	w, args := where(f, []any{strings.Join(safe, " | "), limit})
	return p.hits(ctx, `SELECT id, ts_rank_cd(tsv, q)::float8 AS s FROM items, to_tsquery('simple',$1) q
WHERE tsv @@ q`+w+` ORDER BY s DESC, id LIMIT $2`, args...)
}

func (p *Postgres) Vector(ctx context.Context, v []float32, f catalog.Filters, limit int) ([]Hit, error) {
	w, args := where(f, []any{vecLiteral(v), limit})
	return p.hits(ctx, `SELECT id, (1 - (embedding <=> $1::vector))::float8 AS s FROM items
WHERE embedding IS NOT NULL`+w+` ORDER BY embedding <=> $1::vector LIMIT $2`, args...)
}

func (p *Postgres) AddCoView(ctx context.Context, a, b string) error {
	if a == b {
		return nil
	}
	_, err := p.pool.Exec(ctx, `INSERT INTO coview (a,b) VALUES ($1,$2),($2,$1) ON CONFLICT (a,b) DO UPDATE SET n = coview.n + 1`, a, b)
	return err
}

func (p *Postgres) CoViewed(ctx context.Context, id string, limit int) ([]Hit, error) {
	return p.hits(ctx, `SELECT b, n::float8 FROM coview WHERE a=$1 ORDER BY n DESC, b LIMIT $2`, id, limit)
}

func (p *Postgres) RecordView(ctx context.Context, id string) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO item_stats (item, views) VALUES ($1,1) ON CONFLICT (item) DO UPDATE SET views = item_stats.views + 1`, id)
	return err
}

func (p *Postgres) Popular(ctx context.Context, limit int) ([]Hit, error) {
	return p.hits(ctx, `SELECT s.item, s.views::float8 FROM item_stats s JOIN items i ON i.id = s.item
WHERE i.in_stock ORDER BY s.views DESC, s.item LIMIT $1`, limit)
}

// Vocabulary reads normalised text and counts document frequency in Go.
// ponytail: full scan at startup; use ts_stat or a materialised view past ~1M items.
func (p *Postgres) Vocabulary(ctx context.Context) (map[string]int, error) {
	rows, err := p.pool.Query(ctx, `SELECT title_norm || ' ' || desc_norm FROM items`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for _, t := range strings.Fields(s) {
			if !seen[t] {
				seen[t] = true
				out[t]++
			}
		}
	}
	return out, rows.Err()
}

func (p *Postgres) Embeddings(ctx context.Context, ids []string) (map[string][]float32, error) {
	rows, err := p.pool.Query(ctx, `SELECT id, embedding::text FROM items WHERE id = ANY($1) AND embedding IS NOT NULL`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]float32{}
	for rows.Next() {
		var id, s string
		if err := rows.Scan(&id, &s); err != nil {
			return nil, err
		}
		parts := strings.Split(strings.Trim(s, "[]"), ",")
		v := make([]float32, len(parts))
		for i, x := range parts {
			f, err := strconv.ParseFloat(x, 32)
			if err != nil {
				return nil, err
			}
			v[i] = float32(f)
		}
		out[id] = v
	}
	return out, rows.Err()
}
