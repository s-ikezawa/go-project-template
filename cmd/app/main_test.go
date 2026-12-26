package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/s-ikezawa/go-project-template/shared/httpserver"
)

type orderResponse struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	UnitPrice int    `json:"unit_price"`
}

func post(t *testing.T, handler http.Handler, path, body string) (status int, order orderResponse) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if err := json.NewDecoder(rec.Body).Decode(&order); err != nil {
		t.Fatal(err)
	}
	return rec.Code, order
}

// 組み立てた全体で、在庫が足りなくなり、取り消すとまた注文できることを確かめる。
func TestOrderFlow(t *testing.T) {
	const all = `{"product_id":"sample","quantity":10}`
	a, err := newApp(newPriceServer(t), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	status, order := post(t, a.handler, "/orders", all)
	if status != http.StatusCreated || order.UnitPrice != 350 {
		t.Fatalf("注文: status = %d, 単価 %d, want %d, 単価 350", status, order.UnitPrice, http.StatusCreated)
	}
	if status, _ := post(t, a.handler, "/orders", all); status != http.StatusConflict {
		t.Errorf("在庫がないときの注文: status = %d, want %d", status, http.StatusConflict)
	}
	if status, got := post(t, a.handler, "/orders/"+order.ID+"/cancel", ""); status != http.StatusOK || got.Status != "canceled" {
		t.Errorf("取り消し: status = %d %q, want %d canceled", status, got.Status, http.StatusOK)
	}
	if status, _ := post(t, a.handler, "/orders", all); status != http.StatusCreated {
		t.Errorf("取り消したあとの注文: status = %d, want %d", status, http.StatusCreated)
	}
	if err := a.resume(t.Context()); err != nil {
		t.Error(err)
	}
	// 断った分と、取り消した分は、在庫を減らさない
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/stocks/sample", http.NoBody))
	if got, want := strings.TrimSpace(rec.Body.String()), `{"product_id":"sample","available":0}`; got != want {
		t.Errorf("在庫 = %s, want %s", got, want)
	}
}

// 受けている要求を終わらせてから止まることを確かめる。
func TestServeFinishesRequests(t *testing.T) {
	var lc net.ListenConfig
	listener, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() {
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cancel()
			// 新しい接続を受けなくなるまで、つまり停止が始まるまで待つ
			for conn, err := dial(r.Context(), listener); err == nil; conn, err = dial(r.Context(), listener) {
				if err := conn.Close(); err != nil {
					t.Error(err)
				}
			}
			w.WriteHeader(http.StatusTeapot)
		})
		served <- serve(ctx, listener, newServer(handler, slog.New(slog.DiscardHandler)))
	}()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+listener.Addr().String(), http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("受けていた要求が切られた: %v", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	if resp.StatusCode != http.StatusTeapot {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusTeapot)
	}
	if err := <-served; err != nil {
		t.Errorf("serve() error = %v, want nil", err)
	}
}

func dial(ctx context.Context, listener net.Listener) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "tcp", listener.Addr().String())
}

// newPriceServer は、いつも 350 円を返す価格サービスを立て、その URL を返す。
func newPriceServer(t *testing.T) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write([]byte(`{"unit_price":350}`)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestNewAppRejectsInvalidPriceURL(t *testing.T) {
	if _, err := newApp("localhost:8081", slog.New(slog.DiscardHandler)); err == nil {
		t.Error("newApp() error = nil, want エラー")
	}
}

func TestNewServerHasTimeouts(t *testing.T) {
	s := newServer(nil, slog.New(slog.DiscardHandler))
	if s.ReadHeaderTimeout == 0 || s.ReadTimeout == 0 || s.WriteTimeout == 0 || s.IdleTimeout == 0 {
		t.Errorf("時間の上限がない: %+v", s)
	}
	// 短いと、受けている要求を途中で切る
	if s.WriteTimeout <= httpserver.RequestTimeout || shutdownTimeout <= httpserver.RequestTimeout {
		t.Errorf("writeTimeout = %v, shutdownTimeout = %v, want どちらも %v より長い", s.WriteTimeout, shutdownTimeout, httpserver.RequestTimeout)
	}
}

func TestRepeat(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var logs bytes.Buffer
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		start := time.Now()
		var called []time.Duration
		repeat(ctx, time.Second, func(ctx context.Context) error {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("時間の上限がない")
			}
			called = append(called, time.Since(start))
			if len(called) == 3 {
				cancel()
			}
			return errors.New("failed")
		}, slog.New(slog.NewTextHandler(&logs, nil)))

		if want := []time.Duration{0, time.Second, 2 * time.Second}; !slices.Equal(called, want) {
			t.Errorf("動いた時刻 = %v, want %v", called, want)
		}
		// 止めたあとの3回目は、記録しない
		if got := strings.Count(logs.String(), "resume failed"); got != 2 {
			t.Errorf("記録した失敗 = %d, want 2", got)
		}
	})
}
