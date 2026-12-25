package usecase

import (
	"context"
	"fmt"

	"github.com/s-ikezawa/go-project-template/internal/domain"
)

// Orders は、注文の手順を持つ。
type Orders struct {
	store Store
	newID func() string
}

// NewOrders は、保存先と、注文の番号の作り方を受け取る。
func NewOrders(store Store, newID func() string) *Orders {
	return &Orders{store: store, newID: newID}
}

// Place は、在庫を引き当てて注文を作る。
func (u *Orders) Place(ctx context.Context, productID string, quantity int) (domain.Order, error) {
	order, err := domain.PlaceOrder(u.newID(), productID, quantity)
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
