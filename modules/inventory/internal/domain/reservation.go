package domain

import (
	"errors"
	"fmt"
)

// 引き当ての決まりに反したときのエラー。
var (
	ErrInvalidReservation = errors.New("invalid reservation")
	// ErrReservationMismatch は、前と同じ番号で、違う中身の引き当てを頼まれたことを表す。
	ErrReservationMismatch = errors.New("reservation id already used for another request")
)

// ReservationStatus は、引き当ての状態を表す。
type ReservationStatus string

// 引き当ての状態。断った引き当ても残す。同じ番号でもう一度頼まれたときに、同じ答えを返すため。
const (
	ReservationReserved ReservationStatus = "reserved"
	ReservationRefused  ReservationStatus = "refused"
	ReservationReleased ReservationStatus = "released"
)

// Reservation は、1つの商品の引き当てを表す。番号は、頼む側が決める。
type Reservation struct {
	id        string
	productID string
	quantity  int
	status    ReservationStatus
}

// NewReservation は、新しい引き当てを作る。
func NewReservation(id, productID string, quantity int) (Reservation, error) {
	if id == "" || productID == "" {
		return Reservation{}, fmt.Errorf("%w: id and product id are required", ErrInvalidReservation)
	}
	if quantity <= 0 {
		return Reservation{}, fmt.Errorf("%w: quantity must be positive, got %d", ErrInvalidReservation, quantity)
	}
	return Reservation{id: id, productID: productID, quantity: quantity, status: ReservationReserved}, nil
}

// ReservationRecord は、保存する引き当ての値。
type ReservationRecord struct {
	ID        string
	ProductID string
	Quantity  int
	Status    ReservationStatus
}

// ReconstructReservation は、保存した値から引き当てを組み立て直す。repository だけが使う。
func ReconstructReservation(r ReservationRecord) (Reservation, error) {
	switch r.Status {
	case ReservationReserved, ReservationRefused, ReservationReleased:
	default:
		return Reservation{}, fmt.Errorf("%w: id %q, status %q", ErrInvalidReservation, r.ID, r.Status)
	}
	return Reservation{id: r.ID, productID: r.ProductID, quantity: r.Quantity, status: r.Status}, nil
}

// ID は、引き当ての番号を返す。
func (r Reservation) ID() string { return r.id }

// ProductID は、商品の番号を返す。
func (r Reservation) ProductID() string { return r.productID }

// Quantity は、引き当てた数を返す。
func (r Reservation) Quantity() int { return r.quantity }

// Status は、引き当ての状態を返す。
func (r Reservation) Status() ReservationStatus { return r.status }

// Refuse は、断った引き当てを返す。
func (r Reservation) Refuse() Reservation {
	r.status = ReservationRefused
	return r
}

// Release は、在庫に戻した引き当てを返す。
func (r Reservation) Release() Reservation {
	r.status = ReservationReleased
	return r
}

// Answer は、requested を頼まれたときの答えを返す。前と同じ頼みなら、何度でも同じ答えになる。
func (r Reservation) Answer(requested Reservation) error {
	if r.productID != requested.productID || r.quantity != requested.quantity {
		return fmt.Errorf("%w: id %q", ErrReservationMismatch, r.id)
	}
	if r.status == ReservationRefused {
		return ErrInsufficientStock
	}
	return nil
}
