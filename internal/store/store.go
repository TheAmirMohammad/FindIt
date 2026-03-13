// Package store is the catalog/index boundary. Postgres (FTS + pgvector) is the
// real implementation; Memory implements the same contract for tests, the offline
// evaluation and `STORE=memory` demos.
package store

import (
	"context"
	"errors"

	"github.com/amirmohammad/findit/internal/catalog"
)

// Hit is a scored item id. Higher Score is better for every retriever.
type Hit struct {
	ID    string  `json:"id"`
	Score float64 `json:"score"`
}

// ErrNotFound is returned when an item does not exist.
var ErrNotFound = errors.New("not found")

// Store is everything the search engine needs from persistence.
type Store interface {
	UpsertItems(ctx context.Context, items []catalog.Item) error
	// SetEmbedding is written by the Python batch job in production.
	SetEmbedding(ctx context.Context, id string, v []float32) error
	Get(ctx context.Context, ids []string) (map[string]catalog.Item, error)
	// Embedding returns (nil, nil) for an item that has no embedding yet (cold start).
	Embedding(ctx context.Context, id string) ([]float32, error)
	// Embeddings is the batch form of Embedding; ids without one are absent from the map.
	Embeddings(ctx context.Context, ids []string) (map[string][]float32, error)
	// Keyword is OR-semantics full text search over already-normalised terms.
	Keyword(ctx context.Context, terms []string, f catalog.Filters, limit int) ([]Hit, error)
	// Vector is cosine similarity; items without an embedding are skipped.
	Vector(ctx context.Context, v []float32, f catalog.Filters, limit int) ([]Hit, error)
	AddCoView(ctx context.Context, a, b string) error
	CoViewed(ctx context.Context, id string, limit int) ([]Hit, error)
	RecordView(ctx context.Context, id string) error
	Popular(ctx context.Context, limit int) ([]Hit, error)
	// Vocabulary maps normalised terms to document frequency (typo correction).
	Vocabulary(ctx context.Context) (map[string]int, error)
	Ping(ctx context.Context) error
}
