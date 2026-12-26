package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/domain"
)

// Stocks は、在庫の手順を持つ。
type Stocks struct{ store Store }

// NewStocks は、保存先を受け取る。
func NewStocks(store Store) *Stocks { return &Stocks{store: store} }

// Find は、商品の在庫を返す。
func (u *Stocks) Find(ctx context.Context, productID string) (domain.Stock, error) {
	stock, err := u.store.ReadStock(ctx, productID)
	if err != nil {
		return domain.Stock{}, fmt.Errorf("read stock: %w", err)
	}
	return stock, nil
}

// Reserve は、在庫を引き当てる。足りなければ domain.ErrInsufficientStock を返す。
//
// 頼む側は、途中で落ちると、成功したかどうかがわからない。同じ番号で何度呼んでも、引き当ては1回だけにし、
// いつも同じ答えを返す。断ったことも保存する。あとで在庫が増えても、答えは変わらない。
func (u *Stocks) Reserve(ctx context.Context, id, productID string, quantity int) error {
	requested, err := domain.NewReservation(id, productID, quantity)
	if err != nil {
		return err
	}
	saved, err := u.reserve(ctx, requested)
	if errors.Is(err, ErrAlreadyExists) {
		// 同じ番号が同時に来て、先に保存された。今度は、保存されたものを読める
		saved, err = u.reserve(ctx, requested)
	}
	if err != nil {
		return fmt.Errorf("reserve stock: %w", err)
	}
	return saved.Answer(requested)
}

// reserve は、保存されている引き当てを返す。なければ、引き当てるか断るかを決めて保存する。
func (u *Stocks) reserve(ctx context.Context, requested domain.Reservation) (domain.Reservation, error) {
	var saved domain.Reservation
	err := u.store.InTx(ctx, func(ctx context.Context, tx Tx) error {
		var err error
		saved, err = tx.Reservation(ctx, requested.ID())
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		saved, err = decide(ctx, tx, requested)
		if err != nil {
			return err
		}
		return tx.AddReservation(ctx, saved)
	})
	return saved, err
}

func decide(ctx context.Context, tx Tx, requested domain.Reservation) (domain.Reservation, error) {
	stock, err := tx.Stock(ctx, requested.ProductID())
	if errors.Is(err, ErrNotFound) {
		return requested.Refuse(), nil
	}
	if err != nil {
		return domain.Reservation{}, fmt.Errorf("load stock: %w", err)
	}
	left, err := stock.Reserve(requested)
	if errors.Is(err, domain.ErrInsufficientStock) {
		return requested.Refuse(), nil
	}
	if err != nil {
		return domain.Reservation{}, err
	}
	return requested, tx.SaveStock(ctx, left)
}

// Release は、引き当てた在庫を戻す。同じ番号で何度呼んでも、戻すのは1回だけ。
func (u *Stocks) Release(ctx context.Context, id string) error {
	err := u.store.InTx(ctx, func(ctx context.Context, tx Tx) error {
		r, err := tx.Reservation(ctx, id)
		if err != nil {
			return fmt.Errorf("load reservation: %w", err)
		}
		if r.Status() != domain.ReservationReserved {
			return nil
		}
		stock, err := tx.Stock(ctx, r.ProductID())
		if err != nil {
			return fmt.Errorf("load stock: %w", err)
		}
		if err := tx.SaveStock(ctx, stock.Release(r)); err != nil {
			return fmt.Errorf("save stock: %w", err)
		}
		return tx.UpdateReservation(ctx, r.Release())
	})
	if err != nil {
		return fmt.Errorf("release stock: %w", err)
	}
	return nil
}
