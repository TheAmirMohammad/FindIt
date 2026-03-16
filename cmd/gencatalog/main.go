// gencatalog writes the deterministic synthetic catalog and sessions to data/,
// and (with -golden) the cross-language embedding fixtures to testdata/.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"os"

	"github.com/amirmohammad/findit/internal/catalog"
	"github.com/amirmohammad/findit/internal/embed"
)

func main() {
	n := flag.Int("n", 3000, "items")
	seed := flag.Uint64("seed", 42, "seed")
	out := flag.String("out", "data", "output dir")
	golden := flag.Bool("golden", false, "write testdata/golden_embeddings.json")
	flag.Parse()
	items := catalog.Generate(*n, *seed)
	if err := catalog.WriteJSONL(*out+"/items.jsonl", items); err != nil {
		log.Fatal(err)
	}
	if err := catalog.WriteJSONL(*out+"/sessions.jsonl", catalog.GenerateSessions(items, 40, 25, *seed)); err != nil {
		log.Fatal(err)
	}
	if *golden {
		texts := []string{"red velvet sofa", "Nordvik black oak couch", "batteries & glasses (2-pack)", "jaket", "", "Ünïcode café table", "A wool jumper in grey finish by Marlow, made for daily wear."}
		var cases []map[string]any
		for _, t := range texts {
			cases = append(cases, map[string]any{"text": t, "vector": embed.HashVector(t)})
		}
		b, _ := json.Marshal(cases)
		if err := os.WriteFile("testdata/golden_embeddings.json", b, 0o644); err != nil {
			log.Fatal(err)
		}
	}
	log.Printf("wrote %d items", len(items))
}
