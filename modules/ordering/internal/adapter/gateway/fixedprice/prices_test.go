package fixedprice_test

import (
	"errors"
	"testing"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/adapter/gateway/fixedprice"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/usecase"
)

func TestUnitPrice(t *testing.T) {
	prices := fixedprice.New(map[string]int{"p1": 120})
	if got, err := prices.UnitPrice(t.Context(), "p1"); got != 120 || err != nil {
		t.Errorf("UnitPrice() = %d, %v, want 120, nil", got, err)
	}
	if _, err := prices.UnitPrice(t.Context(), "p2"); !errors.Is(err, usecase.ErrNotFound) {
		t.Errorf("UnitPrice() error = %v, want %v", err, usecase.ErrNotFound)
	}
}
