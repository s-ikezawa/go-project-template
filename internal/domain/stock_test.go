package domain_test

import (
	"errors"
	"testing"

	"github.com/s-ikezawa/go-project-template/internal/domain"
)

func TestNewStockRejectsInvalid(t *testing.T) {
	if _, err := domain.NewStock("", 1); !errors.Is(err, domain.ErrInvalidStock) {
		t.Errorf("商品がない: error = %v, want %v", err, domain.ErrInvalidStock)
	}
	if _, err := domain.NewStock("p1", -1); !errors.Is(err, domain.ErrInvalidStock) {
		t.Errorf("数がマイナス: error = %v, want %v", err, domain.ErrInvalidStock)
	}
}

func TestStockReserveAndRelease(t *testing.T) {
	stock, err := domain.NewStock("p1", 3)
	if err != nil {
		t.Fatal(err)
	}
	order, err := domain.PlaceOrder("o1", "p1", 2)
	if err != nil {
		t.Fatal(err)
	}

	reserved, err := stock.Reserve(order)
	if err != nil {
		t.Fatal(err)
	}
	if got := reserved.Available(); got != 1 {
		t.Errorf("引き当てたあとの Available() = %d, want 1", got)
	}
	if _, err := reserved.Reserve(order); !errors.Is(err, domain.ErrInsufficientStock) {
		t.Errorf("足りないときの Reserve() error = %v, want %v", err, domain.ErrInsufficientStock)
	}
	if got := reserved.Release(order).Available(); got != 3 {
		t.Errorf("戻したあとの Available() = %d, want 3", got)
	}
}
