// Package memory は、注文をメモリに保存する。プログラムを終えると消える。
package memory

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/domain"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/usecase"
)

// Store は、usecase.Store の実装。同時に使ってよい。
type Store struct {
	mu   sync.Mutex
	data data
}

// data は、保存している中身。usecase.Tx の実装でもある。
type data struct{ orders map[string]domain.Order }

// NewStore は、空の保存先を作る。
func NewStore() *Store { return &Store{data: data{orders: map[string]domain.Order{}}} }

// InTx は、写しを変更し、fn が成功したときだけ入れ替える。fn の中で InTx を呼ぶと、終わらなくなる。
func (s *Store) InTx(ctx context.Context, fn func(ctx context.Context, tx usecase.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := data{orders: maps.Clone(s.data.orders)}
	if err := fn(ctx, next); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.data = next
	return nil
}

// ReadOrder は、今の注文を返す。
func (s *Store) ReadOrder(ctx context.Context, id string) (domain.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Order(ctx, id)
}

// UnfinishedIDs は、途中の注文の番号を、小さい順に返す。
func (s *Store) UnfinishedIDs(_ context.Context, after string, limit int) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var ids []string
	for id, order := range s.data.orders {
		if order.Unfinished() && id > after {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids[:min(limit, len(ids))], nil
}

func (d data) Order(_ context.Context, id string) (domain.Order, error) {
	order, ok := d.orders[id]
	if !ok {
		return domain.Order{}, usecase.ErrNotFound
	}
	return order, nil
}

func (d data) SaveOrder(_ context.Context, order domain.Order) error {
	d.orders[order.ID()] = order
	return nil
}
