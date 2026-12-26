package usecase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/domain"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/usecase"
)

var errSave = errors.New("save failed")

// fakeStore は、1つの注文と在庫だけを持つ保存先。adapter の実装は、ここからは使えない。
type fakeStore struct {
	order    domain.Order
	stock    domain.Stock
	saveErr  error
	stockErr error
}

func (s *fakeStore) InTx(ctx context.Context, fn func(context.Context, usecase.Tx) error) error {
	return fn(ctx, s)
}

func (s *fakeStore) Order(_ context.Context, id string) (domain.Order, error) {
	if s.order.ID() != id {
		return domain.Order{}, usecase.ErrNotFound
	}
	return s.order, nil
}

func (s *fakeStore) Stock(_ context.Context, productID string) (domain.Stock, error) {
	if s.stock.ProductID() != productID {
		return domain.Stock{}, usecase.ErrNotFound
	}
	return s.stock, nil
}

func (s *fakeStore) SaveOrder(_ context.Context, order domain.Order) error {
	s.order = order
	return s.saveErr
}

func (s *fakeStore) SaveStock(_ context.Context, stock domain.Stock) error {
	if s.stockErr != nil {
		return s.stockErr
	}
	s.stock = stock
	return nil
}

// fakePrices は、決まった単価かエラーを返す価格のサービス。
type fakePrices struct {
	unitPrice int
	err       error
}

func (p fakePrices) UnitPrice(context.Context, string) (int, error) { return p.unitPrice, p.err }

// newFakeStore は、p1 の在庫が3つある保存先を作る。
func newFakeStore(t *testing.T) *fakeStore {
	t.Helper()
	stock, err := domain.NewStock("p1", 3)
	if err != nil {
		t.Fatal(err)
	}
	return &fakeStore{stock: stock}
}

func newID() string { return "o1" }

func TestPlaceAndCancel(t *testing.T) {
	store := newFakeStore(t)
	orders := usecase.NewOrders(store, fakePrices{unitPrice: 120}, newID)

	placed, err := orders.Place(t.Context(), "p1", 2)
	if err != nil {
		t.Fatal(err)
	}
	if got := placed.UnitPrice(); got != 120 {
		t.Errorf("UnitPrice() = %d, want 120", got)
	}
	if store.order != placed {
		t.Errorf("保存された注文 = %+v, want %+v", store.order, placed)
	}
	if got := store.stock.Available(); got != 1 {
		t.Errorf("引き当てたあとの在庫 = %d, want 1", got)
	}

	canceled, err := orders.Cancel(t.Context(), placed.ID())
	if err != nil {
		t.Fatal(err)
	}
	if canceled.Status() != domain.OrderCanceled || store.order != canceled {
		t.Errorf("取り消した注文 = %+v, 保存された注文 = %+v", canceled, store.order)
	}
	if got := store.stock.Available(); got != 3 {
		t.Errorf("取り消したあとの在庫 = %d, want 3", got)
	}
}

func TestPlaceErrors(t *testing.T) {
	tests := map[string]struct {
		productID string
		quantity  int
		saveErr   error
		priceErr  error
		want      error
	}{
		"数が正しくない":   {productID: "p1", quantity: 0, want: domain.ErrInvalidOrder},
		"在庫が足りない":   {productID: "p1", quantity: 4, want: domain.ErrInsufficientStock},
		"商品がない":     {productID: "p2", quantity: 1, want: usecase.ErrNotFound},
		"保存に失敗した":   {productID: "p1", quantity: 1, saveErr: errSave, want: errSave},
		"価格を取得できない": {productID: "p1", quantity: 1, priceErr: usecase.ErrUnavailable, want: usecase.ErrUnavailable},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			store := newFakeStore(t)
			store.saveErr = tt.saveErr
			_, err := usecase.NewOrders(store, fakePrices{err: tt.priceErr}, newID).Place(t.Context(), tt.productID, tt.quantity)
			if !errors.Is(err, tt.want) {
				t.Errorf("Place() error = %v, want %v", err, tt.want)
			}
			if tt.saveErr == nil && (store.order != domain.Order{} || store.stock.Available() != 3) {
				t.Errorf("断った注文が保存された: %+v, %+v", store.order, store.stock)
			}
		})
	}
}

func TestCancelErrors(t *testing.T) {
	orders := usecase.NewOrders(newFakeStore(t), fakePrices{}, newID)
	if _, err := orders.Cancel(t.Context(), "o1"); !errors.Is(err, usecase.ErrNotFound) {
		t.Errorf("注文がない: Cancel() error = %v, want %v", err, usecase.ErrNotFound)
	}

	if _, err := orders.Place(t.Context(), "p1", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := orders.Cancel(t.Context(), "o1"); err != nil {
		t.Fatal(err)
	}
	if _, err := orders.Cancel(t.Context(), "o1"); !errors.Is(err, domain.ErrAlreadyCanceled) {
		t.Errorf("2回目: Cancel() error = %v, want %v", err, domain.ErrAlreadyCanceled)
	}
}

func TestPlaceReturnsStockSaveError(t *testing.T) {
	store := newFakeStore(t)
	store.stockErr = errSave
	if _, err := usecase.NewOrders(store, fakePrices{}, newID).Place(t.Context(), "p1", 1); !errors.Is(err, errSave) {
		t.Errorf("Place() error = %v, want %v", err, errSave)
	}
}
