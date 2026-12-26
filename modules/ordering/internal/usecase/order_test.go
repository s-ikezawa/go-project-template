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
	"testing/synctest"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/domain"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/usecase"
)

var (
	errRead      = errors.New("read failed")
	errSave      = errors.New("save failed")
	errInventory = errors.New("inventory down")
)

// fakeStore は、メモリの保存先。adapter の実装は、ここからは使えない。
type fakeStore struct {
	orders map[string]domain.Order
	// failAfter は、保存に失敗するまでの回数。マイナスなら、失敗しない
	failAfter int
	// unreadable は、読むと失敗する注文の番号
	unreadable string
	// stuck なら、一覧の返事をしない
	stuck bool
}

func (s *fakeStore) InTx(ctx context.Context, fn func(context.Context, usecase.Tx) error) error {
	return fn(ctx, s)
}

func (s *fakeStore) Order(ctx context.Context, id string) (domain.Order, error) {
	return s.ReadOrder(ctx, id)
}

func (s *fakeStore) ReadOrder(_ context.Context, id string) (domain.Order, error) {
	if id == s.unreadable {
		return domain.Order{}, errRead
	}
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

func (s *fakeStore) UnfinishedIDs(ctx context.Context, after string, limit int) ([]string, error) {
	if s.stuck {
		<-ctx.Done()
		return nil, ctx.Err()
	}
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
	// before は、頼まれるたびに最初に動く
	before func(ctx context.Context, orderID string) error
}

func (i *fakeInventory) Reserve(ctx context.Context, orderID, _ string, quantity int) error {
	if i.before != nil {
		if err := i.before(ctx, orderID); err != nil {
			return err
		}
	}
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
	f.placePending(t, 250)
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
	f.placePending(t, 2)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f.inventory.err = nil
	f.inventory.before = func(ctx context.Context, _ string) error {
		cancel()
		return ctx.Err()
	}
	if err := f.orders.Resume(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Resume() error = %v, want %v", err, context.Canceled)
	}
	// 止めるための中断は、失敗として記録しない
	if got := f.logs.String(); strings.Count(got, "order left unfinished") != 1 || strings.Contains(got, "level=ERROR") {
		t.Errorf("ログ = %s", got)
	}
}

// 1件が panic しても、返事をしなくても、読めなくても、ほかの注文は進むことを確かめる。
func TestResumeSkipsBrokenOrder(t *testing.T) {
	for name, broken := range map[string]func(context.Context) error{
		"panic する": func(context.Context) error { panic("bug") },
		"返事をしない": func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newFixture(fakePrices{})
				f.placePending(t, 3)
				f.inventory.before = func(ctx context.Context, id string) error {
					if id == "o002" {
						return broken(ctx)
					}
					return nil
				}
				f.resume(t)
				f.wantOnlyUnfinished(t, "o002")
			})
		})
	}
	t.Run("読めない", func(t *testing.T) {
		f := newFixture(fakePrices{})
		f.placePending(t, 3)
		f.store.unreadable = "o002"
		f.resume(t)
		f.wantOnlyUnfinished(t, "o002")
	})
}

// placePending は、在庫に頼めず、途中で止まった注文を n 件作る。
func (f *fixture) placePending(t *testing.T, n int) {
	t.Helper()
	f.inventory.err = errInventory
	for range n {
		if _, err := f.orders.Place(t.Context(), "p1", 1); err != nil {
			t.Fatal(err)
		}
	}
	f.logs.Reset()
}

func (f *fixture) wantOnlyUnfinished(t *testing.T, id string) {
	t.Helper()
	if ids, err := f.store.UnfinishedIDs(t.Context(), "", 10); !slices.Equal(ids, []string{id}) || err != nil {
		t.Errorf("途中の注文 = %v, %v, want %s だけ", ids, err, id)
	}
	if got := f.logs.String(); strings.Count(got, "level=ERROR") != 1 || !strings.Contains(got, "order_id="+id) {
		t.Errorf("ログ = %s", got)
	}
}

// 返事を待つ間に、ほかの処理が確定と取り消しまで進めても、古い注文で上書きしないことを確かめる。
// 上書きすると、在庫は戻ったのに注文は確定になり、売りすぎる。
func TestStaleOrderIsNotSaved(t *testing.T) {
	f := newFixture(fakePrices{})
	f.placePending(t, 1)
	f.inventory.err = nil
	first := true
	f.inventory.before = func(ctx context.Context, id string) error {
		if first {
			first = false
			if err := f.orders.Resume(ctx); err != nil {
				t.Error(err)
			}
			if _, err := f.orders.Cancel(ctx, id); err != nil {
				t.Error(err)
			}
		}
		return nil
	}
	f.resume(t)
	if got := f.store.orders["o001"].Status(); got != domain.OrderCanceled {
		t.Errorf("注文 = %q, want %q", got, domain.OrderCanceled)
	}
}

// 在庫が panic しても、保存した注文を途中の状態で返すことを確かめる。エラーにすると、相手がもう一度注文する。
func TestPlaceSurvivesPanic(t *testing.T) {
	f := newFixture(fakePrices{})
	f.inventory.before = func(context.Context, string) error { panic("bug") }
	order, err := f.orders.Place(t.Context(), "p1", 1)
	if err != nil {
		t.Fatal(err)
	}
	f.wantStatus(t, order, domain.OrderPending)
	f.wantOnlyUnfinished(t, order.ID())
}

func TestResumeGivesUpListing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(fakePrices{})
		f.store.stuck = true
		if err := f.orders.Resume(t.Context()); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Resume() error = %v, want %v", err, context.DeadlineExceeded)
		}
	})
}

// 相手が切ったあとでも、別の理由の失敗は ERROR で記録することを確かめる。
func TestFailureAfterCancelIsLoggedAsError(t *testing.T) {
	f := newFixture(fakePrices{})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f.inventory.before = func(context.Context, string) error {
		cancel()
		return errInventory
	}
	if _, err := f.orders.Place(ctx, "p1", 1); err != nil {
		t.Fatal(err)
	}
	f.wantOnlyUnfinished(t, "o001")
}
