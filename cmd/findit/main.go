// findit is the search API server. STORE=memory runs fully in-process (demo/dev).
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/amirmohammad/findit/internal/api"
	"github.com/amirmohammad/findit/internal/catalog"
	"github.com/amirmohammad/findit/internal/embed"
	"github.com/amirmohammad/findit/internal/query"
	"github.com/amirmohammad/findit/internal/search"
	"github.com/amirmohammad/findit/internal/signals"
	"github.com/amirmohammad/findit/internal/store"
)

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx := context.Background()
	var (
		st  store.Store
		sig signals.Signals
		eng *search.Engine
	)
	if env("STORE", "postgres") == "memory" {
		items, err := catalog.ReadJSONL[catalog.Item](env("CATALOG", "data/items.jsonl"))
		if err != nil {
			log.Error("catalog", "err", err)
			os.Exit(1)
		}
		var m *store.Memory
		var sm *signals.Memory
		eng, m, sm = search.Demo(items)
		st, sig = m, sm
	} else {
		pg, err := store.NewPostgres(ctx, env("DATABASE_URL", "postgres://findit:findit@localhost:5432/findit"))
		if err == nil {
			err = pg.Migrate(ctx)
		}
		if err != nil {
			log.Error("postgres", "err", err)
			os.Exit(1)
		}
		rd, err := signals.NewRedis(env("REDIS_URL", "redis://localhost:6379/0"))
		if err != nil {
			log.Error("redis", "err", err)
			os.Exit(1)
		}
		voc, err := pg.Vocabulary(ctx)
		if err != nil {
			log.Error("vocabulary", "err", err)
			os.Exit(1)
		}
		st, sig = pg, rd
		eng = search.New(pg, rd, embed.Hash{}, query.New(voc, catalog.SynonymGroups()), search.DefaultConfig())
		go func() { // refresh typo vocabulary as the catalog changes
			for range time.Tick(5 * time.Minute) {
				if v, err := pg.Vocabulary(ctx); err == nil {
					eng.SetRewriter(query.New(v, catalog.SynonymGroups()))
				}
			}
		}()
	}
	srv := &http.Server{Addr: ":" + env("PORT", "8080"), Handler: (&api.Server{Eng: eng, St: st, Sig: sig, Log: log}).Router(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Info("listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			log.Error("serve", "err", err)
			os.Exit(1)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	c, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(c)
}
