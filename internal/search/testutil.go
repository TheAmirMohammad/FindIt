package search

import (
	"context"

	"github.com/amirmohammad/findit/internal/catalog"
	"github.com/amirmohammad/findit/internal/embed"
	"github.com/amirmohammad/findit/internal/query"
	"github.com/amirmohammad/findit/internal/signals"
	"github.com/amirmohammad/findit/internal/store"
)

// Demo builds a fully in-memory engine over items (embeddings computed with the
// offline hash embedder). Used by tests, the eval and `STORE=memory` runs.
func Demo(items []catalog.Item) (*Engine, *store.Memory, *signals.Memory) {
	st, sg := store.NewMemory(), signals.NewMemory()
	ctx := context.Background()
	_ = st.UpsertItems(ctx, items)
	for _, it := range items {
		_ = st.SetEmbedding(ctx, it.ID, embed.HashVector(it.Title+" "+it.Description))
	}
	voc, _ := st.Vocabulary(ctx)
	return New(st, sg, embed.Hash{}, query.New(voc, catalog.SynonymGroups()), DefaultConfig()), st, sg
}
