// Package domain は、注文と在庫の業務の決まりを持つ。通信や保存の方法は知らない。
package domain

import (
	"errors"
	"fmt"
)

// 注文の決まりに反したときのエラー。
var (
	ErrInvalidOrder    = errors.New("invalid order")
	ErrAlreadyCanceled = errors.New("order already canceled")
)

// OrderStatus は、注文の状態を表す。
type OrderStatus string

// 注文の状態。取り消した注文は、元に戻せない。
const (
	OrderPlaced   OrderStatus = "placed"
	OrderCanceled OrderStatus = "canceled"
)

// Order は、1つの商品への注文を表す。変更するメソッドは、元の値を変えずに新しい注文を返す。
type Order struct {
	id        string
	productID string
	quantity  int
	status    OrderStatus
}

// PlaceOrder は、新しい注文を作る。
func PlaceOrder(id, productID string, quantity int) (Order, error) {
	if id == "" || productID == "" {
		return Order{}, fmt.Errorf("%w: id and product id are required", ErrInvalidOrder)
	}
	if quantity <= 0 {
		return Order{}, fmt.Errorf("%w: quantity must be positive, got %d", ErrInvalidOrder, quantity)
	}
	return Order{id: id, productID: productID, quantity: quantity, status: OrderPlaced}, nil
}

// ID は、注文の番号を返す。
func (o Order) ID() string { return o.id }

// ProductID は、注文した商品の番号を返す。
func (o Order) ProductID() string { return o.productID }

// Quantity は、注文した数を返す。
func (o Order) Quantity() int { return o.quantity }

// Status は、注文の状態を返す。
func (o Order) Status() OrderStatus { return o.status }

// Cancel は、取り消した注文を返す。
func (o Order) Cancel() (Order, error) {
	if o.status == OrderCanceled {
		return Order{}, ErrAlreadyCanceled
	}
	o.status = OrderCanceled
	return o, nil
}
