package domain

import (
	"errors"
	"fmt"
)

// 在庫の決まりに反したときのエラー。
var (
	ErrInvalidStock      = errors.New("invalid stock")
	ErrInsufficientStock = errors.New("insufficient stock")
)

// Stock は、1つの商品の在庫を表す。変更するメソッドは、元の値を変えずに新しい在庫を返す。
type Stock struct {
	productID string
	available int
}

// NewStock は、在庫を作る。
func NewStock(productID string, available int) (Stock, error) {
	if productID == "" {
		return Stock{}, fmt.Errorf("%w: product id is required", ErrInvalidStock)
	}
	if available < 0 {
		return Stock{}, fmt.Errorf("%w: available must not be negative, got %d", ErrInvalidStock, available)
	}
	return Stock{productID: productID, available: available}, nil
}

// ProductID は、商品の番号を返す。
func (s Stock) ProductID() string { return s.productID }

// Available は、引き当てられる数を返す。
func (s Stock) Available() int { return s.available }

// Reserve は、注文の数を引き当てた在庫を返す。
func (s Stock) Reserve(o Order) (Stock, error) {
	if o.Quantity() > s.available {
		return Stock{}, fmt.Errorf("%w: requested %d, available %d", ErrInsufficientStock, o.Quantity(), s.available)
	}
	s.available -= o.Quantity()
	return s, nil
}

// Release は、注文の数を戻した在庫を返す。
func (s Stock) Release(o Order) Stock {
	s.available += o.Quantity()
	return s
}
