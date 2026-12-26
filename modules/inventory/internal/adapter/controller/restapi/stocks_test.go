package restapi_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/adapter/controller/restapi"
	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/domain"
	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/usecase"
	"github.com/s-ikezawa/go-project-template/shared/httpserver"
)

// oneStock は、1つの在庫だけを読める保存先。
type oneStock struct {
	usecase.Store

	stock domain.Stock
}

func (s oneStock) ReadStock(_ context.Context, productID string) (domain.Stock, error) {
	if productID != s.stock.ProductID() {
		return domain.Stock{}, usecase.ErrNotFound
	}
	return s.stock, nil
}

func TestFind(t *testing.T) {
	stock, err := domain.NewStock("p1", 3)
	if err != nil {
		t.Fatal(err)
	}
	handler := httpserver.New(slog.New(slog.DiscardHandler), restapi.New(usecase.NewStocks(oneStock{stock: stock})))
	for path, want := range map[string]struct {
		status int
		body   string
	}{
		"/stocks/p1":   {status: http.StatusOK, body: `{"product_id":"p1","available":3}`},
		"/stocks/none": {status: http.StatusNotFound, body: `{"error":"not found"}`},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody))
		if got := strings.TrimSpace(rec.Body.String()); rec.Code != want.status || got != want.body {
			t.Errorf("%s = %d %s, want %d %s", path, rec.Code, got, want.status, want.body)
		}
	}
}
