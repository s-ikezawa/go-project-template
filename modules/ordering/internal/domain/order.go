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

// ErrCorruptedOrder は、注文の番号や単価、保存されていた値が正しくないことを表す。相手の入力の間違いではない。
var ErrCorruptedOrder = errors.New("corrupted order")

// InvalidOrderError は、注文を受けられない理由を持つ。ErrInvalidOrder として判定できる。
// 理由は相手にそのまま見せるので、内部の事情を書かない。
type InvalidOrderError struct{ reason string }

func invalidOrder(format string, args ...any) error {
	return InvalidOrderError{reason: fmt.Sprintf(format, args...)}
}

func (e InvalidOrderError) Error() string { return ErrInvalidOrder.Error() + ": " + e.reason }

func (InvalidOrderError) Unwrap() error { return ErrInvalidOrder }

// OrderStatus は、注文の状態を表す。
type OrderStatus string

// 注文の状態。取り消した注文は、元に戻せない。
const (
	OrderPlaced   OrderStatus = "placed"
	OrderCanceled OrderStatus = "canceled"
)

// Item は、注文する商品と数を表す。
type Item struct {
	productID string
	quantity  int
}

// NewItem は、注文する商品と数を確かめる。
func NewItem(productID string, quantity int) (Item, error) {
	if productID == "" {
		return Item{}, invalidOrder("product id is required")
	}
	if quantity <= 0 {
		return Item{}, invalidOrder("quantity must be positive, got %d", quantity)
	}
	return Item{productID: productID, quantity: quantity}, nil
}

// Order は、1つの商品への注文を表す。変更するメソッドは、元の値を変えずに新しい注文を返す。
type Order struct {
	id        string
	item      Item
	unitPrice int
	status    OrderStatus
}

// PlaceOrder は、新しい注文を作る。単価は、注文したときの円の金額で、あとから変わらない。
func PlaceOrder(id string, item Item, unitPrice int) (Order, error) {
	if id == "" || item == (Item{}) {
		return Order{}, fmt.Errorf("%w: id and item are required", ErrCorruptedOrder)
	}
	if unitPrice < 0 {
		return Order{}, fmt.Errorf("%w: unit price must not be negative, got %d", ErrCorruptedOrder, unitPrice)
	}
	return Order{id: id, item: item, unitPrice: unitPrice, status: OrderPlaced}, nil
}

// OrderRecord は、保存する注文の値。
type OrderRecord struct {
	ID        string
	ProductID string
	Quantity  int
	UnitPrice int
	Status    OrderStatus
}

// ReconstructOrder は、保存した値から注文を組み立て直す。repository だけが使う。取り消した注文を元に戻す操作ではない。
// 新しい注文の決まりは確かめない。あとから決まりを厳しくしても、前の注文を読める。
func ReconstructOrder(r OrderRecord) (Order, error) {
	switch r.Status {
	case OrderPlaced, OrderCanceled:
	default:
		return Order{}, fmt.Errorf("%w: id %q, status %q", ErrCorruptedOrder, r.ID, r.Status)
	}
	return Order{
		id:        r.ID,
		item:      Item{productID: r.ProductID, quantity: r.Quantity},
		unitPrice: r.UnitPrice,
		status:    r.Status,
	}, nil
}

// ID は、注文の番号を返す。
func (o Order) ID() string { return o.id }

// ProductID は、注文した商品の番号を返す。
func (o Order) ProductID() string { return o.item.productID }

// Quantity は、注文した数を返す。
func (o Order) Quantity() int { return o.item.quantity }

// UnitPrice は、注文したときの単価を円で返す。
func (o Order) UnitPrice() int { return o.unitPrice }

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
