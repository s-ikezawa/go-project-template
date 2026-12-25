package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func post(t *testing.T, handler http.Handler, path, body string) (status int, id, state string) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	var res struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	return rec.Code, res.ID, res.Status
}

// 組み立てた全体で、在庫が足りなくなり、取り消すとまた注文できることを確かめる。
func TestOrderFlow(t *testing.T) {
	const all = `{"product_id":"sample","quantity":10}`
	handler, err := newHandler("", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	status, id, _ := post(t, handler, "/orders", all)
	if status != http.StatusCreated {
		t.Fatalf("注文: status = %d, want %d", status, http.StatusCreated)
	}
	if status, _, _ := post(t, handler, "/orders", all); status != http.StatusConflict {
		t.Errorf("在庫がないときの注文: status = %d, want %d", status, http.StatusConflict)
	}
	if status, _, state := post(t, handler, "/orders/"+id+"/cancel", ""); status != http.StatusOK || state != "canceled" {
		t.Errorf("取り消し: status = %d %q, want %d canceled", status, state, http.StatusOK)
	}
	if status, _, _ := post(t, handler, "/orders", all); status != http.StatusCreated {
		t.Errorf("取り消したあとの注文: status = %d, want %d", status, http.StatusCreated)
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

func TestNewPrices(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write([]byte(`{"unit_price":350}`)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	for url, want := range map[string]int{"": 120, server.URL: 350} {
		prices, err := newPrices(url)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := prices.UnitPrice(t.Context(), "sample"); got != want || err != nil {
			t.Errorf("newPrices(%q): UnitPrice() = %d, %v, want %d", url, got, err, want)
		}
	}
}

func TestNewServerHasTimeouts(t *testing.T) {
	s := newServer(nil, slog.New(slog.DiscardHandler))
	if s.ReadHeaderTimeout == 0 || s.ReadTimeout == 0 || s.WriteTimeout == 0 || s.IdleTimeout == 0 {
		t.Errorf("時間の上限がない: %+v", s)
	}
}
