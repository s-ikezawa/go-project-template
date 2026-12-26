package usecase_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/domain"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/usecase"
)

var (
	errSave      = errors.New("save failed")
	errInventory = errors.New("inventory down")
)

// fakeStore は、メモリの保存先。adapter の実装は、ここからは使えない。
type fakeStore struct {
	orders map[string]domain.Order
	// failAfter は、保存に失敗するまでの回数。マイナスなら、失敗しない
	failAfter int
}

func (s *fakeStore) InTx(ctx context.Context, fn func(context.Context, usecase.Tx) error) error {
	return fn(ctx, s)
}

func (s *fakeStore) Order(ctx context.Context, id string) (domain.Order, error) {
	return s.ReadOrder(ctx, id)
}

func (s *fakeStore) ReadOrder(_ context.Context, id string) (domain.Order, error) {
	order, ok := s.orders[id]
	if !ok {
		return domain.Order{}, usecase.ErrNotFound
	}
	return order, nil
}

func (s *fakeStore) SaveOrder(_ context.Context, order domain.Order) error {
	if s.failAfter == 0 {
		return errSave
	}
	s.failAfter--
	s.orders[order.ID()] = order
	return nil
}

func (s *fakeStore) UnfinishedIDs(_ context.Context, after string, limit int) ([]string, error) {
	var ids []string
	for id, order := range s.orders {
		if order.Unfinished() && id > after {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids[:min(limit, len(ids))], nil
}

// fakePrices は、決まった単価かエラーを返す価格のサービス。
type fakePrices struct {
	unitPrice int
	err       error
}

func (p fakePrices) UnitPrice(context.Context, string) (int, error) { return p.unitPrice, p.err }

// fakeInventory は、注文ごとに引き当てた数を持つ在庫。
type fakeInventory struct {
	reserved map[string]int
	err      error
}

func (i *fakeInventory) Reserve(_ context.Context, orderID, _ string, quantity int) error {
	if i.err == nil {
		i.reserved[orderID] = quantity
	}
	return i.err
}

func (i *fakeInventory) Release(_ context.Context, orderID string) error {
	if i.err == nil {
		delete(i.reserved, orderID)
	}
	return i.err
}

type fixture struct {
	store     *fakeStore
	inventory *fakeInventory
	logs      bytes.Buffer
	orders    *usecase.Orders
}

func newFixture(prices fakePrices) *fixture {
	f := &fixture{
		store:     &fakeStore{orders: map[string]domain.Order{}, failAfter: -1},
		inventory: &fakeInventory{reserved: map[string]int{}},
	}
	id := 0
	f.orders = usecase.NewOrders(usecase.Deps{
		Store: f.store, Prices: prices, Inventory: f.inventory,
		NewID:  func() string { id++; return fmt.Sprintf("o%03d", id) },
		Logger: slog.New(slog.NewTextHandler(&f.logs, nil)),
	})
	return f
}

func (f *fixture) wantStatus(t *testing.T, got domain.Order, want domain.OrderStatus) {
	t.Helper()
	if got.Status() != want || f.store.orders[got.ID()] != got {
		t.Errorf("注文 = %+v, 保存された注文 = %+v, want %q", got, f.store.orders[got.ID()], want)
	}
}

func TestPlaceAndCancel(t *testing.T) {
	f := newFixture(fakePrices{unitPrice: 120})
	order, err := f.orders.Place(t.Context(), "p1", 2)
	if err != nil {
		t.Fatal(err)
	}
	f.wantStatus(t, order, domain.OrderConfirmed)
	if order.UnitPrice() != 120 || f.inventory.reserved[order.ID()] != 2 {
		t.Errorf("単価 = %d, 引き当て = %v, want 120, 2", order.UnitPrice(), f.inventory.reserved)
	}
	if got, err := f.orders.Find(t.Context(), order.ID()); got != order || err != nil {
		t.Errorf("Find() = %+v, %v, want %+v", got, err, order)
	}

	canceled, err := f.orders.Cancel(t.Context(), order.ID())
	if err != nil {
		t.Fatal(err)
	}
	f.wantStatus(t, canceled, domain.OrderCanceled)
	if len(f.inventory.reserved) != 0 {
		t.Errorf("取り消したあとの引き当て = %v", f.inventory.reserved)
	}
	if _, err := f.orders.Cancel(t.Context(), order.ID()); !errors.Is(err, domain.ErrAlreadyCanceled) {
		t.Errorf("2回目の Cancel() error = %v, want %v", err, domain.ErrAlreadyCanceled)
	}
}

func TestPlaceErrors(t *testing.T) {
	tests := map[string]struct {
		quantity  int
		priceErr  error
		failAfter int
		want      error
	}{
		"数が正しくない":   {quantity: 0, failAfter: -1, want: domain.ErrInvalidOrder},
		"価格を取得できない": {quantity: 1, failAfter: -1, priceErr: usecase.ErrUnavailable, want: usecase.ErrUnavailable},
		"保存に失敗した":   {quantity: 1, failAfter: 0, want: errSave},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(fakePrices{err: tt.priceErr})
			f.store.failAfter = tt.failAfter
			if _, err := f.orders.Place(t.Context(), "p1", tt.quantity); !errors.Is(err, tt.want) {
				t.Errorf("Place() error = %v, want %v", err, tt.want)
			}
			// 注文を保存できなかったのに引き当てると、だれも戻さない
			if len(f.store.orders) != 0 || len(f.inventory.reserved) != 0 {
				t.Errorf("断った注文が残った: %+v, %v", f.store.orders, f.inventory.reserved)
			}
		})
	}
}

func TestPlaceRejectsInsufficientStock(t *testing.T) {
	f := newFixture(fakePrices{})
	f.inventory.err = fmt.Errorf("detail: %w", domain.ErrInsufficientStock)
	if _, err := f.orders.Place(t.Context(), "p1", 1); !errors.Is(err, domain.ErrInsufficientStock) {
		t.Errorf("Place() error = %v, want %v", err, domain.ErrInsufficientStock)
	}
	f.wantStatus(t, f.store.orders["o001"], domain.OrderRejected)
}

// どこで失敗しても途中の状態で残り、Resume が続きを終わらせることを確かめる。
func TestResume(t *testing.T) {
	for name, tt := range map[string]struct {
		inventoryErr error
		failAfter    int
	}{
		"在庫に頼めなかった":   {inventoryErr: errInventory, failAfter: -1},
		"結果を保存できなかった": {failAfter: 1},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(fakePrices{})
			f.inventory.err, f.store.failAfter = tt.inventoryErr, tt.failAfter
			order, err := f.orders.Place(t.Context(), "p1", 2)
			if err != nil {
				t.Fatal(err)
			}
			f.wantStatus(t, order, domain.OrderPending)
			if !strings.Contains(f.logs.String(), "order_id="+order.ID()) {
				t.Errorf("途中で止まった理由が記録されていない: %s", &f.logs)
			}
			f.resume(t)
			f.wantStatus(t, f.store.orders[order.ID()], domain.OrderConfirmed)

			f.inventory.err, f.store.failAfter = tt.inventoryErr, tt.failAfter
			canceling, err := f.orders.Cancel(t.Context(), order.ID())
			if err != nil {
				t.Fatal(err)
			}
			f.wantStatus(t, canceling, domain.OrderCanceling)
			f.resume(t)
			f.wantStatus(t, f.store.orders[order.ID()], domain.OrderCanceled)
			if len(f.inventory.reserved) != 0 {
				t.Errorf("取り消したあとの引き当て = %v", f.inventory.reserved)
			}
		})
	}
}

// resume は、直ったことにして、続きを進める。
func (f *fixture) resume(t *testing.T) {
	t.Helper()
	f.inventory.err, f.store.failAfter = nil, -1
	if err := f.orders.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// 1回に読む数より多くても、すべて進め、進められない注文があっても終わることを確かめる。
func TestResumeAll(t *testing.T) {
	f := newFixture(fakePrices{})
	f.inventory.err = errInventory
	for range 250 {
		if _, err := f.orders.Place(t.Context(), "p1", 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.orders.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.resume(t)
	if ids, err := f.store.UnfinishedIDs(t.Context(), "", 1); len(ids) != 0 || err != nil {
		t.Errorf("途中の注文が残った: %v, %v", ids, err)
	}
}

func TestResumeStopsWhenCanceled(t *testing.T) {
	f := newFixture(fakePrices{})
	f.inventory.err = errInventory
	for range 2 {
		if _, err := f.orders.Place(t.Context(), "p1", 1); err != nil {
			t.Fatal(err)
		}
	}
	f.logs.Reset()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := f.orders.Resume(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Resume() error = %v, want %v", err, context.Canceled)
	}
	if got := strings.Count(f.logs.String(), "order left unfinished"); got != 1 {
		t.Errorf("中断したあとも続けた: %s", &f.logs)
	}
}
