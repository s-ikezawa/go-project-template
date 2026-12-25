package domain_test

import (
	"errors"
	"testing"

	"github.com/s-ikezawa/go-project-template/internal/domain"
)

func TestPlaceOrder(t *testing.T) {
	tests := map[string]struct {
		id, productID string
		quantity      int
		want          error
	}{
		"正しい注文":  {id: "o1", productID: "p1", quantity: 1},
		"番号がない":  {productID: "p1", quantity: 1, want: domain.ErrInvalidOrder},
		"商品がない":  {id: "o1", quantity: 1, want: domain.ErrInvalidOrder},
		"数が0":    {id: "o1", productID: "p1", want: domain.ErrInvalidOrder},
		"数がマイナス": {id: "o1", productID: "p1", quantity: -1, want: domain.ErrInvalidOrder},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := domain.PlaceOrder(tt.id, tt.productID, tt.quantity)
			if !errors.Is(err, tt.want) {
				t.Fatalf("PlaceOrder() error = %v, want %v", err, tt.want)
			}
			if tt.want == nil && got.Status() != domain.OrderPlaced {
				t.Errorf("Status() = %q, want %q", got.Status(), domain.OrderPlaced)
			}
		})
	}
}

func TestOrderCancel(t *testing.T) {
	order, err := domain.PlaceOrder("o1", "p1", 1)
	if err != nil {
		t.Fatal(err)
	}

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
