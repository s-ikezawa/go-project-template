package domain_test

import (
	"errors"
	"testing"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/domain"
)

func newItem(t *testing.T, quantity int) domain.Item {
	t.Helper()
	item, err := domain.NewItem("p1", quantity)
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func placeOrder(t *testing.T, quantity int) domain.Order {
	t.Helper()
	order, err := domain.PlaceOrder("o1", newItem(t, quantity), 120)
	if err != nil {
		t.Fatal(err)
	}
	return order
}

func TestNewItem(t *testing.T) {
	tests := map[string]struct {
		productID string
		quantity  int
		want      error
	}{
		"正しい":    {productID: "p1", quantity: 1},
		"商品がない":  {quantity: 1, want: domain.ErrInvalidOrder},
		"数が0":    {productID: "p1", want: domain.ErrInvalidOrder},
		"数がマイナス": {productID: "p1", quantity: -1, want: domain.ErrInvalidOrder},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := domain.NewItem(tt.productID, tt.quantity); !errors.Is(err, tt.want) {
				t.Errorf("NewItem() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestPlaceOrder(t *testing.T) {
	item := newItem(t, 1)
	tests := map[string]struct {
		id        string
		item      domain.Item
		unitPrice int
		want      error
	}{
		"正しい注文":   {id: "o1", item: item, unitPrice: 120},
		"0円の注文":   {id: "o1", item: item},
		"番号がない":   {item: item, want: domain.ErrCorruptedOrder},
		"商品がない":   {id: "o1", want: domain.ErrCorruptedOrder},
		"単価がマイナス": {id: "o1", item: item, unitPrice: -1, want: domain.ErrCorruptedOrder},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := domain.PlaceOrder(tt.id, tt.item, tt.unitPrice)
			if !errors.Is(err, tt.want) {
				t.Fatalf("PlaceOrder() error = %v, want %v", err, tt.want)
			}
			if tt.want == nil && (got.Status() != domain.OrderPlaced || got.UnitPrice() != tt.unitPrice) {
				t.Errorf("PlaceOrder() = %+v", got)
			}
		})
	}
}

func TestOrderCancel(t *testing.T) {
	order := placeOrder(t, 1)

	canceled, err := order.Cancel()
	if err != nil {
		t.Fatal(err)
	}
	if canceled.Status() != domain.OrderCanceled {
		t.Errorf("Status() = %q, want %q", canceled.Status(), domain.OrderCanceled)
	}
	if order.Status() != domain.OrderPlaced {
		t.Errorf("元の注文が変わった: Status() = %q", order.Status())
	}

	if _, err := canceled.Cancel(); !errors.Is(err, domain.ErrAlreadyCanceled) {
		t.Errorf("2回目の Cancel() error = %v, want %v", err, domain.ErrAlreadyCanceled)
	}
}

func TestReconstructOrder(t *testing.T) {
	want, err := placeOrder(t, 2).Cancel()
	if err != nil {
		t.Fatal(err)
	}
	record := domain.OrderRecord{ID: "o1", ProductID: "p1", Quantity: 2, UnitPrice: 120, Status: domain.OrderCanceled}
	if got, err := domain.ReconstructOrder(record); got != want || err != nil {
		t.Errorf("ReconstructOrder() = %+v, %v, want %+v", got, err, want)
	}

	record.Status = "unknown"
	_, err = domain.ReconstructOrder(record)
	if !errors.Is(err, domain.ErrCorruptedOrder) || errors.Is(err, domain.ErrInvalidOrder) {
		t.Errorf("ReconstructOrder() error = %v, want %v", err, domain.ErrCorruptedOrder)
	}
}
