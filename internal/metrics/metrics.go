// Package metrics declares the Prometheus collectors (default registry).
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	HTTPRequests = promauto.NewCounterVec(prometheus.CounterOpts{Name: "findit_http_requests_total", Help: "HTTP requests."}, []string{"route", "code"})
	HTTPSeconds  = promauto.NewHistogramVec(prometheus.HistogramOpts{Name: "findit_http_request_seconds", Help: "HTTP latency.", Buckets: prometheus.ExponentialBuckets(0.0005, 2, 14)}, []string{"route"})
	StageSeconds = promauto.NewHistogramVec(prometheus.HistogramOpts{Name: "findit_stage_seconds", Help: "Search pipeline stage latency.", Buckets: prometheus.ExponentialBuckets(0.0002, 2, 14)}, []string{"stage"})
	Degraded     = promauto.NewCounterVec(prometheus.CounterOpts{Name: "findit_degraded_total", Help: "Responses served without a component."}, []string{"component"})
	CacheResults = promauto.NewCounterVec(prometheus.CounterOpts{Name: "findit_result_cache_total", Help: "Result snapshot cache lookups."}, []string{"result"})
	Events       = promauto.NewCounterVec(prometheus.CounterOpts{Name: "findit_events_total", Help: "Recorded events."}, []string{"type"})
)
