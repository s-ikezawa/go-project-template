// Package storetest は、usecase.Store の実装が約束を守っているかを確かめる。保存先を足したら、そのテストから Run を呼ぶ。
package storetest

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/domain"
	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/usecase"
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
		"保存したものを読める":            savesAndLoads,
		"扱っていない商品も断れる":          savesUnknownProduct,
		"ないものは ErrNotFound":     returnsNotFound,
		"同じ番号は足せない":             rejectsDuplicate,
		"失敗したら何も保存しない":          discardsOnError,
		"ほかの在庫と引き当てを変えない":       keepsOthers,
		"中断したら何も保存しない":          discardsOnCancel,
		"途中の中断を ctx のエラーで返す":    returnsCanceled,
		"panic しても何も保存しない":      discardsOnPanic,
		"同時に引き当てても在庫を超えない":      serializesReserve,
		"同じ番号で同時に引き当てても1回分だけ減る": reservesOnce,
		"同じ番号で同時に戻しても1回分だけ戻る":   releasesOnce,
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) { test(t, newStore(t, newStock(t, productID, 10))) })
	}
}

func savesAndLoads(t *testing.T, store usecase.Store) {
	reserved := newReservation(t, "r1", 3)
	inTx(t, store, add(reserved, newStock(t, productID, 7)))
	want(t, store, reserved, 7)
	inTx(t, store, func(ctx context.Context, tx usecase.Tx) error { return tx.UpdateReservation(ctx, reserved.Release()) })
	want(t, store, reserved.Release(), 7)

	refused := newReservation(t, "r2", 4).Refuse()
	inTx(t, store, add(refused, newStock(t, productID, 6)))
	want(t, store, refused, 6)
}

// savesUnknownProduct は、在庫の表への外部キーを付けた実装を見つける。扱っていない商品も、断ったことを保存する。
func savesUnknownProduct(t *testing.T, store usecase.Store) {
	stocks := usecase.NewStocks(store)
	for range 2 {
		if err := stocks.Reserve(t.Context(), "r1", "unknown", 1); !errors.Is(err, domain.ErrInsufficientStock) {
			t.Errorf("Reserve() error = %v, want %v", err, domain.ErrInsufficientStock)
		}
	}
	inTx(t, store, func(ctx context.Context, tx usecase.Tx) error {
		if got, err := tx.Reservation(ctx, "r1"); got.ProductID() != "unknown" || err != nil {
			t.Errorf("Reservation() = %+v, %v, want unknown", got, err)
		}
		return nil
	})
}

func returnsNotFound(t *testing.T, store usecase.Store) {
	inTx(t, store, func(ctx context.Context, tx usecase.Tx) error {
		if _, err := tx.Reservation(ctx, "none"); !errors.Is(err, usecase.ErrNotFound) {
			t.Errorf("Reservation() error = %v, want %v", err, usecase.ErrNotFound)
		}
		if _, err := tx.Stock(ctx, "none"); !errors.Is(err, usecase.ErrNotFound) {
			t.Errorf("Stock() error = %v, want %v", err, usecase.ErrNotFound)
		}
		return nil
	})
	if _, err := store.ReadStock(t.Context(), "none"); !errors.Is(err, usecase.ErrNotFound) {
		t.Errorf("ReadStock() error = %v, want %v", err, usecase.ErrNotFound)
	}
}

func rejectsDuplicate(t *testing.T, store usecase.Store) {
	first := newReservation(t, "r1", 3)
	inTx(t, store, add(first, newStock(t, productID, 7)))
	err := store.InTx(t.Context(), add(newReservation(t, "r1", 5), newStock(t, productID, 2)))
	if !errors.Is(err, usecase.ErrAlreadyExists) {
		t.Errorf("AddReservation() error = %v, want %v", err, usecase.ErrAlreadyExists)
	}
	want(t, store, first, 7)
}

func discardsOnError(t *testing.T, store usecase.Store) {
	err := store.InTx(t.Context(), func(ctx context.Context, tx usecase.Tx) error {
		if err := add(newReservation(t, "r1", 1), newStock(t, productID, 0))(ctx, tx); err != nil {
			return err
		}
		return errAfterSave
	})
	if !errors.Is(err, errAfterSave) {
		t.Errorf("InTx() error = %v, want %v", err, errAfterSave)
	}
	wantNothing(t, store)
}

// keepsOthers は、UPDATE の WHERE を書き忘れた実装を見つける。
func keepsOthers(t *testing.T, store usecase.Store) {
	other := newReservation(t, "r2", 2)
	changed := newReservation(t, "r1", 1)
	inTx(t, store, add(other, newStock(t, "p2", 5)))
	inTx(t, store, add(changed, newStock(t, productID, 9)))
	inTx(t, store, func(ctx context.Context, tx usecase.Tx) error { return tx.UpdateReservation(ctx, changed.Release()) })
	want(t, store, other, 9)
	if got, err := store.ReadStock(t.Context(), "p2"); got != newStock(t, "p2", 5) || err != nil {
		t.Errorf("ほかの在庫 = %+v, %v, want 5", got, err)
	}
}

func discardsOnCancel(t *testing.T, store usecase.Store) {
	ctx, cancel := context.WithCancel(t.Context())
	err := store.InTx(ctx, func(ctx context.Context, tx usecase.Tx) error {
		defer cancel()
		return add(newReservation(t, "r1", 1), newStock(t, productID, 0))(ctx, tx)
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("InTx() error = %v, want %v", err, context.Canceled)
	}
	wantNothing(t, store)
}

// returnsCanceled は、中断をドライバー独自のエラーで返す実装を見つける。相手が切っただけで、こちらの失敗として記録される。
func returnsCanceled(t *testing.T, store usecase.Store) {
	r := newReservation(t, "r1", 1)
	for name, access := range map[string]func(context.Context, usecase.Tx) error{
		"Reservation":       func(ctx context.Context, tx usecase.Tx) error { _, err := tx.Reservation(ctx, "r1"); return err },
		"AddReservation":    func(ctx context.Context, tx usecase.Tx) error { return tx.AddReservation(ctx, r) },
		"UpdateReservation": func(ctx context.Context, tx usecase.Tx) error { return tx.UpdateReservation(ctx, r) },
		"Stock":             func(ctx context.Context, tx usecase.Tx) error { _, err := tx.Stock(ctx, productID); return err },
		"SaveStock":         func(ctx context.Context, tx usecase.Tx) error { return tx.SaveStock(ctx, newStock(t, productID, 0)) },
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
			if err := add(newReservation(t, "r1", 1), newStock(t, productID, 0))(ctx, tx); err != nil {
				t.Error(err)
			}
			panic("after save")
		})
		t.Errorf("InTx() が戻った: %v", err)
	}()
	// ロックが残っていると、ここで止まる
	wantNothing(t, store)
}

func serializesReserve(t *testing.T, store usecase.Store) {
	stocks := usecase.NewStocks(store)
	succeeded := 0
	for _, err := range atOnce(func(i int) error { return stocks.Reserve(t.Context(), fmt.Sprintf("r%d", i), productID, 1) }) {
		switch {
		case err == nil:
			succeeded++
		case !errors.Is(err, domain.ErrInsufficientStock):
			t.Errorf("Reserve() error = %v", err)
		}
	}
	if succeeded != 10 {
		t.Errorf("在庫 10 から1つずつ%d回引き当てた: 成功 = %d, want 10", concurrency, succeeded)
	}
	wantAvailable(t, store, 0)
}

// reservesOnce は、まだない番号が同時に来たときに、両方とも引き当てる実装を見つける。1件だけだと見逃すので、繰り返す。
func reservesOnce(t *testing.T, store usecase.Store) {
	stocks := usecase.NewStocks(store)
	for i := range 10 {
		id := fmt.Sprintf("r%d", i)
		for _, err := range atOnce(func(int) error { return stocks.Reserve(t.Context(), id, productID, 1) }) {
			if err != nil {
				t.Errorf("Reserve() error = %v", err)
			}
		}
		wantAvailable(t, store, 9-i)
	}
}

func releasesOnce(t *testing.T, store usecase.Store) {
	stocks := usecase.NewStocks(store)
	for i := range 10 {
		id := fmt.Sprintf("r%d", i)
		if err := stocks.Reserve(t.Context(), id, productID, 10); err != nil {
			t.Fatal(err)
		}
		for _, err := range atOnce(func(int) error { return stocks.Release(t.Context(), id) }) {
			if err != nil {
				t.Errorf("Release() error = %v", err)
			}
		}
		wantAvailable(t, store, 10)
	}
}

// atOnce は、f を同時に動かし、結果をまとめて返す。
func atOnce(f func(i int) error) []error {
	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make([]error, concurrency)
	for i := range results {
		wg.Go(func() {
			<-start
			results[i] = f(i)
		})
	}
	close(start)
	wg.Wait()
	return results
}

func add(r domain.Reservation, stock domain.Stock) func(context.Context, usecase.Tx) error {
	return func(ctx context.Context, tx usecase.Tx) error {
		if err := tx.SaveStock(ctx, stock); err != nil {
			return err
		}
		return tx.AddReservation(ctx, r)
	}
}

func inTx(t *testing.T, store usecase.Store, fn func(context.Context, usecase.Tx) error) {
	t.Helper()
	if err := store.InTx(t.Context(), fn); err != nil {
		t.Fatal(err)
	}
}

func want(t *testing.T, store usecase.Store, r domain.Reservation, available int) {
	t.Helper()
	inTx(t, store, func(ctx context.Context, tx usecase.Tx) error {
		if got, err := tx.Reservation(ctx, r.ID()); got != r || err != nil {
			t.Errorf("Reservation() = %+v, %v, want %+v", got, err, r)
		}
		if got, err := tx.Stock(ctx, productID); got.Available() != available || err != nil {
			t.Errorf("Stock() = %+v, %v, want %d", got, err, available)
		}
		return nil
	})
	wantAvailable(t, store, available)
}

func wantAvailable(t *testing.T, store usecase.Store, available int) {
	t.Helper()
	if got, err := store.ReadStock(t.Context(), productID); got.Available() != available || err != nil {
		t.Fatalf("ReadStock() = %+v, %v, want %d", got, err, available)
	}
}

func wantNothing(t *testing.T, store usecase.Store) {
	t.Helper()
	inTx(t, store, func(ctx context.Context, tx usecase.Tx) error {
		if got, err := tx.Reservation(ctx, "r1"); !errors.Is(err, usecase.ErrNotFound) {
			t.Errorf("引き当てが保存されていた: %+v, %v", got, err)
		}
		return nil
	})
	wantAvailable(t, store, 10)
}

func newStock(t *testing.T, id string, available int) domain.Stock {
	t.Helper()
	stock, err := domain.NewStock(id, available)
	if err != nil {
		t.Fatal(err)
	}
	return stock
}

func newReservation(t *testing.T, id string, quantity int) domain.Reservation {
	t.Helper()
	r, err := domain.NewReservation(id, productID, quantity)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
