package usecase_test

import (
	"context"
	"errors"
	"maps"
	"testing"

	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/domain"
	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/usecase"
)

var errSave = errors.New("save failed")

// fakeStore は、メモリの保存先。adapter の実装は、ここからは使えない。
type fakeStore struct {
	usecase.Store

	stocks       map[string]domain.Stock
	reservations map[string]domain.Reservation
	saveErr      error
}

func (s *fakeStore) InTx(ctx context.Context, fn func(context.Context, usecase.Tx) error) error {
	next := &fakeStore{stocks: maps.Clone(s.stocks), reservations: maps.Clone(s.reservations), saveErr: s.saveErr}
	if err := fn(ctx, next); err != nil {
		return err
	}
	s.stocks, s.reservations = next.stocks, next.reservations
	return nil
}

func (s *fakeStore) Reservation(_ context.Context, id string) (domain.Reservation, error) {
	r, ok := s.reservations[id]
	if !ok {
		return domain.Reservation{}, usecase.ErrNotFound
	}
	return r, nil
}

func (s *fakeStore) AddReservation(_ context.Context, r domain.Reservation) error {
	s.reservations[r.ID()] = r
	return s.saveErr
}

func (s *fakeStore) UpdateReservation(_ context.Context, r domain.Reservation) error {
	s.reservations[r.ID()] = r
	return s.saveErr
}

func (s *fakeStore) Stock(_ context.Context, productID string) (domain.Stock, error) {
	stock, ok := s.stocks[productID]
	if !ok {
		return domain.Stock{}, usecase.ErrNotFound
	}
	return stock, nil
}

func (s *fakeStore) SaveStock(_ context.Context, stock domain.Stock) error {
	s.stocks[stock.ProductID()] = stock
	return nil
}

// newFakeStore は、p1 の在庫が3つある保存先を作る。
func newFakeStore(t *testing.T) *fakeStore {
	t.Helper()
	stock, err := domain.NewStock("p1", 3)
	if err != nil {
		t.Fatal(err)
	}
	return &fakeStore{stocks: map[string]domain.Stock{"p1": stock}, reservations: map[string]domain.Reservation{}}
}

func TestReserveAndReleaseOnce(t *testing.T) {
	store := newFakeStore(t)
	stocks := usecase.NewStocks(store)
	for range 2 {
		if err := stocks.Reserve(t.Context(), "r1", "p1", 2); err != nil {
			t.Fatal(err)
		}
		if got := store.stocks["p1"].Available(); got != 1 {
			t.Errorf("引き当てたあとの在庫 = %d, want 1", got)
		}
	}
	for range 2 {
		if err := stocks.Release(t.Context(), "r1"); err != nil {
			t.Fatal(err)
		}
		if got := store.stocks["p1"].Available(); got != 3 {
			t.Errorf("戻したあとの在庫 = %d, want 3", got)
		}
	}
}

// 一度断った番号は、あとで在庫が増えても断り、戻しても在庫が増えないことを確かめる。
func TestRefusalDoesNotChange(t *testing.T) {
	store := newFakeStore(t)
	stocks := usecase.NewStocks(store)
	for _, productID := range []string{"p1", "p2"} {
		id := "r-" + productID
		if err := stocks.Reserve(t.Context(), id, productID, 4); !errors.Is(err, domain.ErrInsufficientStock) {
			t.Fatalf("Reserve() error = %v, want %v", err, domain.ErrInsufficientStock)
		}
		more, err := domain.NewStock(productID, 100)
		if err != nil {
			t.Fatal(err)
		}
		store.stocks[productID] = more
		if err := stocks.Reserve(t.Context(), id, productID, 4); !errors.Is(err, domain.ErrInsufficientStock) {
			t.Errorf("在庫が増えたあとの Reserve() error = %v, want %v", err, domain.ErrInsufficientStock)
		}
		if err := stocks.Release(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		if got := store.stocks[productID].Available(); got != 100 {
			t.Errorf("在庫 = %d, want 100", got)
		}
	}
}

func TestStockErrors(t *testing.T) {
	store := newFakeStore(t)
	stocks := usecase.NewStocks(store)
	if err := stocks.Reserve(t.Context(), "r1", "p1", 0); !errors.Is(err, domain.ErrInvalidReservation) {
		t.Errorf("数が0: Reserve() error = %v, want %v", err, domain.ErrInvalidReservation)
	}
	if err := stocks.Release(t.Context(), "r1"); !errors.Is(err, usecase.ErrNotFound) {
		t.Errorf("引き当てていない: Release() error = %v, want %v", err, usecase.ErrNotFound)
	}
	store.saveErr = errSave
	if err := stocks.Reserve(t.Context(), "r1", "p1", 1); !errors.Is(err, errSave) {
		t.Errorf("保存に失敗した: Reserve() error = %v, want %v", err, errSave)
	}
}

// racingStore は、最初の1回だけ、同じ番号の引き当てを先に保存されてしまう保存先。
type racingStore struct {
	*fakeStore

	winner domain.Reservation
}

func (s *racingStore) InTx(ctx context.Context, fn func(context.Context, usecase.Tx) error) error {
	if _, ok := s.reservations[s.winner.ID()]; ok {
		return s.fakeStore.InTx(ctx, fn)
	}
	s.reservations[s.winner.ID()] = s.winner
	return usecase.ErrAlreadyExists
}

func TestReserveReadsWinner(t *testing.T) {
	winner, err := domain.NewReservation("r1", "p1", 2)
	if err != nil {
		t.Fatal(err)
	}
	store := &racingStore{fakeStore: newFakeStore(t), winner: winner}
	if err := usecase.NewStocks(store).Reserve(t.Context(), "r1", "p1", 2); err != nil {
		t.Errorf("Reserve() error = %v, want nil", err)
	}
	if got := store.stocks["p1"].Available(); got != 3 {
		t.Errorf("二重に引き当てた: 在庫 = %d, want 3", got)
	}
}
