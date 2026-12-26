package domain_test

import (
	"errors"
	"strings"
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
		"正しい":      {productID: "p1", quantity: 1},
		"商品がない":    {quantity: 1, want: domain.ErrInvalidOrder},
		"番号が上限":    {productID: strings.Repeat("x", 100), quantity: 1},
		"番号が長すぎる":  {productID: strings.Repeat("x", 101), quantity: 1, want: domain.ErrInvalidOrder},
		"番号に改行":    {productID: "p\n1", quantity: 1, want: domain.ErrInvalidOrder},
		"番号が壊れている": {productID: "p\xff", quantity: 1, want: domain.ErrInvalidOrder},
		"番号が日本語":   {productID: "靴:1", quantity: 1},
		"数が0":      {productID: "p1", want: domain.ErrInvalidOrder},
		"数がマイナス":   {productID: "p1", quantity: -1, want: domain.ErrInvalidOrder},
		"数が上限":     {productID: "p1", quantity: 10_000},
		"数が多すぎる":   {productID: "p1", quantity: 10_001, want: domain.ErrInvalidOrder},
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
			if tt.want == nil && (got.Status() != domain.OrderPending || got.UnitPrice() != tt.unitPrice) {
				t.Errorf("PlaceOrder() = %+v", got)
			}
		})
	}
}

func TestOrderTransitions(t *testing.T) {
	pending := placeOrder(t, 1)
	confirmed := pending.Confirm()
	canceling, err := confirmed.Cancel()
	if err != nil {
		t.Fatal(err)
	}
	canceled := canceling.FinishCancel()

	// want は、Confirm、Reject、FinishCancel を順に呼んだあとの状態
	for name, tt := range map[string]struct {
		order      domain.Order
		want       [3]domain.OrderStatus
		cancelErr  error
		unfinished bool
	}{
		"pending": {
			order: pending, want: [3]domain.OrderStatus{"confirmed", "rejected", "pending"},
			cancelErr: domain.ErrNotConfirmed, unfinished: true,
		},
		"confirmed": {order: confirmed, want: [3]domain.OrderStatus{"confirmed", "confirmed", "confirmed"}},
		"rejected": {
			order: pending.Reject(), want: [3]domain.OrderStatus{"rejected", "rejected", "rejected"},
			cancelErr: domain.ErrNotConfirmed,
		},
		"canceling": {
			order: canceling, want: [3]domain.OrderStatus{"canceling", "canceling", "canceled"},
			cancelErr: domain.ErrAlreadyCanceled, unfinished: true,
		},
		"canceled": {
			order: canceled, want: [3]domain.OrderStatus{"canceled", "canceled", "canceled"},
			cancelErr: domain.ErrAlreadyCanceled,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := [3]domain.OrderStatus{tt.order.Confirm().Status(), tt.order.Reject().Status(), tt.order.FinishCancel().Status()}
			if got != tt.want || string(tt.order.Status()) != name {
				t.Errorf("元 = %q, 進めたあと = %q, want %q", tt.order.Status(), got, tt.want)
			}
			if _, err := tt.order.Cancel(); !errors.Is(err, tt.cancelErr) {
				t.Errorf("Cancel() error = %v, want %v", err, tt.cancelErr)
			}
			if got := tt.order.Unfinished(); got != tt.unfinished {
				t.Errorf("Unfinished() = %v, want %v", got, tt.unfinished)
			}
		})
	}
}

func TestReconstructOrder(t *testing.T) {
	want := placeOrder(t, 2).Reject()
	record := domain.OrderRecord{ID: "o1", ProductID: "p1", Quantity: 2, UnitPrice: 120, Status: domain.OrderRejected}
	if got, err := domain.ReconstructOrder(record); got != want || err != nil {
		t.Errorf("ReconstructOrder() = %+v, %v, want %+v", got, err, want)
	}

	record.Status = "unknown"
	_, err := domain.ReconstructOrder(record)
	if !errors.Is(err, domain.ErrCorruptedOrder) || errors.Is(err, domain.ErrInvalidOrder) {
		t.Errorf("ReconstructOrder() error = %v, want %v", err, domain.ErrCorruptedOrder)
	}
}
