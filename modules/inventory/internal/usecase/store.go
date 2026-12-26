// Package usecase は、在庫の手順を持つ。必要な保存先は、ここでインターフェースとして決める。
package usecase

import (
	"context"
	"errors"

	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/domain"
)

// 保存先が返すエラー。
var (
	// ErrNotFound は、求めたものが見つからなかったことを表す。
	ErrNotFound = errors.New("not found")
	// ErrAlreadyExists は、同じ番号のものが、すでにあることを表す。
	ErrAlreadyExists = errors.New("already exists")
)

// Store は、在庫と引き当ての保存先を表す。実装は、storetest.Run で約束を守っているかを確かめる。
type Store interface {
	// InTx は、fn の中の変更をまとめて保存する。fn がエラーを返すか panic したら、何も保存しない。
	//
	// 同時に呼ばれても、1つずつ順に動かしたのと同じ結果にする。PostgreSQL の初期設定では守れない。
	// Reservation と Stock の両方で、読む行を SELECT ... FOR UPDATE でロックするか、SERIALIZABLE にして、衝突したらやり直す。
	//
	// ctx が終わっていたら保存せず、ctx.Err() を含むエラーを返す。database/sql は、ctx のエラーを返さないことがある。
	//
	// やり直す実装のために、fn は何度呼ばれても同じ結果になるように書く。外部のサービスは fn の中で呼ばない。
	InTx(ctx context.Context, fn func(ctx context.Context, tx Tx) error) error
	// ReadStock は、見せるための在庫を返す。ロックしないので、書き込みを待たせない。なければ ErrNotFound を返す。
	ReadStock(ctx context.Context, productID string) (domain.Stock, error)
}

// Tx は、まとめて保存する1回分の読み書きを表す。
type Tx interface {
	// Reservation は、保存した引き当てを返す。なければ ErrNotFound を返す。
	Reservation(ctx context.Context, id string) (domain.Reservation, error)
	// AddReservation は、新しい引き当てを保存する。同じ番号があれば、上書きせずに ErrAlreadyExists を返す。
	// ない行はロックできないので、同時に来た同じ番号は、ここで見つける。
	AddReservation(ctx context.Context, r domain.Reservation) error
	// UpdateReservation は、保存してある引き当てを上書きする。
	UpdateReservation(ctx context.Context, r domain.Reservation) error
	// Stock は、商品の在庫を返す。なければ ErrNotFound を返す。
	Stock(ctx context.Context, productID string) (domain.Stock, error)
	// SaveStock は、在庫を保存する。同じ商品の在庫があれば上書きする。
	SaveStock(ctx context.Context, stock domain.Stock) error
}
