package restapi_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/s-ikezawa/go-project-template/internal/adapter/restapi"
	"github.com/s-ikezawa/go-project-template/internal/domain"
	"github.com/s-ikezawa/go-project-template/internal/usecase"
)

// failingStore は、いつも同じエラーを返す保存先。
type failingStore struct{ err error }

func (s failingStore) InTx(context.Context, func(context.Context, usecase.Tx) error) error {
	return s.err
}

func post(t *testing.T, storeErr error, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	orders := usecase.NewOrders(failingStore{err: storeErr}, func() string { return "o1" })
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	restapi.New(orders, slog.New(slog.DiscardHandler)).ServeHTTP(rec, req)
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
			wantBody: `{"id":"o1","product_id":"p1","quantity":2,"status":"placed"}`,
		},
		"JSONではない": {body: "{", want: http.StatusBadRequest, wantBody: `{"error":"invalid json"}`},
		"数が正しくない": {
			body: `{"product_id":"p1"}`, want: http.StatusBadRequest,
			wantBody: `{"error":"invalid order: quantity must be positive, got 0"}`,
		},
		"在庫が足りない": {
			body: valid, storeErr: domain.ErrInsufficientStock, want: http.StatusConflict,
			wantBody: `{"error":"place order: insufficient stock"}`,
		},
		"知らないエラーの中身は返さない": {
			body: valid, storeErr: errors.New("secret detail"), want: http.StatusInternalServerError,
			wantBody: `{"error":"internal server error"}`,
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
	tests := map[string]struct {
		storeErr error
		want     int
	}{
		"注文がない":  {storeErr: usecase.ErrNotFound, want: http.StatusNotFound},
		"取り消し済み": {storeErr: domain.ErrAlreadyCanceled, want: http.StatusConflict},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if rec := post(t, tt.storeErr, "/orders/o1/cancel", ""); rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}
