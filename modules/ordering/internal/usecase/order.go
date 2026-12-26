package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/domain"
)

// resumeBatch は、途中の注文を1回に読む数。
const resumeBatch = 100

// Orders は、注文の手順を持つ。
type Orders struct {
	deps Deps
}

// Deps は、注文の手順に必要なもの。
type Deps struct {
	Store     Store
	Prices    Prices
	Inventory Inventory
	// NewID は、ほかと重ならない注文の番号を作る。
	NewID  func() string
	Logger *slog.Logger
}

// NewOrders は、必要なものを受け取る。
func NewOrders(deps Deps) *Orders { return &Orders{deps: deps} }

// Place は、今の単価で注文を受け、在庫を引き当てる。在庫が足りなければ domain.ErrInsufficientStock を返す。
//
// 在庫はほかのモジュールが持つので、注文と一緒には保存できない。先に注文を保存し、それから引き当てる。
// 引き当ての結果がわからないときは、途中の状態の注文を返す。続きは Resume が進める。
// ここでエラーを返すと、相手がもう一度注文し、二重になる。
func (u *Orders) Place(ctx context.Context, productID string, quantity int) (domain.Order, error) {
	item, err := domain.NewItem(productID, quantity)
	if err != nil {
		return domain.Order{}, err
	}
	unitPrice, err := u.deps.Prices.UnitPrice(ctx, productID)
	if err != nil {
		return domain.Order{}, fmt.Errorf("load unit price: %w", err)
	}
	order, err := domain.PlaceOrder(u.deps.NewID(), item, unitPrice)
	if err != nil {
		return domain.Order{}, err
	}
	err = u.deps.Store.InTx(ctx, func(ctx context.Context, tx Tx) error { return tx.SaveOrder(ctx, order) })
	if err != nil {
		return domain.Order{}, fmt.Errorf("save order: %w", err)
	}

	order = u.tryAdvance(ctx, order)
	if order.Status() == domain.OrderRejected {
		return domain.Order{}, domain.ErrInsufficientStock
	}
	return order, nil
}

// Find は、注文を返す。
func (u *Orders) Find(ctx context.Context, id string) (domain.Order, error) {
	order, err := u.deps.Store.ReadOrder(ctx, id)
	if err != nil {
		return domain.Order{}, fmt.Errorf("read order: %w", err)
	}
	return order, nil
}

// Cancel は、注文を取り消して在庫を戻す。在庫を戻せなかったときは、途中の状態の注文を返し、続きは Resume が進める。
func (u *Orders) Cancel(ctx context.Context, id string) (domain.Order, error) {
	order, err := u.update(ctx, id, domain.Order.Cancel)
	if err != nil {
		return domain.Order{}, fmt.Errorf("cancel order: %w", err)
	}
	return u.tryAdvance(ctx, order), nil
}

// Resume は、途中で止まった注文の続きを進める。同時に動いても、進めている途中の注文に当たってもよい。
func (u *Orders) Resume(ctx context.Context) error {
	after := ""
	for {
		ids, err := u.deps.Store.UnfinishedIDs(ctx, after, resumeBatch)
		if err != nil {
			return fmt.Errorf("list unfinished orders: %w", err)
		}
		for _, id := range ids {
			if err := u.resume(ctx, id); err != nil {
				return err
			}
			after = id
		}
		if len(ids) < resumeBatch {
			return nil
		}
	}
}

// resume は、1つの注文を進める。その注文だけの失敗は記録して、ほかの注文を続ける。
func (u *Orders) resume(ctx context.Context, id string) error {
	order, err := u.Find(ctx, id)
	if err != nil {
		u.deps.Logger.ErrorContext(ctx, "order left unfinished", "order_id", id, "error", err)
	} else {
		u.tryAdvance(ctx, order)
	}
	return ctx.Err()
}

// tryAdvance は、注文の続きを進める。進められなければ、理由を記録して、元の注文を返す。
func (u *Orders) tryAdvance(ctx context.Context, order domain.Order) domain.Order {
	next, err := u.advance(ctx, order)
	if err != nil {
		u.deps.Logger.ErrorContext(ctx, "order left unfinished", "order_id", order.ID(), "error", err)
		return order
	}
	return next
}

// advance は、ほかのモジュールに頼み、その結果を注文に保存する。InTx の中では頼まない。相手が遅い間、ほかの注文も待たせる。
func (u *Orders) advance(ctx context.Context, order domain.Order) (domain.Order, error) {
	switch order.Status() {
	case domain.OrderPending:
		err := u.deps.Inventory.Reserve(ctx, order.ID(), order.ProductID(), order.Quantity())
		if errors.Is(err, domain.ErrInsufficientStock) {
			return u.update(ctx, order.ID(), always(domain.Order.Reject))
		}
		if err != nil {
			return domain.Order{}, fmt.Errorf("reserve stock: %w", err)
		}
		return u.update(ctx, order.ID(), always(domain.Order.Confirm))
	case domain.OrderCanceling:
		if err := u.deps.Inventory.Release(ctx, order.ID()); err != nil {
			return domain.Order{}, fmt.Errorf("release stock: %w", err)
		}
		return u.update(ctx, order.ID(), always(domain.Order.FinishCancel))
	case domain.OrderConfirmed, domain.OrderRejected, domain.OrderCanceled:
	}
	return order, nil
}

// always は、失敗しない変更を update に渡せる形にする。
func always(change func(domain.Order) domain.Order) func(domain.Order) (domain.Order, error) {
	return func(order domain.Order) (domain.Order, error) { return change(order), nil }
}

// update は、今の注文を読み直して変え、保存する。ほかの処理が先に進めていることがあるので、手元の注文は保存しない。
func (u *Orders) update(
	ctx context.Context, id string, change func(domain.Order) (domain.Order, error),
) (domain.Order, error) {
	var updated domain.Order
	err := u.deps.Store.InTx(ctx, func(ctx context.Context, tx Tx) error {
		order, err := tx.Order(ctx, id)
		if err != nil {
			return fmt.Errorf("load order: %w", err)
		}
		updated, err = change(order)
		if err != nil {
			return err
		}
		return tx.SaveOrder(ctx, updated)
	})
	if err != nil {
		return domain.Order{}, err
	}
	return updated, nil
}
