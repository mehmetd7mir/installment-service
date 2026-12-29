package httpapi

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"
)

// statusRecorder remembers the status code, because http.ResponseWriter cannot tell it later.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// logRequests writes one JSON log line per request and updates the Prometheus metrics.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		elapsed := time.Since(start)

		// The label "route" must be the PATTERN ("GET /orders/{id}"), not the real path
		// ("/orders/9f1c..."). A real path is different for every order, and Prometheus
		// would create a new line for each one and run out of memory.
		route := r.Pattern // the router fills it in after routing
		if route == "" {
			route = "unmatched" // no route matched (404 from the router)
		}
		status := strconv.Itoa(rec.status) // labels are text, so 201 becomes "201"

		httpRequestsTotal.WithLabelValues(r.Method, route, status).Inc()
		httpRequestDuration.WithLabelValues(r.Method, route).Observe(elapsed.Seconds())

		slog.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", elapsed.Milliseconds(),
		)
	})
}
