package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/s-ikezawa/go-project-template/modules/inventory"
	"github.com/s-ikezawa/go-project-template/modules/ordering"
)

// orderingInventory は、在庫のモジュールを、注文のモジュールが求める形に合わせる。
//
// モジュールどうしはお互いを知らないので、つなぐのは cmd だけ。ここでは型とエラーを変えるだけにし、業務の決まりは書かない。
type orderingInventory struct{ stocks *inventory.Module }

func (i orderingInventory) Reserve(ctx context.Context, orderID, productID string, quantity int) error {
	err := i.stocks.Reserve(ctx, orderID, productID, quantity)
	// 変え忘れると、注文が断られず、いつまでも引き当てをやり直す
	if errors.Is(err, inventory.ErrInsufficientStock) {
		return fmt.Errorf("%w: %w", ordering.ErrInsufficientStock, err)
	}
	return err
}

func (i orderingInventory) Release(ctx context.Context, orderID string) error {
	return i.stocks.Release(ctx, orderID)
}
