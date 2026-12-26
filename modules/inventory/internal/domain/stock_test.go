package domain_test

import (
	"errors"
	"testing"

	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/domain"
)

func newReservation(t *testing.T, quantity int) domain.Reservation {
	t.Helper()
	r, err := domain.NewReservation("r1", "p1", quantity)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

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
	r := newReservation(t, 2)

	reserved, err := stock.Reserve(r)
	if err != nil {
		t.Fatal(err)
	}
	if got := reserved.Available(); got != 1 {
		t.Errorf("引き当てたあとの Available() = %d, want 1", got)
	}
	if _, err := reserved.Reserve(r); !errors.Is(err, domain.ErrInsufficientStock) {
		t.Errorf("足りないときの Reserve() error = %v, want %v", err, domain.ErrInsufficientStock)
	}
	if got := reserved.Release(r).Available(); got != 3 {
		t.Errorf("戻したあとの Available() = %d, want 3", got)
	}
}
