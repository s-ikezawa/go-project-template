package usecase

import (
	"context"
	"fmt"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/domain"
)

// Orders は、注文の手順を持つ。
type Orders struct {
	store  Store
	prices Prices
	newID  func() string
}

// NewOrders は、保存先、価格のサービス、注文の番号の作り方を受け取る。
func NewOrders(store Store, prices Prices, newID func() string) *Orders {
	return &Orders{store: store, prices: prices, newID: newID}
}

// Place は、今の単価で注文を作り、在庫を引き当てる。
//
// 価格は、InTx の前に取得する。InTx の中で外部のサービスを呼ぶと、相手が遅い間、ほかの注文も待たせる。
func (u *Orders) Place(ctx context.Context, productID string, quantity int) (domain.Order, error) {
	item, err := domain.NewItem(productID, quantity)
	if err != nil {
		return domain.Order{}, err
	}
	unitPrice, err := u.prices.UnitPrice(ctx, productID)
	if err != nil {
		return domain.Order{}, fmt.Errorf("load unit price: %w", err)
	}
	order, err := domain.PlaceOrder(u.newID(), item, unitPrice)
	if err != nil {
		return domain.Order{}, err
	}

	err = u.store.InTx(ctx, func(ctx context.Context, tx Tx) error {
		stock, err := tx.Stock(ctx, order.ProductID())
		if err != nil {
			return fmt.Errorf("load stock: %w", err)
		}
		reserved, err := stock.Reserve(order)
		if err != nil {
			return err
		}
		return save(ctx, tx, order, reserved)
	})
	if err != nil {
		return domain.Order{}, fmt.Errorf("place order: %w", err)
	}
	return order, nil
}

// Cancel は、注文を取り消して在庫を戻す。
func (u *Orders) Cancel(ctx context.Context, orderID string) (domain.Order, error) {
	var canceled domain.Order
	err := u.store.InTx(ctx, func(ctx context.Context, tx Tx) error {
		order, err := tx.Order(ctx, orderID)
		if err != nil {
			return fmt.Errorf("load order: %w", err)
		}
		canceled, err = order.Cancel()
		if err != nil {
			return err
		}
		stock, err := tx.Stock(ctx, order.ProductID())
		if err != nil {
			return fmt.Errorf("load stock: %w", err)
		}
		return save(ctx, tx, canceled, stock.Release(order))
	})
	if err != nil {
		return domain.Order{}, fmt.Errorf("cancel order: %w", err)
	}
	return canceled, nil
}

func save(ctx context.Context, tx Tx, order domain.Order, stock domain.Stock) error {
	if err := tx.SaveStock(ctx, stock); err != nil {
		return fmt.Errorf("save stock: %w", err)
	}
	if err := tx.SaveOrder(ctx, order); err != nil {
		return fmt.Errorf("save order: %w", err)
	}
	return nil
}
