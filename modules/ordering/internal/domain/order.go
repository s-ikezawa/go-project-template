// Package domain は、注文の業務の決まりを持つ。通信や保存の方法は知らない。
package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 注文の決まりに反したときのエラー。
var (
	ErrInvalidOrder      = errors.New("invalid order")
	ErrInsufficientStock = errors.New("insufficient stock")
	ErrNotConfirmed      = errors.New("order not confirmed")
	ErrAlreadyCanceled   = errors.New("order already canceled")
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

// 注文の状態。在庫はほかのモジュールが持つので、1回の保存では終わらない。頼む前の状態を先に保存し、結果を受けて進める。
//
//	pending ─→ confirmed ─→ canceling ─→ canceled
//	       └─→ rejected
//
// pending と canceling は途中の状態。プログラムが落ちてここで止まっても、あとから続きを進められる。
const (
	// OrderPending は、在庫の引き当てを待っている。
	OrderPending OrderStatus = "pending"
	// OrderConfirmed は、在庫を引き当てて、注文が決まった。
	OrderConfirmed OrderStatus = "confirmed"
	// OrderRejected は、在庫が足りず、注文を断った。
	OrderRejected OrderStatus = "rejected"
	// OrderCanceling は、取り消しを受け、在庫を戻すのを待っている。
	OrderCanceling OrderStatus = "canceling"
	// OrderCanceled は、在庫を戻し、取り消しが終わった。
	OrderCanceled OrderStatus = "canceled"
)

// OrderStatuses は、すべての状態を返す。状態を足したら、ここにも足す。忘れると、保存した注文を ReconstructOrder が読めない。
// storetest は、この一覧を使って、保存先がどの状態も扱えることを確かめる。
func OrderStatuses() []OrderStatus {
	return []OrderStatus{OrderPending, OrderConfirmed, OrderRejected, OrderCanceling, OrderCanceled}
}

// maxQuantity は、1回に注文できる数の上限。受けた数は在庫のモジュールにも渡すので、どこかで扱えない大きさになると、
// 引き当てに失敗し続け、注文が途中のまま残る。
const maxQuantity = 10_000

// maxProductIDBytes は、商品の番号の長さの上限。長すぎる番号や NULL を含む番号を、保存先や価格サービスまで届けない。
// 届けると、相手の入力の間違いが、こちらの失敗として記録される。
const maxProductIDBytes = 100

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
	if len(productID) > maxProductIDBytes {
		return Item{}, invalidOrder("product id must be at most %d bytes", maxProductIDBytes)
	}
	if !utf8.ValidString(productID) || strings.ContainsFunc(productID, unicode.IsControl) {
		return Item{}, invalidOrder("product id must not contain control characters")
	}
	if quantity <= 0 {
		return Item{}, invalidOrder("quantity must be positive, got %d", quantity)
	}
	if quantity > maxQuantity {
		return Item{}, invalidOrder("quantity must be at most %d, got %d", maxQuantity, quantity)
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

// PlaceOrder は、在庫の引き当てを待つ、新しい注文を作る。単価は、注文したときの円の金額で、あとから変わらない。
func PlaceOrder(id string, item Item, unitPrice int) (Order, error) {
	if id == "" || item == (Item{}) {
		return Order{}, fmt.Errorf("%w: id and item are required", ErrCorruptedOrder)
	}
	if unitPrice < 0 {
		return Order{}, fmt.Errorf("%w: unit price must not be negative, got %d", ErrCorruptedOrder, unitPrice)
	}
	return Order{id: id, item: item, unitPrice: unitPrice, status: OrderPending}, nil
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
	if !slices.Contains(OrderStatuses(), r.Status) {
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

// Unfinished は、続きを進める必要があるかどうかを返す。
func (o Order) Unfinished() bool {
	switch o.status {
	case OrderPending, OrderCanceling:
		return true
	case OrderConfirmed, OrderRejected, OrderCanceled:
	}
	return false
}

// Confirm は、在庫を引き当てたあとの注文を返す。
// 同じ注文を2つの処理が同時に進めることがあるので、先に進んだ注文は変えない。Reject と FinishCancel も同じ。
func (o Order) Confirm() Order { return o.advance(OrderPending, OrderConfirmed) }

// Reject は、在庫が足りずに断った注文を返す。
func (o Order) Reject() Order { return o.advance(OrderPending, OrderRejected) }

// FinishCancel は、在庫を戻したあとの注文を返す。
func (o Order) FinishCancel() Order { return o.advance(OrderCanceling, OrderCanceled) }

func (o Order) advance(from, to OrderStatus) Order {
	if o.status == from {
		o.status = to
	}
	return o
}

// Cancel は、取り消しを受けた注文を返す。在庫を戻したら FinishCancel で終える。
func (o Order) Cancel() (Order, error) {
	switch o.status {
	case OrderConfirmed:
		o.status = OrderCanceling
		return o, nil
	case OrderCanceling, OrderCanceled:
		return Order{}, ErrAlreadyCanceled
	case OrderPending, OrderRejected:
	}
	return Order{}, ErrNotConfirmed
}
