package httpserver_test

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

	"github.com/labstack/echo/v5"

	"github.com/s-ikezawa/go-project-template/shared/httpserver"
)

// route は、POST /orders で動く処理。
type route func(c *echo.Context) error

// RegisterRoutes は、モジュールと同じように Group を使う。
func (r route) RegisterRoutes(e *echo.Echo) {
	noErrors := func(error) (int, string, bool) { return 0, "", false }
	e.Group("/orders", httpserver.MapErrors(noErrors)).POST("", echo.HandlerFunc(r))
}

func bind(c *echo.Context) error {
	var target struct{ ProductID string }
	return httpserver.BindJSON(c, &target)
}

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
			httpserver.New(slog.New(slog.DiscardHandler), route(bind)).ServeHTTP(rec, req)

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
	handler := httpserver.New(slog.New(slog.NewJSONHandler(&logs, nil)), route(func(*echo.Context) error { panic("boom") }))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/orders?token=secret", http.NoBody)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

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
	errConflict := errors.New("conflict")
	mapErrors := httpserver.MapErrors(func(err error) (int, string, bool) {
		return http.StatusConflict, "public", errors.Is(err, errConflict)
	})
	for want, handlerErr := range map[string]error{
		`"level":"INFO","msg":"request","method":"POST","path":"/orders","status":500`:  fmt.Errorf("save: %w", context.Canceled),
		`"level":"ERROR","msg":"request","method":"POST","path":"/orders","status":500`: errors.New("disk full"),
		`"level":"INFO","msg":"request","method":"POST","path":"/orders","status":409`:  fmt.Errorf("secret detail: %w", errConflict),
	} {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		var logs bytes.Buffer
		handler := httpserver.New(slog.New(slog.NewJSONHandler(&logs, nil)), route(mapErrors(func(*echo.Context) error { return handlerErr })))
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/orders", http.NoBody)
		req.Header.Set("X-Request-Id", strings.Repeat("x", 3000))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		// 元のエラーは、記録には残し、相手には見せない
		if got := logs.String(); !strings.Contains(got, want) || !strings.Contains(got, handlerErr.Error()) {
			t.Errorf("%v: ログ = %s, want %s", handlerErr, got, want)
		}
		if strings.Contains(rec.Body.String(), handlerErr.Error()) {
			t.Errorf("%v: 応答 = %s", handlerErr, rec.Body)
		}
		if logs.Len() > 1000 {
			t.Error("長すぎるリクエスト ID を記録した")
		}
	}
}

func TestRequestHasDeadline(t *testing.T) {
	var left time.Duration
	handler := httpserver.New(slog.New(slog.DiscardHandler), route(func(c *echo.Context) error {
		if deadline, ok := c.Request().Context().Deadline(); ok {
			left = time.Until(deadline)
		}
		return nil
	}))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/orders", http.NoBody)
	handler.ServeHTTP(httptest.NewRecorder(), req)
	if left <= 0 || left > httpserver.RequestTimeout {
		t.Errorf("期限までの時間 = %v, want 0 より長く %v 以下", left, httpserver.RequestTimeout)
	}
}

// routes は、道を登録するモジュール。
type routes func(e *echo.Echo)

func (r routes) RegisterRoutes(e *echo.Echo) { r(e) }

// 同じ道を2つのモジュールが登録したら、起動できないことを確かめる。
func TestOverlappingRoutesPanic(t *testing.T) {
	get := func(path string) routes { return func(e *echo.Echo) { e.GET(path, bind) } }
	for name, tt := range map[string]struct {
		first, second routes
		want          bool
	}{
		"同じ道":         {first: get("/items/:id"), second: get("/items/:id"), want: true},
		"名前だけ違う":      {first: get("/items/:id/x"), second: get("/items/:item_id/x"), want: true},
		"星のあとの名前が違う":  {first: get("/files/*"), second: get("/files/*path"), want: true},
		"先頭の斜線がない":    {first: get("items"), second: get("/items"), want: true},
		"先がすべてのメソッド":  {first: func(e *echo.Echo) { e.Any("/items", bind) }, second: get("/items"), want: true},
		"あとがすべてのメソッド": {first: get("/items"), second: func(e *echo.Echo) { e.Any("/items", bind) }, want: true},
		"メソッドが違う":     {first: get("/items"), second: func(e *echo.Echo) { e.POST("/items", bind) }},
		"決まった名前と番号":   {first: get("/items/:id"), second: get("/items/latest")},
		"続きが違う":       {first: get("/items/:id"), second: get("/items/:item_id/x")},
		"文字としてのコロン":   {first: get(`/items\:batch`), second: get(`/items\:search`)},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if got := recover() != nil; got != tt.want {
					t.Errorf("panic した = %v, want %v", got, tt.want)
				}
			}()
			httpserver.New(slog.New(slog.DiscardHandler), tt.first, tt.second)
		})
	}
}

type paramRoute func(c *echo.Context) error

func (r paramRoute) RegisterRoutes(e *echo.Echo) { e.GET("/items/:id", echo.HandlerFunc(r)) }

// 道に入れた番号を、相手が送ったとおりに1回だけ戻して読めることを確かめる。
func TestPathParamIsUnescapedOnce(t *testing.T) {
	for path, want := range map[string]string{
		"SKU%3A1": "SKU:1", "SKU:1": "SKU:1", "a%2Fb": "a/b", "a+b": "a+b", "a%2Bb": "a+b", "a%20b": "a b",
		"%E9%9D%B4%3A1": "靴:1", "%2541": "%41", "%2541%3A": "%41:",
	} {
		var got string
		handler := httpserver.New(slog.New(slog.DiscardHandler), paramRoute(func(c *echo.Context) error {
			got = c.Param("id")
			return nil
		}))
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/items/"+path, http.NoBody)
		handler.ServeHTTP(httptest.NewRecorder(), req)
		if got != want {
			t.Errorf("%s: Param() = %q, want %q", path, got, want)
		}
	}
}
