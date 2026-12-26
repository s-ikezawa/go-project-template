package restapi_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/adapter/controller/restapi"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/domain"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/usecase"
	"github.com/s-ikezawa/go-project-template/shared/httpserver"
)

// failingStore は、いつも同じエラーを返す保存先。エラーがなければ、保存したことにする。
type failingStore struct {
	usecase.Store

	err error
}

func (s failingStore) InTx(context.Context, func(context.Context, usecase.Tx) error) error {
	return s.err
}

func (s failingStore) ReadOrder(context.Context, string) (domain.Order, error) {
	return domain.Order{}, s.err
}

// sdkError は、相手のサービスの状態を持つエラー。
type sdkError struct{}

func (sdkError) Error() string   { return "secret detail" }
func (sdkError) StatusCode() int { return http.StatusForbidden }

// fixedPrices は、どの商品にも同じ単価を返す。
type fixedPrices int

func (p fixedPrices) UnitPrice(context.Context, string) (int, error) { return int(p), nil }

// fakeInventory は、いつも同じ答えを返す在庫。
type fakeInventory struct{ err error }

func (i fakeInventory) Reserve(context.Context, string, string, int) error { return i.err }
func (i fakeInventory) Release(context.Context, string) error              { return i.err }

// newHandler は、メモリに保存する注文の API を作る。
func newHandler(store usecase.Store, inventoryErr error) http.Handler {
	logger := slog.New(slog.DiscardHandler)
	return httpserver.New(logger, restapi.New(usecase.NewOrders(usecase.Deps{
		Store: store, Prices: fixedPrices(120), Inventory: fakeInventory{err: inventoryErr},
		NewID: func() string { return "o1" }, Logger: logger,
	})))
}

func request(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func post(t *testing.T, storeErr error, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	return request(t, newHandler(failingStore{err: storeErr}, nil), http.MethodPost, path, body)
}

// oneOrder は、1つの注文だけを持つ保存先。
type oneOrder struct {
	usecase.Store

	order domain.Order
}

func (s *oneOrder) InTx(ctx context.Context, fn func(context.Context, usecase.Tx) error) error {
	return fn(ctx, s)
}
func (s *oneOrder) Order(context.Context, string) (domain.Order, error)     { return s.order, nil }
func (s *oneOrder) ReadOrder(context.Context, string) (domain.Order, error) { return s.order, nil }
func (s *oneOrder) SaveOrder(_ context.Context, order domain.Order) error {
	s.order = order
	return nil
}

// 終わった注文は 201 と 200 を、まだ途中の注文は 202 を返すことを確かめる。
func TestStatus(t *testing.T) {
	const placeBody = `{"product_id":"p1","quantity":2}`
	store := &oneOrder{}
	working, broken := newHandler(store, nil), newHandler(store, errors.New("inventory down"))
	for _, step := range []struct {
		handler            http.Handler
		method, path, body string
		status             int
		want               string
	}{
		{handler: broken, method: http.MethodPost, path: "/orders", body: placeBody, status: http.StatusAccepted, want: "pending"},
		{handler: working, method: http.MethodPost, path: "/orders/o1/cancel", status: http.StatusConflict, want: "order not confirmed"},
		{handler: working, method: http.MethodPost, path: "/orders", body: placeBody, status: http.StatusCreated, want: "confirmed"},
		{handler: working, method: http.MethodGet, path: "/orders/o1", status: http.StatusOK, want: "confirmed"},
		{handler: broken, method: http.MethodPost, path: "/orders/o1/cancel", status: http.StatusAccepted, want: "canceling"},
		{handler: working, method: http.MethodGet, path: "/orders/o1", status: http.StatusOK, want: "canceling"},
		{handler: working, method: http.MethodPost, path: "/orders/o1/cancel", status: http.StatusConflict, want: "order already canceled"},
	} {
		rec := request(t, step.handler, step.method, step.path, step.body)
		if rec.Code != step.status || !strings.Contains(rec.Body.String(), `"`+step.want+`"`) {
			t.Errorf("%s %s = %d %s, want %d %s", step.method, step.path, rec.Code, rec.Body, step.status, step.want)
		}
	}
}

func TestPlace(t *testing.T) {
	const valid = `{"product_id":"p1","quantity":2}`
	tests := map[string]struct {
		body     string
		storeErr error
		want     int
		wantBody string
	}{
		"JSONではない": {body: "{", want: http.StatusBadRequest, wantBody: `{"error":"Bad Request"}`},
		"数が正しくない": {
			body: `{"product_id":"p1"}`, want: http.StatusBadRequest,
			wantBody: `{"error":"invalid order: quantity must be positive, got 0"}`,
		},
		"在庫が足りない": {
			body: valid, storeErr: fmt.Errorf("secret detail: %w", domain.ErrInsufficientStock), want: http.StatusConflict,
			wantBody: `{"error":"insufficient stock"}`,
		},
		"外部のサービスの失敗の中身は返さない": {
			body: valid, storeErr: fmt.Errorf("%w: secret detail", usecase.ErrUnavailable), want: http.StatusServiceUnavailable,
			wantBody: `{"error":"service unavailable"}`,
		},
		"知らないエラーの中身は返さない": {
			body: valid, storeErr: errors.New("secret detail"), want: http.StatusInternalServerError,
			wantBody: `{"error":"Internal Server Error"}`,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			rec := post(t, tt.storeErr, "/orders", tt.body)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tt.wantBody {
				t.Errorf("body = %s, want %s", got, tt.wantBody)
			}
		})
	}
}

func TestCancelErrors(t *testing.T) {
	_, invalid := domain.NewItem("", 1)
	tests := map[string]struct {
		storeErr error
		want     int
		wantBody string
	}{
		"注文がない": {
			storeErr: fmt.Errorf("%w: secret detail", usecase.ErrNotFound), want: http.StatusNotFound,
			wantBody: `{"error":"not found"}`,
		},
		"取り消し済み": {
			storeErr: domain.ErrAlreadyCanceled, want: http.StatusConflict,
			wantBody: `{"error":"order already canceled"}`,
		},
		"理由だけを見せる": {
			storeErr: fmt.Errorf("secret detail: %w", invalid), want: http.StatusBadRequest,
			wantBody: `{"error":"invalid order: product id is required"}`,
		},
		"時間切れ": {
			storeErr: context.DeadlineExceeded, want: http.StatusServiceUnavailable,
			wantBody: `{"error":"Service Unavailable"}`,
		},
		"相手のサービスの状態は返さない": {
			storeErr: sdkError{}, want: http.StatusInternalServerError,
			wantBody: `{"error":"Internal Server Error"}`,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			rec := post(t, tt.storeErr, "/orders/o1/cancel", "")
			if got := strings.TrimSpace(rec.Body.String()); rec.Code != tt.want || got != tt.wantBody {
				t.Errorf("応答 = %d %s, want %d %s", rec.Code, got, tt.want, tt.wantBody)
			}
		})
	}
}
