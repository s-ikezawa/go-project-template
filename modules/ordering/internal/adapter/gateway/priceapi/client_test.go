package priceapi_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/adapter/gateway/priceapi"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/usecase"
)

func newClient(t *testing.T, timeout time.Duration, handler http.HandlerFunc) *priceapi.Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := priceapi.New(server.URL+"/v1", timeout)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestUnitPrice(t *testing.T) {
	tests := map[string]struct {
		status int
		body   string
		want   int
		err    error
	}{
		"取得できた":   {status: http.StatusOK, body: `{"unit_price":120}`, want: 120},
		"0円":      {status: http.StatusOK, body: `{"unit_price":0}`},
		"商品がない":   {status: http.StatusNotFound, err: usecase.ErrNotFound},
		"相手の失敗":   {status: http.StatusInternalServerError, err: usecase.ErrUnavailable},
		"呼びすぎ":    {status: http.StatusTooManyRequests, err: usecase.ErrUnavailable},
		"壊れたJSON": {status: http.StatusOK, body: `{"unit_`, err: usecase.ErrUnavailable},
		"項目がない":   {status: http.StatusOK, body: `{}`, err: usecase.ErrUnavailable},
		"マイナスの価格": {status: http.StatusOK, body: `{"unit_price":-1}`, err: usecase.ErrUnavailable},
		"大きすぎる応答": {
			status: http.StatusOK, err: usecase.ErrUnavailable,
			body: `{"note":"` + strings.Repeat("x", 1<<20) + `","unit_price":120}`,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			client := newClient(t, time.Minute, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				if _, err := w.Write([]byte(tt.body)); err != nil {
					t.Log(err)
				}
			})
			got, err := client.UnitPrice(t.Context(), "p1")
			if got != tt.want || !errors.Is(err, tt.err) {
				t.Errorf("UnitPrice() = %d, %v, want %d, %v", got, err, tt.want, tt.err)
			}
		})
	}
}

func TestUnitPriceRequest(t *testing.T) {
	const productID = "a/../b?c=d&e"
	client := newClient(t, time.Minute, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/prices" || r.URL.Query().Get("product_id") != productID {
			t.Errorf("要求 = %s", r.URL)
		}
		w.WriteHeader(http.StatusNotFound)
	})
	if _, err := client.UnitPrice(t.Context(), productID); !errors.Is(err, usecase.ErrNotFound) {
		t.Errorf("UnitPrice() error = %v, want %v", err, usecase.ErrNotFound)
	}
}

func TestUnitPriceTimeout(t *testing.T) {
	client := newClient(t, 10*time.Millisecond, func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})
	if _, err := client.UnitPrice(t.Context(), "p1"); !errors.Is(err, usecase.ErrUnavailable) {
		t.Errorf("UnitPrice() error = %v, want %v", err, usecase.ErrUnavailable)
	}
}

func TestNewRejectsInvalidURL(t *testing.T) {
	for _, baseURL := range []string{"", "localhost:8081", "ftp://example.com", "http://", "http://%zz", withPassword("ftp", "h"), withPassword("http", "h:x")} {
		if _, err := priceapi.New(baseURL, time.Second); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("New(%q) error = %v", baseURL, err)
		}
	}
}

func TestUnitPriceUnauthorized(t *testing.T) {
	client := newClient(t, time.Minute, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
	if _, err := client.UnitPrice(t.Context(), "p1"); err == nil || errors.Is(err, usecase.ErrUnavailable) {
		t.Errorf("UnitPrice() error = %v, ErrUnavailable ではないエラーになるはず", err)
	}
}

func TestUnitPriceCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	client := newClient(t, time.Minute, func(_ http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
	})
	if _, err := client.UnitPrice(ctx, "p1"); !errors.Is(err, context.Canceled) {
		t.Errorf("UnitPrice() error = %v, want %v", err, context.Canceled)
	}
}

// 本文を読む途中で相手が切っても、中断とわかるエラーを返すことを確かめる。
func TestUnitPriceCanceledWhileReading(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	client := newClient(t, time.Minute, func(w http.ResponseWriter, r *http.Request) {
		if _, err := w.Write([]byte(`{"unit_price":`)); err != nil {
			t.Error(err)
		}
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
		}
		time.AfterFunc(50*time.Millisecond, cancel)
		<-r.Context().Done()
	})
	if _, err := client.UnitPrice(ctx, "p1"); !errors.Is(err, context.Canceled) {
		t.Errorf("UnitPrice() error = %v, want %v", err, context.Canceled)
	}
}

func withPassword(scheme, host string) string {
	u := url.URL{Scheme: scheme, Host: host, User: url.UserPassword("u", "secret")}
	return u.String()
}
