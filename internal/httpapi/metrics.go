package httpapi

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Numbers that Prometheus reads from /metrics.
var (
	// counter: only goes up. Labels give one series per method/route/status.
	httpRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Number of HTTP requests, by method, route and status code.",
	}, []string{"method", "route", "status"})

	// histogram: request counts per duration bucket, used for percentiles like p95.
	httpRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "How long HTTP requests take, in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "route"})

	// business metric: paid installments
	installmentsPaidTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "installments_paid_total",
		Help: "Number of installments that were paid successfully.",
	})
)
