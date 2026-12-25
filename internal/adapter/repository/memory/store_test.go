package memory_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/s-ikezawa/go-project-template/internal/adapter/repository/memory"
	"github.com/s-ikezawa/go-project-template/internal/domain"
	"github.com/s-ikezawa/go-project-template/internal/usecase"
)

func newStore(t *testing.T, available int) *memory.Store {
	t.Helper()
	stock, err := domain.NewStock("p1", available)
	if err != nil {
		t.Fatal(err)
	}
	return memory.NewStore(stock)
}

// reserveOne は、在庫を1つ引き当てて保存する。
func reserveOne(ctx context.Context, tx usecase.Tx) error {
	item, err := domain.NewItem("p1", 1)
	if err != nil {
		return err
	}
	order, err := domain.PlaceOrder("o1", item, 120)
	if err != nil {
		return err
	}
	stock, err := tx.Stock(ctx, "p1")
	if err != nil {
		return err
	}
	reserved, err := stock.Reserve(order)
	if err != nil {
		return err
	}
	return tx.SaveStock(ctx, reserved)
}

func available(t *testing.T, store *memory.Store) int {
	t.Helper()
	var got int
	err := store.InTx(t.Context(), func(ctx context.Context, tx usecase.Tx) error {
		stock, err := tx.Stock(ctx, "p1")
		got = stock.Available()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestInTxDiscardsChangesOnError(t *testing.T) {
	store := newStore(t, 3)
	errAfterSave := errors.New("after save")

	err := store.InTx(t.Context(), func(ctx context.Context, tx usecase.Tx) error {
		if err := reserveOne(ctx, tx); err != nil {
			return err
		}
		return errAfterSave
	})
	if !errors.Is(err, errAfterSave) {
		t.Fatalf("InTx() error = %v, want %v", err, errAfterSave)
	}
	if got := available(t, store); got != 3 {
		t.Errorf("失敗したあとの在庫 = %d, want 3", got)
	}
}

func TestInTxConcurrent(t *testing.T) {
	const n = 50
	store := newStore(t, n)

	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			if err := store.InTx(t.Context(), reserveOne); err != nil {
				t.Errorf("InTx() error = %v", err)
			}
		})
	}
	wg.Wait()

	if got := available(t, store); got != 0 {
		t.Errorf("同時に引き当てたあとの在庫 = %d, want 0", got)
	}
}
