// Package inventory は、在庫のモジュールの入り口。外から使えるのは、このパッケージだけ。
//
// ここには部品の組み立てだけを書く。業務の決まりと手順は、internal の domain と usecase に置く。
package inventory

import (
	"context"
	"fmt"

	"github.com/labstack/echo/v5"

	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/adapter/controller/restapi"
	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/adapter/repository/memory"
	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/domain"
	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/usecase"
)

// ErrInsufficientStock は、在庫が足りず、引き当てを断ったことを表す。
var ErrInsufficientStock = domain.ErrInsufficientStock

// Config は、モジュールの外で決めるもの。
type Config struct {
	// InitialStocks は、起動したときの在庫。商品の番号と数。メモリの保存先だけに使う。DB に入れると、起動するたびに在庫が元に戻る。
	InitialStocks map[string]int
}

// Module は、組み立てた在庫のモジュール。
type Module struct {
	stocks *usecase.Stocks
	api    restapi.API
}

// New は、部品を組み立てる。
func New(config Config) (*Module, error) {
	initial := make([]domain.Stock, 0, len(config.InitialStocks))
	for productID, available := range config.InitialStocks {
		stock, err := domain.NewStock(productID, available)
		if err != nil {
			return nil, fmt.Errorf("initial stock: %w", err)
		}
		initial = append(initial, stock)
	}
	stocks := usecase.NewStocks(memory.NewStore(initial...))
	return &Module{stocks: stocks, api: restapi.New(stocks)}, nil
}

// RegisterRoutes は、在庫の API を登録する。
func (m *Module) RegisterRoutes(e *echo.Echo) { m.api.RegisterRoutes(e) }

// Reserve は、在庫を引き当てる。足りなければ ErrInsufficientStock を返す。
// 同じ番号で何度呼んでも、引き当ては1回だけで、いつも同じ答えを返す。
func (m *Module) Reserve(ctx context.Context, reservationID, productID string, quantity int) error {
	return m.stocks.Reserve(ctx, reservationID, productID, quantity)
}

// Release は、引き当てた在庫を戻す。同じ番号で何度呼んでも、戻すのは1回だけ。
func (m *Module) Release(ctx context.Context, reservationID string) error {
	return m.stocks.Release(ctx, reservationID)
}
