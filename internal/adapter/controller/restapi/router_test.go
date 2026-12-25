package restapi_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/s-ikezawa/go-project-template/internal/adapter/controller/restapi"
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
