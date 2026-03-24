// Package api is the HTTP layer (Gin): search, similar, events, recommendations,
// explain, healthz and Prometheus metrics.
package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/amirmohammad/findit/internal/catalog"
	"github.com/amirmohammad/findit/internal/metrics"
	"github.com/amirmohammad/findit/internal/search"
	"github.com/amirmohammad/findit/internal/signals"
	"github.com/amirmohammad/findit/internal/store"
)

type Server struct {
	Eng *search.Engine
	St  store.Store
	Sig signals.Signals
	Log *slog.Logger
}

func (s *Server) Router() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), s.observe)
	r.GET("/healthz", s.healthz)
	r.GET("/metrics", gin.WrapH(promhttp.Handler()))
	r.GET("/search", s.search)
	r.GET("/items/:id/similar", s.similar)
	r.POST("/events", s.event)
	r.GET("/recommendations/:user", s.recs)
	r.GET("/debug/explain", s.explain)
	return r
}

func (s *Server) observe(c *gin.Context) {
	t := time.Now()
	c.Next()
	route := c.FullPath()
	if route == "" {
		route = "unmatched"
	}
	d := time.Since(t)
	metrics.HTTPRequests.WithLabelValues(route, strconv.Itoa(c.Writer.Status())).Inc()
	metrics.HTTPSeconds.WithLabelValues(route).Observe(d.Seconds())
	s.Log.Info("request", "method", c.Request.Method, "route", route, "status", c.Writer.Status(), "ms", float64(d.Microseconds())/1000)
}

func fail(c *gin.Context, code int, msg string) { c.JSON(code, gin.H{"error": msg}) }

func (s *Server) healthz(c *gin.Context) {
	ctx := c.Request.Context()
	st := gin.H{"postgres": "ok", "redis": "ok"}
	code := http.StatusOK
	if s.St.Ping(ctx) != nil {
		st["postgres"], code = "down", http.StatusServiceUnavailable
	}
	if s.Sig.Ping(ctx) != nil {
		st["redis"], code = "down", http.StatusServiceUnavailable
	}
	c.JSON(code, st)
}

func opts(c *gin.Context) (search.Options, catalog.Filters, bool) {
	o := search.Options{Rewrite: c.DefaultQuery("rewrite", "true") != "false", User: c.Query("user")}
	if st := c.Query("strategy"); st != "" {
		var ok bool
		if o.Strategy, ok = search.ParseStrategy(st); !ok {
			fail(c, 400, "strategy must be keyword|vector|hybrid|hybrid_personalized")
			return o, catalog.Filters{}, false
		}
	} else if o.User != "" {
		o.Strategy = search.Personalized
	}
	f, err := catalog.ParseFilters(c.Query("filters"))
	if err != nil {
		fail(c, 400, err.Error())
		return o, f, false
	}
	return o, f, true
}

func (s *Server) search(c *gin.Context) {
	q := c.Query("q")
	cursor := c.Query("cursor")
	if q == "" && cursor == "" {
		fail(c, 400, "q is required")
		return
	}
	o, f, ok := opts(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	limit = max(1, min(limit, 50))
	p, err := s.Eng.Search(c.Request.Context(), q, f, o, cursor, limit)
	switch {
	case errors.Is(err, signals.ErrExpired):
		fail(c, http.StatusGone, "cursor expired; repeat the query without cursor")
	case errors.Is(err, search.ErrBadCursor):
		fail(c, 400, err.Error())
	case errors.Is(err, search.ErrUnavailable):
		fail(c, 503, err.Error())
	case err != nil:
		s.Log.Error("search", "err", err)
		fail(c, 500, "internal error")
	default:
		c.JSON(200, p)
	}
}

func (s *Server) explain(c *gin.Context) {
	q := c.Query("q")
	if q == "" {
		fail(c, 400, "q is required")
		return
	}
	o, f, ok := opts(c)
	if !ok {
		return
	}
	rk, err := s.Eng.Rank(c.Request.Context(), q, f, o)
	if err != nil {
		fail(c, 503, err.Error())
		return
	}
	type row struct {
		Rank int `json:"rank"`
		search.Result
		Why string `json:"why"`
	}
	n := min(len(rk.Results), max(1, min(atoi(c.Query("limit"), 10), 50)))
	rows := make([]row, n)
	for i := 0; i < n; i++ {
		rows[i] = row{i + 1, rk.Results[i], rk.Results[i].Breakdown.Why()}
	}
	c.JSON(200, gin.H{"strategy": rk.Strategy, "rewrite": rk.Rewrite, "filters": rk.Filters, "degraded": rk.Degraded,
		"keyword_candidates": len(rk.Keyword), "vector_candidates": len(rk.Vector), "results": rows})
}

func atoi(s string, d int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return d
}

func (s *Server) similar(c *gin.Context) {
	recs, err := s.Eng.Similar(c.Request.Context(), c.Param("id"), max(1, min(atoi(c.Query("limit"), 10), 50)))
	if errors.Is(err, store.ErrNotFound) {
		fail(c, 404, "item not found")
		return
	}
	if err != nil {
		fail(c, 500, "internal error")
		return
	}
	c.JSON(200, gin.H{"results": recs})
}

func (s *Server) recs(c *gin.Context) {
	recs, err := s.Eng.ForUser(c.Request.Context(), c.Param("user"), max(1, min(atoi(c.Query("limit"), 10), 50)))
	if err != nil {
		fail(c, 500, "internal error")
		return
	}
	c.JSON(200, gin.H{"results": recs})
}

func (s *Server) event(c *gin.Context) {
	var e catalog.Event
	if err := c.ShouldBindJSON(&e); err != nil || e.User == "" || e.Item == "" || catalog.Weight(e.Type) == 0 {
		fail(c, 400, "need user, item, type in view|click|purchase")
		return
	}
	ctx := c.Request.Context()
	if m, err := s.St.Get(ctx, []string{e.Item}); err != nil {
		fail(c, 500, "internal error")
		return
	} else if len(m) == 0 {
		fail(c, 404, "item not found")
		return
	}
	if err := s.Sig.PushRecent(ctx, e.User, e.Item, e.Type); err != nil {
		fail(c, 503, "signals unavailable")
		return
	}
	if e.Session != "" {
		prior, err := s.Sig.SessionPush(ctx, e.Session, e.Item)
		if err == nil {
			for _, p := range prior {
				_ = s.St.AddCoView(ctx, p, e.Item)
			}
		}
	}
	_ = s.St.RecordView(ctx, e.Item)
	metrics.Events.WithLabelValues(e.Type).Inc()
	c.Status(http.StatusAccepted)
}
