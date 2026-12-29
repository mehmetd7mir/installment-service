// Package httpapi holds the HTTP handlers. It knows nothing about SQL.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/mehmetd7mir/installment-service/internal/installment"
)

// Store is what the handlers need from the database layer.
// It is defined here, where it is used, so tests can give the handlers a fake store.
type Store interface {
	Ping(ctx context.Context) error
	CreateOrder(ctx context.Context, customerID string, amountCents int64, currency string, today time.Time) (installment.Order, error)
	GetOrder(ctx context.Context, id string) (installment.Order, error)
	ListOrdersByCustomer(ctx context.Context, customerID string) ([]installment.Order, error)
	PayInstallment(ctx context.Context, id string) (installment.Installment, error)
}

type API struct {
	store Store
	now   func() time.Time // a field, so tests can fix the date
}

func New(store Store) *API {
	return &API{store: store, now: time.Now}
}

// Routes connects "METHOD /path" to a handler function (Go 1.22 syntax).
// {id} in the path can be read with r.PathValue("id").
func (a *API) Routes() http.Handler {
	mux := http.NewServeMux()

	// Liveness: "is the process alive?" Kubernetes restarts the pod if this fails.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// Readiness: "can you take traffic?" Needs the database. If not, Kubernetes sends no requests here.
	mux.HandleFunc("GET /readyz", a.readyz)

	// Prometheus visits this address every few seconds and reads all the numbers.
	mux.Handle("GET /metrics", promhttp.Handler())

	mux.HandleFunc("POST /orders", a.createOrder)
	mux.HandleFunc("GET /orders/{id}", a.getOrder)
	mux.HandleFunc("GET /customers/{id}/orders", a.listCustomerOrders)
	mux.HandleFunc("POST /installments/{id}/pay", a.payInstallment)

	return logRequests(mux)
}

type createOrderRequest struct {
	CustomerID  string `json:"customer_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
}

var (
	currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)
	uuidRe     = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// createOrder is the EXAMPLE handler. Read it from top to bottom:
// read JSON -> check the input (400) -> call the store -> write JSON (201).
func (a *API) createOrder(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // read at most 1 MB
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields() // a typo like "amout_cents" is an error, not silently ignored

	var req createOrderRequest
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "body must be valid JSON with customer_id, amount_cents, currency")
		return
	}
	if strings.TrimSpace(req.CustomerID) == "" {
		writeError(w, http.StatusBadRequest, "customer_id is required")
		return
	}
	if !currencyRe.MatchString(req.Currency) {
		writeError(w, http.StatusBadRequest, "currency must be 3 capital letters, for example USD")
		return
	}

	order, err := a.store.CreateOrder(r.Context(), req.CustomerID, req.AmountCents, req.Currency, a.now().UTC())
	if errors.Is(err, installment.ErrAmountTooSmall) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, order)
}

func (a *API) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second) // do not wait for ever
	defer cancel()
	if err := a.store.Ping(ctx); err != nil {
		slog.Warn("readyz: database not reachable", "err", err)
		writeError(w, http.StatusServiceUnavailable, "database not reachable")
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

// getOrder: 200 with the order, 404 if it does not exist, 400 if the id is not a UUID.
func (a *API) getOrder(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidRe.MatchString(id) {
		writeError(w, http.StatusBadRequest, "order id must be a UUID")
		return
	}
	order, err := a.store.GetOrder(r.Context(), id)
	if errors.Is(err, installment.ErrNotFound) {
		writeError(w, http.StatusNotFound, "order not found")
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, order)
}

// listCustomerOrders: always 200. A customer with no orders gets {"orders": []}.
func (a *API) listCustomerOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := a.store.ListOrdersByCustomer(r.Context(), r.PathValue("id"))
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": orders})
}

// payInstallment: 200 paid now, 404 no such installment, 409 already paid.
func (a *API) payInstallment(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidRe.MatchString(id) {
		writeError(w, http.StatusBadRequest, "installment id must be a UUID")
		return
	}

	in, err := a.store.PayInstallment(r.Context(), id)

	switch {
	case errors.Is(err, installment.ErrNotFound):
		writeError(w, http.StatusNotFound, "installment not found")
	case errors.Is(err, installment.ErrAlreadyPaid):
		writeError(w, http.StatusConflict, "installment already paid")
	case err != nil:
		serverError(w, r, err)
	default:
		installmentsPaidTotal.Inc() // a business number: one more installment was paid
		writeJSON(w, http.StatusOK, in)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write response", "err", err)
	}
}

// Every error answer has the same JSON shape: {"error": "message"}.
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// serverError logs the real reason, but tells the client nothing about our insides.
func serverError(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}
