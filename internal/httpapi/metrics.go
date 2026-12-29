package httpapi

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// These are the numbers that Prometheus will read from GET /metrics.
// promauto registers each metric in the default registry, so we do not have to do it by hand.
var (
	// A counter only goes up (it starts again from 0 when the app restarts).
	// Labels split one metric into many lines: one line per method + route + status.
	httpRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Number of HTTP requests, by method, route and status code.",
	}, []string{"method", "route", "status"})

	// A histogram counts how many requests were faster than 5 ms, 10 ms, 25 ms ...
	// From these buckets Prometheus can calculate percentiles (for example p95).
	httpRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "How long HTTP requests take, in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "route"})

	// A business metric: how many installments were paid.
	installmentsPaidTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "installments_paid_total",
		Help: "Number of installments that were paid successfully.",
	})
)
