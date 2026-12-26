// Package ordering は、注文のモジュールの入り口。外から使えるのは、このパッケージだけ。
//
// ここには部品の組み立てだけを書く。業務の決まりと手順は、internal の domain と usecase に置く。
package ordering

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/adapter/controller/restapi"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/adapter/gateway/fixedprice"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/adapter/gateway/priceapi"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/adapter/repository/memory"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/domain"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/usecase"
)

const priceTimeout = 3 * time.Second

// Inventory は、注文に必要な在庫の機能。cmd が、在庫のモジュールをこれに合わせて渡す。
type Inventory = usecase.Inventory

// ErrInsufficientStock は、在庫が足りないことを表す。Inventory の実装が返す。
var ErrInsufficientStock = domain.ErrInsufficientStock

var errMissingConfig = errors.New("inventory and logger are required")

// Config は、モジュールの外で決めるもの。
type Config struct {
	Inventory Inventory
	Logger    *slog.Logger
	// PriceURL は、価格サービスの URL。空なら、決まった価格を使う。
	PriceURL string
}

// Module は、組み立てた注文のモジュール。
type Module struct {
	orders *usecase.Orders
	api    restapi.API
}

// New は、部品を組み立てる。
func New(config Config) (*Module, error) {
	if config.Inventory == nil || config.Logger == nil {
		return nil, errMissingConfig
	}
	prices, err := newPrices(config.PriceURL)
	if err != nil {
		return nil, err
	}
	orders := usecase.NewOrders(usecase.Deps{
		Store: memory.NewStore(), Prices: prices, Inventory: config.Inventory, NewID: rand.Text, Logger: config.Logger,
	})
	return &Module{orders: orders, api: restapi.New(orders)}, nil
}

// RegisterRoutes は、注文の API を登録する。
func (m *Module) RegisterRoutes(e *echo.Echo) { m.api.RegisterRoutes(e) }

// Resume は、途中で止まった注文の続きを進める。起動したときと、一定の間隔で呼ぶ。
func (m *Module) Resume(ctx context.Context) error { return m.orders.Resume(ctx) }

func newPrices(priceURL string) (usecase.Prices, error) {
	if priceURL == "" {
		return fixedprice.New(map[string]int{"sample": 120}), nil
	}
	return priceapi.New(priceURL, priceTimeout)
}
