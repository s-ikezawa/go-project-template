// Package fixedprice は、決まった価格を返す。外部の価格サービスがない手元で動かすために使う。
package fixedprice

import (
	"context"
	"maps"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/usecase"
)

// Prices は、usecase.Prices の実装。
type Prices struct{ yen map[string]int }

// New は、商品の番号と単価（円）の組から作る。
func New(yen map[string]int) Prices { return Prices{yen: maps.Clone(yen)} }

// UnitPrice は、決まった単価を返す。
func (p Prices) UnitPrice(_ context.Context, productID string) (int, error) {
	price, ok := p.yen[productID]
	if !ok {
		return 0, usecase.ErrNotFound
	}
	return price, nil
}
