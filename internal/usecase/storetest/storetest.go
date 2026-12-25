// Package storetest は、usecase.Store の実装が約束を守っているかを確かめる。保存先を足したら、そのテストから Run を呼ぶ。
package storetest

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/s-ikezawa/go-project-template/internal/domain"
	"github.com/s-ikezawa/go-project-template/internal/usecase"
)

const productID = "p1"

var errAfterSave = errors.New("after save")

// Run は、newStore が返す保存先を確かめる。newStore は、渡した在庫だけが入った、新しい保存先を返す。
func Run(t *testing.T, newStore func(t *testing.T, stock domain.Stock) usecase.Store) {
	t.Helper()
	tests := map[string]func(*testing.T, usecase.Store){
		"保存したものを読める":        savesAndLoads,
		"ないものは ErrNotFound": returnsNotFound,
		"失敗したら何も保存しない":      discardsOnError,
		"同時に動いても在庫を超えない":    serializes,
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) { test(t, newStore(t, newStock(t, 10))) })
	}
}

func savesAndLoads(t *testing.T, store usecase.Store) {
	placed := newOrder(t, "o1")
	canceled, err := placed.Cancel()
	if err != nil {
		t.Fatal(err)
	}
	for _, order := range []domain.Order{placed, canceled} {
		if err := store.InTx(t.Context(), saveBoth(order, newStock(t, 7))); err != nil {
			t.Fatal(err)
		}
		gotOrder, gotStock := load(t, store, "o1")
		if gotOrder != order || gotStock.Available() != 7 {
			t.Errorf("読んだもの = %+v, %+v, 保存したもの = %+v, 在庫 7", gotOrder, gotStock, order)
		}
	}
}

func returnsNotFound(t *testing.T, store usecase.Store) {
	err := store.InTx(t.Context(), func(ctx context.Context, tx usecase.Tx) error {
		if _, err := tx.Order(ctx, "none"); !errors.Is(err, usecase.ErrNotFound) {
			t.Errorf("Order() error = %v, want %v", err, usecase.ErrNotFound)
		}
		if _, err := tx.Stock(ctx, "none"); !errors.Is(err, usecase.ErrNotFound) {
			t.Errorf("Stock() error = %v, want %v", err, usecase.ErrNotFound)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func discardsOnError(t *testing.T, store usecase.Store) {
	err := store.InTx(t.Context(), func(ctx context.Context, tx usecase.Tx) error {
		if err := saveBoth(newOrder(t, "o1"), newStock(t, 0))(ctx, tx); err != nil {
			return err
		}
		return errAfterSave
	})
	if !errors.Is(err, errAfterSave) {
		t.Fatalf("InTx() error = %v, want %v", err, errAfterSave)
	}

	err = store.InTx(t.Context(), func(ctx context.Context, tx usecase.Tx) error {
		if _, err := tx.Order(ctx, "o1"); !errors.Is(err, usecase.ErrNotFound) {
			t.Errorf("失敗したあとの Order() error = %v, want %v", err, usecase.ErrNotFound)
		}
		stock, err := tx.Stock(ctx, productID)
		if stock.Available() != 10 {
			t.Errorf("失敗したあとの在庫 = %d, want 10", stock.Available())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func serializes(t *testing.T, store usecase.Store) {
	var wg sync.WaitGroup
	results := make(chan error, 100)
	order := newOrder(t, "o1")
	for range cap(results) {
		wg.Go(func() { results <- store.InTx(t.Context(), reserve(order)) })
	}
	wg.Wait()
	close(results)

	succeeded := 0
	for err := range results {
		switch {
		case err == nil:
			succeeded++
		case !errors.Is(err, domain.ErrInsufficientStock):
			t.Errorf("InTx() error = %v", err)
		}
	}
	if _, stock := load(t, store, "o1"); succeeded != 10 || stock.Available() != 0 {
		t.Errorf("在庫 10 から1つずつ100回引き当てた: 成功 = %d, 残り = %d, want 10, 0", succeeded, stock.Available())
	}
}

func reserve(order domain.Order) func(context.Context, usecase.Tx) error {
	return func(ctx context.Context, tx usecase.Tx) error {
		stock, err := tx.Stock(ctx, productID)
		if err != nil {
			return err
		}
		reserved, err := stock.Reserve(order)
		if err != nil {
			return err
		}
		return saveBoth(order, reserved)(ctx, tx)
	}
}

func saveBoth(order domain.Order, stock domain.Stock) func(context.Context, usecase.Tx) error {
	return func(ctx context.Context, tx usecase.Tx) error {
		if err := tx.SaveOrder(ctx, order); err != nil {
			return err
		}
		return tx.SaveStock(ctx, stock)
	}
}

func load(t *testing.T, store usecase.Store, orderID string) (order domain.Order, stock domain.Stock) {
	t.Helper()
	err := store.InTx(t.Context(), func(ctx context.Context, tx usecase.Tx) error {
		var err error
		if order, err = tx.Order(ctx, orderID); err != nil {
			return err
		}
		stock, err = tx.Stock(ctx, productID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return order, stock
}

func newStock(t *testing.T, available int) domain.Stock {
	t.Helper()
	stock, err := domain.NewStock(productID, available)
	if err != nil {
		t.Fatal(err)
	}
	return stock
}

func newOrder(t *testing.T, id string) domain.Order {
	t.Helper()
	item, err := domain.NewItem(productID, 1)
	if err != nil {
		t.Fatal(err)
	}
	order, err := domain.PlaceOrder(id, item, 120)
	if err != nil {
		t.Fatal(err)
	}
	return order
}
