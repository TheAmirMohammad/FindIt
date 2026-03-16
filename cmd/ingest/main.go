// ingest loads items.jsonl into Postgres and replays sessions.jsonl as events
// (co-view + popularity) so recommendations work out of the box. Embeddings are
// NOT computed here: the Python batch job owns that (see embedder/).
package main

import (
	"context"
	"flag"
	"log"
	"os"

	"github.com/amirmohammad/findit/internal/catalog"
	"github.com/amirmohammad/findit/internal/store"
)

func main() {
	dir := flag.String("data", "data", "dir with items.jsonl and sessions.jsonl")
	flag.Parse()
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://findit:findit@localhost:5432/findit"
	}
	pg, err := store.NewPostgres(ctx, url)
	if err != nil {
		log.Fatal(err)
	}
	defer pg.Close()
	if err := pg.Migrate(ctx); err != nil {
		log.Fatal(err)
	}
	items, err := catalog.ReadJSONL[catalog.Item](*dir + "/items.jsonl")
	if err != nil {
		log.Fatal(err)
	}
	for i := 0; i < len(items); i += 500 {
		if err := pg.UpsertItems(ctx, items[i:min(i+500, len(items))]); err != nil {
			log.Fatal(err)
		}
	}
	sessions, err := catalog.ReadJSONL[catalog.Session](*dir + "/sessions.jsonl")
	if err != nil {
		log.Fatal(err)
	}
	for _, s := range sessions {
		for i, it := range s.Items {
			_ = pg.RecordView(ctx, it)
			for _, p := range s.Items[:i] {
				if err := pg.AddCoView(ctx, p, it); err != nil {
					log.Fatal(err)
				}
			}
		}
	}
	log.Printf("ingested %d items, %d sessions", len(items), len(sessions))
}
