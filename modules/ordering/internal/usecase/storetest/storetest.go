// Package storetest は、usecase.Store の実装が約束を守っているかを確かめる。保存先を足したら、そのテストから Run を呼ぶ。
package storetest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/domain"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/usecase"
)

var errAfterSave = errors.New("after save")

// Run は、newStore が返す保存先を確かめる。newStore は、空の新しい保存先を返す。
func Run(t *testing.T, newStore func(t *testing.T) usecase.Store) {
	t.Helper()
	tests := map[string]func(*testing.T, usecase.Store){
		"保存したものを読める":           savesAndLoads,
		"ないものは ErrNotFound":    returnsNotFound,
		"失敗したら何も保存しない":         discardsOnError,
		"ほかの注文を変えない":           keepsOthers,
		"中断したら何も保存しない":         discardsOnCancel,
		"途中の中断を ctx のエラーで返す":   returnsCanceled,
		"panic しても何も保存しない":     discardsOnPanic,
		"同時に取り消しても1回だけ成功する":    serializesCancel,
		"途中の注文だけを、小さい順に続きから返す": listsUnfinished,
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) { test(t, newStore(t)) })
	}
}

func savesAndLoads(t *testing.T, store usecase.Store) {
	for _, status := range domain.OrderStatuses() {
		order := newOrderIn(t, "o1", status)
		saveAll(t, store, order)
		if got, err := load(t, store, "o1"); got != order || err != nil {
			t.Errorf("Order() = %+v, %v, want %+v", got, err, order)
		}
		if got, err := store.ReadOrder(t.Context(), "o1"); got != order || err != nil {
			t.Errorf("ReadOrder() = %+v, %v, want %+v", got, err, order)
		}
	}
}

func returnsNotFound(t *testing.T, store usecase.Store) {
	if _, err := load(t, store, "none"); !errors.Is(err, usecase.ErrNotFound) {
		t.Errorf("Order() error = %v, want %v", err, usecase.ErrNotFound)
	}
	if _, err := store.ReadOrder(t.Context(), "none"); !errors.Is(err, usecase.ErrNotFound) {
		t.Errorf("ReadOrder() error = %v, want %v", err, usecase.ErrNotFound)
	}
}

func discardsOnError(t *testing.T, store usecase.Store) {
	err := store.InTx(t.Context(), func(ctx context.Context, tx usecase.Tx) error {
		if err := tx.SaveOrder(ctx, newOrder(t, "o1")); err != nil {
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
	other := newOrder(t, "o2")
	saveAll(t, store, other, newOrder(t, "o1"), newOrder(t, "o1").Confirm())
	if got, err := load(t, store, "o2"); got != other || err != nil {
		t.Errorf("ほかの注文 = %+v, %v, want %+v", got, err, other)
	}
}

func discardsOnCancel(t *testing.T, store usecase.Store) {
	ctx, cancel := context.WithCancel(t.Context())
	err := store.InTx(ctx, func(ctx context.Context, tx usecase.Tx) error {
		defer cancel()
		return tx.SaveOrder(ctx, newOrder(t, "o1"))
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("InTx() error = %v, want %v", err, context.Canceled)
	}
	wantNothing(t, store)
}

// returnsCanceled は、中断をドライバー独自のエラーで返す実装を見つける。相手が切っただけで、こちらの失敗として記録される。
func returnsCanceled(t *testing.T, store usecase.Store) {
	for name, access := range map[string]func(context.Context, usecase.Tx) error{
		"Order":     func(ctx context.Context, tx usecase.Tx) error { _, err := tx.Order(ctx, "o1"); return err },
		"SaveOrder": func(ctx context.Context, tx usecase.Tx) error { return tx.SaveOrder(ctx, newOrder(t, "o1")) },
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
			if err := tx.SaveOrder(ctx, newOrder(t, "o1")); err != nil {
				t.Error(err)
			}
			panic("after save")
		})
		t.Errorf("InTx() が戻った: %v", err)
	}()
	// ロックが残っていると、ここで止まる
	wantNothing(t, store)
}

// serializesCancel は、注文の行を読むときのロックを忘れた実装を見つける。1件だけだと見逃すことが多いので、繰り返す。
func serializesCancel(t *testing.T, store usecase.Store) {
	for i := range 50 {
		id := fmt.Sprintf("o%d", i)
		saveAll(t, store, newOrder(t, id).Confirm())

		var wg sync.WaitGroup
		start := make(chan struct{})
		results := make(chan error, 5)
		for range cap(results) {
			wg.Go(func() {
				<-start
				results <- store.InTx(t.Context(), cancelSaved(id))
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
		if succeeded != 1 {
			t.Fatalf("1つの注文を同時に取り消した: 成功 = %d, want 1", succeeded)
		}
	}
}

func listsUnfinished(t *testing.T, store usecase.Store) {
	// 状態を足したときに、SQL の条件に書き忘れると、その状態の注文がずっと進まない
	for _, status := range domain.OrderStatuses() {
		order := newOrderIn(t, "o0", status)
		saveAll(t, store, order)
		got, err := store.UnfinishedIDs(t.Context(), "", 10)
		if listed := slices.Contains(got, "o0"); listed != order.Unfinished() || err != nil {
			t.Errorf("%q の注文が UnfinishedIDs() にある = %v, %v, want %v", status, listed, err, order.Unfinished())
		}
	}
	saveAll(t, store,
		newOrderIn(t, "o0", domain.OrderCanceled), newOrder(t, "o5"), newOrder(t, "o1"),
		newOrderIn(t, "o3", domain.OrderCanceling), newOrder(t, "o7"), newOrder(t, "o2").Confirm(),
	)
	for _, tt := range []struct {
		after string
		limit int
		want  []string
	}{
		{limit: 10, want: []string{"o1", "o3", "o5", "o7"}},
		{limit: 2, want: []string{"o1", "o3"}},
		{after: "o3", limit: 1, want: []string{"o5"}},
		{after: "o7", limit: 10},
	} {
		got, err := store.UnfinishedIDs(t.Context(), tt.after, tt.limit)
		if !slices.Equal(got, tt.want) || err != nil {
			t.Errorf("UnfinishedIDs(%q, %d) = %v, %v, want %v", tt.after, tt.limit, got, err, tt.want)
		}
	}
}

func cancelSaved(id string) func(context.Context, usecase.Tx) error {
	return func(ctx context.Context, tx usecase.Tx) error {
		order, err := tx.Order(ctx, id)
		if err != nil {
			return err
		}
		canceling, err := order.Cancel()
		if err != nil {
			return err
		}
		return tx.SaveOrder(ctx, canceling)
	}
}

func saveAll(t *testing.T, store usecase.Store, orders ...domain.Order) {
	t.Helper()
	for _, order := range orders {
		err := store.InTx(t.Context(), func(ctx context.Context, tx usecase.Tx) error { return tx.SaveOrder(ctx, order) })
		if err != nil {
			t.Fatal(err)
		}
	}
}

func load(t *testing.T, store usecase.Store, id string) (domain.Order, error) {
	t.Helper()
	var order domain.Order
	err := store.InTx(t.Context(), func(ctx context.Context, tx usecase.Tx) error {
		var err error
		order, err = tx.Order(ctx, id)
		return err
	})
	return order, err
}

func wantNothing(t *testing.T, store usecase.Store) {
	t.Helper()
	if got, err := load(t, store, "o1"); !errors.Is(err, usecase.ErrNotFound) {
		t.Errorf("保存されていた: %+v, %v", got, err)
	}
}

func newOrder(t *testing.T, id string) domain.Order {
	t.Helper()
	// 数量と単価を取り違えたり、数量を保存し忘れたりすると見つかるように、違う値にする
	item, err := domain.NewItem("p1", 3)
	if err != nil {
		t.Fatal(err)
	}
	order, err := domain.PlaceOrder(id, item, 120)
	if err != nil {
		t.Fatal(err)
	}
	return order
}

// newOrderIn は、指定した状態の注文を作る。
func newOrderIn(t *testing.T, id string, status domain.OrderStatus) domain.Order {
	t.Helper()
	order, err := domain.ReconstructOrder(domain.OrderRecord{
		ID: id, ProductID: "p1", Quantity: 3, UnitPrice: 120, Status: status,
	})
	if err != nil {
		t.Fatal(err)
	}
	return order
}
