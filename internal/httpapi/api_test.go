package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mehmetd7mir/installment-service/internal/installment"
)

// fakeStore is a store that does not use a database. We tell it what to answer.
// So these tests are fast and need no Postgres.
type fakeStore struct {
	createErr error
	payErr    error
	getErr    error
	pingErr   error
}

func (f fakeStore) Ping(context.Context) error { return f.pingErr }

func (f fakeStore) CreateOrder(_ context.Context, customerID string, amount int64, currency string, _ time.Time) (installment.Order, error) {
	if f.createErr != nil {
		return installment.Order{}, f.createErr
	}
	return installment.Order{ID: "11111111-1111-1111-1111-111111111111", CustomerID: customerID, AmountCents: amount, Currency: currency}, nil
}

func (f fakeStore) GetOrder(context.Context, string) (installment.Order, error) {
	return installment.Order{}, f.getErr
}

func (f fakeStore) ListOrdersByCustomer(context.Context, string) ([]installment.Order, error) {
	return []installment.Order{}, nil
}

func (f fakeStore) PayInstallment(context.Context, string) (installment.Installment, error) {
	if f.payErr != nil {
		return installment.Installment{}, f.payErr
	}
	return installment.Installment{Status: installment.StatusPaid}, nil
}

// send runs one request through the real router and returns the answer.
func send(store Store, method, path, body string) *httptest.ResponseRecorder {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil))) // keep the test output quiet
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	New(store).Routes().ServeHTTP(rec, req)
	return rec
}

func TestCreateOrder(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		createErr error
		want      int
	}{
		{name: "valid order", body: `{"customer_id":"c1","amount_cents":1001,"currency":"USD"}`, want: http.StatusCreated},
		{name: "broken json", body: `{not json`, want: http.StatusBadRequest},
		{name: "unknown field", body: `{"customer_id":"c1","amout_cents":1001,"currency":"USD"}`, want: http.StatusBadRequest},
		{name: "missing customer", body: `{"amount_cents":1001,"currency":"USD"}`, want: http.StatusBadRequest},
		{name: "lowercase currency", body: `{"customer_id":"c1","amount_cents":1001,"currency":"usd"}`, want: http.StatusBadRequest},
		{name: "amount too small", body: `{"customer_id":"c1","amount_cents":3,"currency":"USD"}`, createErr: installment.ErrAmountTooSmall, want: http.StatusBadRequest},
		{name: "database broken", body: `{"customer_id":"c1","amount_cents":1001,"currency":"USD"}`, createErr: errors.New("boom"), want: http.StatusInternalServerError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := send(fakeStore{createErr: tc.createErr}, "POST", "/orders", tc.body)
			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d (body: %s)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestPayInstallment(t *testing.T) {
	const validID = "22222222-2222-2222-2222-222222222222"

	tests := []struct {
		name   string
		path   string
		payErr error
		want   int
	}{
		{name: "paid now", path: "/installments/" + validID + "/pay", want: http.StatusOK},
		{name: "already paid", path: "/installments/" + validID + "/pay", payErr: installment.ErrAlreadyPaid, want: http.StatusConflict},
		{name: "not found", path: "/installments/" + validID + "/pay", payErr: installment.ErrNotFound, want: http.StatusNotFound},
		{name: "id is not a uuid", path: "/installments/abc/pay", want: http.StatusBadRequest},
		{name: "database broken", path: "/installments/" + validID + "/pay", payErr: errors.New("boom"), want: http.StatusInternalServerError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := send(fakeStore{payErr: tc.payErr}, "POST", tc.path, "")
			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d (body: %s)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestGetOrder(t *testing.T) {
	const validID = "33333333-3333-3333-3333-333333333333"

	tests := []struct {
		name   string
		path   string
		getErr error
		want   int
	}{
		{name: "found", path: "/orders/" + validID, want: http.StatusOK},
		{name: "not found", path: "/orders/" + validID, getErr: installment.ErrNotFound, want: http.StatusNotFound},
		{name: "id is not a uuid", path: "/orders/abc", want: http.StatusBadRequest},
		{name: "database broken", path: "/orders/" + validID, getErr: errors.New("boom"), want: http.StatusInternalServerError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := send(fakeStore{getErr: tc.getErr}, "GET", tc.path, "")
			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d (body: %s)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestListCustomerOrdersEmptyIsArray(t *testing.T) {
	rec := send(fakeStore{}, "GET", "/customers/nobody/orders", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	// [] and not null: clients can loop over it without a nil check.
	if got := strings.TrimSpace(rec.Body.String()); got != `{"orders":[]}` {
		t.Errorf("body = %s, want {\"orders\":[]}", got)
	}
}

func TestReadyz(t *testing.T) {
	if rec := send(fakeStore{}, "GET", "/readyz", ""); rec.Code != http.StatusOK {
		t.Errorf("database up: status = %d, want 200", rec.Code)
	}
	// If the database is down, Kubernetes must stop sending traffic to this pod: 503.
	rec := send(fakeStore{pingErr: errors.New("connection refused")}, "GET", "/readyz", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("database down: status = %d, want 503", rec.Code)
	}
}

// After some requests, /metrics must show them. This also proves the numbers are right.
func TestMetricsCountRequests(t *testing.T) {
	const id = "44444444-4444-4444-4444-444444444444"
	send(fakeStore{}, "POST", "/installments/"+id+"/pay", "")                                   // 200
	send(fakeStore{payErr: installment.ErrAlreadyPaid}, "POST", "/installments/"+id+"/pay", "") // 409
	send(fakeStore{}, "GET", "/nothing-here", "")                                               // 404 from the router

	body := send(fakeStore{}, "GET", "/metrics", "").Body.String()

	// The route label is the pattern, not the real path with the uuid.
	for _, want := range []string{
		`http_requests_total{method="POST",route="POST /installments/{id}/pay",status="200"}`,
		`http_requests_total{method="POST",route="POST /installments/{id}/pay",status="409"}`,
		`http_requests_total{method="GET",route="unmatched",status="404"}`,
		`http_request_duration_seconds_bucket{method="POST",route="POST /installments/{id}/pay",le="0.005"}`,
		`installments_paid_total`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/metrics does not contain %s", want)
		}
	}
	if strings.Contains(body, id) {
		t.Error("/metrics contains the real uuid: the route label must be the pattern")
	}
}
