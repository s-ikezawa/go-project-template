// Package storetest は、usecase.Store の実装が約束を守っているかを確かめる。保存先を足したら、そのテストから Run を呼ぶ。
package storetest

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/domain"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/usecase"
)

const (
	productID = "p1"
	// PostgreSQL の接続数の上限（初期設定は 100）に当たらない数にする
	concurrency = 30
)

var errAfterSave = errors.New("after save")

// Run は、newStore が返す保存先を確かめる。newStore は、渡した在庫だけが入った、新しい保存先を返す。
func Run(t *testing.T, newStore func(t *testing.T, stock domain.Stock) usecase.Store) {
	t.Helper()
	tests := map[string]func(*testing.T, usecase.Store){
		"保存したものを読める":         savesAndLoads,
		"ないものは ErrNotFound":  returnsNotFound,
		"失敗したら何も保存しない":       discardsOnError,
		"ほかの注文と在庫を変えない":      keepsOthers,
		"中断したら何も保存しない":       discardsOnCancel,
		"途中の中断を ctx のエラーで返す": returnsCanceled,
		"panic しても何も保存しない":   discardsOnPanic,
		"同時に動いても在庫を超えない":     serializesReserve,
		"同時に取り消しても1回だけ成功する":  serializesCancel,
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) { test(t, newStore(t, newStock(t, 10))) })
	}
}

func savesAndLoads(t *testing.T, store usecase.Store) {
	// 数量と単価を取り違えたり、数量を保存し忘れたりすると見つかるように、違う値にする
	placed := newOrderOf(t, "o1", 3)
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

// keepsOthers は、UPDATE の WHERE を書き忘れた実装を見つける。
func keepsOthers(t *testing.T, store usecase.Store) {
	const otherID = "p2"
	other, err := domain.NewStock(otherID, 5)
	if err != nil {
		t.Fatal(err)
	}
	otherOrder := newOrder(t, "o2")
	canceled, err := newOrder(t, "o1").Cancel()
	if err != nil {
		t.Fatal(err)
	}
	for _, save := range []func(context.Context, usecase.Tx) error{
		saveBoth(otherOrder, other),
		saveBoth(newOrder(t, "o1"), newStock(t, 9)),
		saveBoth(canceled, newStock(t, 10)),
	} {
		if err := store.InTx(t.Context(), save); err != nil {
			t.Fatal(err)
		}
	}

	err = store.InTx(t.Context(), func(ctx context.Context, tx usecase.Tx) error {
		if got, err := tx.Order(ctx, "o2"); got != otherOrder || err != nil {
			t.Errorf("ほかの注文 = %+v, %v, want %+v", got, err, otherOrder)
		}
		if got, err := tx.Stock(ctx, otherID); got != other || err != nil {
			t.Errorf("ほかの在庫 = %+v, %v, want %+v", got, err, other)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func discardsOnCancel(t *testing.T, store usecase.Store) {
	ctx, cancel := context.WithCancel(t.Context())
	err := store.InTx(ctx, func(ctx context.Context, tx usecase.Tx) error {
		defer cancel()
		return tx.SaveStock(ctx, newStock(t, 0))
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("InTx() error = %v, want %v", err, context.Canceled)
	}

	err = store.InTx(t.Context(), func(ctx context.Context, tx usecase.Tx) error {
		stock, err := tx.Stock(ctx, productID)
		if stock.Available() != 10 {
			t.Errorf("中断したあとの在庫 = %d, want 10", stock.Available())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// returnsCanceled は、中断をドライバー独自のエラーで返す実装を見つける。相手が切っただけで、こちらの失敗として記録される。
func returnsCanceled(t *testing.T, store usecase.Store) {
	for name, access := range map[string]func(context.Context, usecase.Tx) error{
		"Order": func(ctx context.Context, tx usecase.Tx) error { _, err := tx.Order(ctx, "o1"); return err },
		"Stock": func(ctx context.Context, tx usecase.Tx) error { _, err := tx.Stock(ctx, productID); return err },
		"Save":  saveBoth(newOrder(t, "o1"), newStock(t, 9)),
	} {
		ctx, cancel := context.WithCancel(t.Context())
		err := store.InTx(ctx, func(ctx context.Context, tx usecase.Tx) error {
			cancel()
			if err := access(ctx, tx); !errors.Is(err, usecase.ErrNotFound) {
				return err
			}
			return nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("%s の途中で中断した InTx() error = %v, want %v", name, err, context.Canceled)
		}
	}
}

func discardsOnPanic(t *testing.T, store usecase.Store) {
	func() {
		defer func() {
			if recover() == nil {
				t.Error("InTx() が panic を隠した")
			}
		}()
		err := store.InTx(t.Context(), func(ctx context.Context, tx usecase.Tx) error {
			if err := saveBoth(newOrder(t, "o1"), newStock(t, 0))(ctx, tx); err != nil {
				t.Error(err)
			}
			panic("after save")
		})
		t.Errorf("InTx() が戻った: %v", err)
	}()

	// ロックが残っていると、ここで止まる
	err := store.InTx(t.Context(), func(ctx context.Context, tx usecase.Tx) error {
		stock, err := tx.Stock(ctx, productID)
		if stock.Available() != 10 {
			t.Errorf("panic したあとの在庫 = %d, want 10", stock.Available())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func serializesReserve(t *testing.T, store usecase.Store) {
	var wg sync.WaitGroup
	results := make(chan error, concurrency)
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
		t.Errorf("在庫 10 から1つずつ%d回引き当てた: 成功 = %d, 残り = %d, want 10, 0", concurrency, succeeded, stock.Available())
	}
}

// serializesCancel は、注文の行を読むときのロックを忘れた実装を見つける。1件だけだと見逃すことが多いので、繰り返す。
func serializesCancel(t *testing.T, store usecase.Store) {
	for i := range 50 {
		id := fmt.Sprintf("o%d", i)
		if err := store.InTx(t.Context(), saveBoth(newOrder(t, id), newStock(t, 0))); err != nil {
			t.Fatal(err)
		}

		var wg sync.WaitGroup
		start := make(chan struct{})
		results := make(chan error, 5)
		for range cap(results) {
			wg.Go(func() {
				<-start
				results <- store.InTx(t.Context(), cancelOrder(id))
			})
		}
		close(start)
		wg.Wait()
		close(results)

		succeeded := 0
		for err := range results {
			if err == nil {
				succeeded++
			} else if !errors.Is(err, domain.ErrAlreadyCanceled) {
				t.Errorf("InTx() error = %v", err)
			}
		}
		if _, stock := load(t, store, id); succeeded != 1 || stock.Available() != 1 {
			t.Fatalf("1個の注文を同時に取り消した: 成功 = %d, 在庫 = %d, want 1, 1", succeeded, stock.Available())
		}
	}
}

func cancelOrder(id string) func(context.Context, usecase.Tx) error {
	return func(ctx context.Context, tx usecase.Tx) error {
		order, err := tx.Order(ctx, id)
		if err != nil {
			return err
		}
		canceled, err := order.Cancel()
		if err != nil {
			return err
		}
		stock, err := tx.Stock(ctx, productID)
		if err != nil {
			return err
		}
		return saveBoth(canceled, stock.Release(order))(ctx, tx)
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
	return newOrderOf(t, id, 1)
}

func newOrderOf(t *testing.T, id string, quantity int) domain.Order {
	t.Helper()
	item, err := domain.NewItem(productID, quantity)
	if err != nil {
		t.Fatal(err)
	}
	order, err := domain.PlaceOrder(id, item, 120)
	if err != nil {
		t.Fatal(err)
	}
	return order
}
