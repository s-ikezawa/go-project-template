// Package memory は、在庫と引き当てをメモリに保存する。プログラムを終えると消える。
package memory

import (
	"context"
	"maps"
	"sync"

	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/domain"
	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/usecase"
)

// Store は、usecase.Store の実装。同時に使ってよい。
type Store struct {
	mu   sync.Mutex
	data data
}

// data は、保存している中身。usecase.Tx の実装でもある。
type data struct {
	stocks       map[string]domain.Stock
	reservations map[string]domain.Reservation
}

// NewStore は、最初の在庫を入れた保存先を作る。
func NewStore(stocks ...domain.Stock) *Store {
	d := data{stocks: map[string]domain.Stock{}, reservations: map[string]domain.Reservation{}}
	for _, stock := range stocks {
		d.stocks[stock.ProductID()] = stock
	}
	return &Store{data: d}
}

// InTx は、写しを変更し、fn が成功したときだけ入れ替える。fn の中で InTx を呼ぶと、終わらなくなる。
func (s *Store) InTx(ctx context.Context, fn func(ctx context.Context, tx usecase.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := data{stocks: maps.Clone(s.data.stocks), reservations: maps.Clone(s.data.reservations)}
	if err := fn(ctx, next); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.data = next
	return nil
}

// ReadStock は、今の在庫を返す。
func (s *Store) ReadStock(ctx context.Context, productID string) (domain.Stock, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Stock(ctx, productID)
}

func (d data) Reservation(_ context.Context, id string) (domain.Reservation, error) {
	r, ok := d.reservations[id]
	if !ok {
		return domain.Reservation{}, usecase.ErrNotFound
	}
	return r, nil
}

func (d data) AddReservation(_ context.Context, r domain.Reservation) error {
	if _, ok := d.reservations[r.ID()]; ok {
		return usecase.ErrAlreadyExists
	}
	d.reservations[r.ID()] = r
	return nil
}

func (d data) UpdateReservation(_ context.Context, r domain.Reservation) error {
	d.reservations[r.ID()] = r
	return nil
}

func (d data) Stock(_ context.Context, productID string) (domain.Stock, error) {
	stock, ok := d.stocks[productID]
	if !ok {
		return domain.Stock{}, usecase.ErrNotFound
	}
	return stock, nil
}

func (d data) SaveStock(_ context.Context, stock domain.Stock) error {
	d.stocks[stock.ProductID()] = stock
	return nil
}
