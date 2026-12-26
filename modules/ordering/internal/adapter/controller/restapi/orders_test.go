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

// failingStore は、いつも同じエラーを返す保存先。
type failingStore struct{ err error }

func (s failingStore) InTx(context.Context, func(context.Context, usecase.Tx) error) error {
	return s.err
}

// sdkError は、相手のサービスの状態を持つエラー。
type sdkError struct{}

func (sdkError) Error() string   { return "secret detail" }
func (sdkError) StatusCode() int { return http.StatusForbidden }

// fixedPrices は、どの商品にも同じ単価を返す。
type fixedPrices int

func (p fixedPrices) UnitPrice(context.Context, string) (int, error) { return int(p), nil }

func post(t *testing.T, storeErr error, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	orders := usecase.NewOrders(failingStore{err: storeErr}, fixedPrices(120), func() string { return "o1" })
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	httpserver.New(slog.New(slog.DiscardHandler), restapi.New(orders)).ServeHTTP(rec, req)
	return rec
}

func TestPlace(t *testing.T) {
	const valid = `{"product_id":"p1","quantity":2}`
	tests := map[string]struct {
		body     string
		storeErr error
		want     int
		wantBody string
	}{
		"作れた": {
			body: valid, want: http.StatusCreated,
			wantBody: `{"id":"o1","product_id":"p1","quantity":2,"unit_price":120,"status":"placed"}`,
		},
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
