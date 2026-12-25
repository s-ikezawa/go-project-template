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

func post(t *testing.T, handler http.Handler, path, body string) (status int, id string) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	var res struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	return rec.Code, res.ID
}

// 組み立てた全体で、在庫が足りなくなり、取り消すとまた注文できることを確かめる。
func TestOrderFlow(t *testing.T) {
	const all = `{"product_id":"sample","quantity":10}`
	handler, err := newHandler("", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	status, id := post(t, handler, "/orders", all)
	if status != http.StatusCreated {
		t.Fatalf("注文: status = %d, want %d", status, http.StatusCreated)
	}
	if status, _ := post(t, handler, "/orders", all); status != http.StatusConflict {
		t.Errorf("在庫がないときの注文: status = %d, want %d", status, http.StatusConflict)
	}
	if status, _ := post(t, handler, "/orders/"+id+"/cancel", ""); status != http.StatusOK {
		t.Errorf("取り消し: status = %d, want %d", status, http.StatusOK)
	}
	if status, _ := post(t, handler, "/orders", all); status != http.StatusCreated {
		t.Errorf("取り消したあとの注文: status = %d, want %d", status, http.StatusCreated)
	}
}

func TestServeStopsWithContext(t *testing.T) {
	var lc net.ListenConfig
	listener, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := serve(ctx, listener, http.NotFoundHandler()); err != nil {
		t.Errorf("serve() error = %v, want nil", err)
	}
}
