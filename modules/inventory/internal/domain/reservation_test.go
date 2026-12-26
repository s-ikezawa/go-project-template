package domain_test

import (
	"errors"
	"testing"

	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/domain"
)

func TestNewReservationRejectsInvalid(t *testing.T) {
	for name, r := range map[string]domain.ReservationRecord{
		"番号がない": {ProductID: "p1", Quantity: 1},
		"商品がない": {ID: "r1", Quantity: 1},
		"数が0":   {ID: "r1", ProductID: "p1"},
	} {
		if _, err := domain.NewReservation(r.ID, r.ProductID, r.Quantity); !errors.Is(err, domain.ErrInvalidReservation) {
			t.Errorf("%s: error = %v, want %v", name, err, domain.ErrInvalidReservation)
		}
	}
}

func TestReservationAnswer(t *testing.T) {
	r := newReservation(t, 2)
	tests := map[string]struct {
		saved, requested domain.Reservation
		want             error
	}{
		"引き当て済み":  {saved: r, requested: r},
		"戻したあと":   {saved: r.Release(), requested: r},
		"断った":     {saved: r.Refuse(), requested: r, want: domain.ErrInsufficientStock},
		"数が前と違う":  {saved: r, requested: newReservation(t, 3), want: domain.ErrReservationMismatch},
		"断って数が違う": {saved: r.Refuse(), requested: newReservation(t, 1), want: domain.ErrReservationMismatch},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if err := tt.saved.Answer(tt.requested); !errors.Is(err, tt.want) {
				t.Errorf("Answer() = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestReconstructReservation(t *testing.T) {
	want := newReservation(t, 2).Release()
	record := domain.ReservationRecord{ID: "r1", ProductID: "p1", Quantity: 2, Status: domain.ReservationReleased}
	if got, err := domain.ReconstructReservation(record); got != want || err != nil {
		t.Errorf("ReconstructReservation() = %+v, %v, want %+v", got, err, want)
	}
	record.Status = "unknown"
	if _, err := domain.ReconstructReservation(record); !errors.Is(err, domain.ErrInvalidReservation) {
		t.Errorf("ReconstructReservation() error = %v, want %v", err, domain.ErrInvalidReservation)
	}
}
