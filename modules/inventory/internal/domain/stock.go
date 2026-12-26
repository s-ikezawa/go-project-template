// Package domain は、在庫と引き当ての業務の決まりを持つ。通信や保存の方法は知らない。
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

// Reserve は、引き当てた分を減らした在庫を返す。
func (s Stock) Reserve(r Reservation) (Stock, error) {
	if r.Quantity() > s.available {
		return Stock{}, fmt.Errorf("%w: requested %d, available %d", ErrInsufficientStock, r.Quantity(), s.available)
	}
	s.available -= r.Quantity()
	return s, nil
}

// Release は、引き当てた分を戻した在庫を返す。
func (s Stock) Release(r Reservation) Stock {
	s.available += r.Quantity()
	return s
}
