package restapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/s-ikezawa/go-project-template/internal/adapter/controller/restapi"
	"github.com/s-ikezawa/go-project-template/internal/domain"
	"github.com/s-ikezawa/go-project-template/internal/usecase"
)

func TestFrameworkErrors(t *testing.T) {
	tests := map[string]struct {
		method, path, contentType, body string
		want                            int
	}{
		"道がない":        {method: http.MethodGet, path: "/none", want: http.StatusNotFound},
		"メソッドが違う":     {method: http.MethodGet, path: "/orders", want: http.StatusMethodNotAllowed},
		"JSONと書いていない": {method: http.MethodPost, path: "/orders", contentType: "text/plain", body: "{}", want: http.StatusUnsupportedMediaType},
		"XMLは受けない": {
			method: http.MethodPost, path: "/orders", contentType: "application/xml",
			body: "<x><ProductID>p1</ProductID><Quantity>1</Quantity></x>", want: http.StatusUnsupportedMediaType,
		},
		"本文が大きすぎる": {
			method: http.MethodPost, path: "/orders", contentType: "application/json",
			body: `{"product_id":"` + strings.Repeat("x", 1<<20) + `"}`, want: http.StatusRequestEntityTooLarge,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", tt.contentType)
			rec := httptest.NewRecorder()
			restapi.New(nil, slog.New(slog.DiscardHandler)).ServeHTTP(rec, req)

			wantBody := `{"error":"` + http.StatusText(tt.want) + `"}`
			if got := strings.TrimSpace(rec.Body.String()); rec.Code != tt.want || got != wantBody {
				t.Errorf("応答 = %d %s, want %d %s", rec.Code, got, tt.want, wantBody)
			}
		})
	}
}

// panic しても 500 を返し、理由を1行だけ記録することを確かめる。
func TestPanicIsLoggedOnce(t *testing.T) {
	var logs bytes.Buffer
	orders := usecase.NewOrders(failingStore{}, fixedPrices(120), func() string { panic("boom") })
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, "/orders?token=secret", strings.NewReader(`{"product_id":"p1","quantity":1}`),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	restapi.New(orders, slog.New(slog.NewJSONHandler(&logs, nil))).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "boom") {
		t.Errorf("応答 = %d %s", rec.Code, rec.Body)
	}
	// 2行以上あると、Unmarshal が失敗する
	var entry struct {
		Level, Path, Error string
		Status             int
		RequestID          string `json:"request_id"`
	}
	if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
		t.Fatalf("ログ = %s: %v", &logs, err)
	}
	if entry.Level != "ERROR" || entry.Status != http.StatusInternalServerError || entry.Path != "/orders" ||
		!strings.Contains(entry.Error, "boom") {
		t.Errorf("ログ = %s", &logs)
	}
	if id := rec.Header().Get("X-Request-Id"); id == "" || id != entry.RequestID {
		t.Errorf("応答の番号 = %q, ログの番号 = %q", id, entry.RequestID)
	}
}

// 相手が切ったために中断した処理だけを INFO にし、ほかの失敗は ERROR にすることを確かめる。
func TestLogLevel(t *testing.T) {
	for want, storeErr := range map[string]error{
		`"level":"INFO","msg":"request","method":"POST","path":"/orders/o1/cancel","status":500`:  fmt.Errorf("save: %w", context.Canceled),
		`"level":"ERROR","msg":"request","method":"POST","path":"/orders/o1/cancel","status":500`: errors.New("disk full"),
		`"level":"INFO","msg":"request","method":"POST","path":"/orders/o1/cancel","status":409`:  domain.ErrAlreadyCanceled,
	} {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		var logs bytes.Buffer
		orders := usecase.NewOrders(failingStore{err: storeErr}, fixedPrices(120), func() string { return "o1" })
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/orders/o1/cancel", http.NoBody)
		req.Header.Set("X-Request-Id", strings.Repeat("x", 3000))
		restapi.New(orders, slog.New(slog.NewJSONHandler(&logs, nil))).ServeHTTP(httptest.NewRecorder(), req)

		if got := logs.String(); !strings.Contains(got, want) {
			t.Errorf("%v: ログ = %s, want %s", storeErr, got, want)
		}
		if logs.Len() > 1000 {
			t.Error("長すぎるリクエスト ID を記録した")
		}
	}
}

// deadlineStore は、受け取った ctx の期限までの時間を記録する保存先。
type deadlineStore struct{ left time.Duration }

func (s *deadlineStore) InTx(ctx context.Context, _ func(context.Context, usecase.Tx) error) error {
	if deadline, ok := ctx.Deadline(); ok {
		s.left = time.Until(deadline)
	}
	return nil
}

func TestRequestHasDeadline(t *testing.T) {
	store := &deadlineStore{}
	orders := usecase.NewOrders(store, fixedPrices(120), func() string { return "o1" })
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/orders/o1/cancel", http.NoBody)
	restapi.New(orders, slog.New(slog.DiscardHandler)).ServeHTTP(httptest.NewRecorder(), req)
	// サーバーの WriteTimeout は 30 秒、停止を待つ時間は 25 秒
	if store.left <= 0 || store.left > 25*time.Second {
		t.Errorf("期限までの時間 = %v, want 0 より長く 25 秒以下", store.left)
	}
}
