// Package usecase は、業務の手順を持つ。必要な保存先は、ここでインターフェースとして決める。
package usecase

import (
	"context"
	"errors"

	"github.com/s-ikezawa/go-project-template/internal/domain"
)

// ErrNotFound は、求めたものが見つからなかったことを表す。Tx と Prices の実装が返す。
var ErrNotFound = errors.New("not found")

// Store は、注文と在庫の保存先を表す。
type Store interface {
	// InTx は、fn の中の変更をまとめて保存する。fn がエラーを返したら、何も保存しない。
	InTx(ctx context.Context, fn func(ctx context.Context, tx Tx) error) error
}

// Tx は、まとめて保存する1回分の読み書きを表す。
type Tx interface {
	Order(ctx context.Context, id string) (domain.Order, error)
	SaveOrder(ctx context.Context, order domain.Order) error
	Stock(ctx context.Context, productID string) (domain.Stock, error)
	SaveStock(ctx context.Context, stock domain.Stock) error
}
