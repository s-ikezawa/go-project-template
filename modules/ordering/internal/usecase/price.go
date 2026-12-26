package usecase

import (
	"context"
	"errors"
)

// ErrUnavailable は、外部のサービスを使えなかったことを表す。時間を置くと成功することがある。
var ErrUnavailable = errors.New("service unavailable")

// Prices は、商品の価格を決めているサービスを表す。
type Prices interface {
	// UnitPrice は、単価を円で返す。商品がなければ ErrNotFound を、サービスを使えなければ ErrUnavailable を返す。
	UnitPrice(ctx context.Context, productID string) (int, error)
}
