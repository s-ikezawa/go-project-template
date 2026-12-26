// Package usecase は、業務の手順を持つ。必要な保存先は、ここでインターフェースとして決める。
package usecase

import (
	"context"
	"errors"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/domain"
)

// ErrNotFound は、求めたものが見つからなかったことを表す。Tx と Prices の実装が返す。
var ErrNotFound = errors.New("not found")

// Store は、注文の保存先を表す。実装は、storetest.Run で約束を守っているかを確かめる。
type Store interface {
	// InTx は、fn の中の変更をまとめて保存する。fn がエラーを返すか panic したら、何も保存しない。
	//
	// 同時に呼ばれても、1つずつ順に動かしたのと同じ結果にする。PostgreSQL の初期設定では守れない。
	// Order で読む行を SELECT ... FOR UPDATE でロックするか、SERIALIZABLE にして、衝突したらやり直す。
	//
	// ctx が終わっていたら保存せず、ctx.Err() を含むエラーを返す。database/sql は、ctx のエラーを返さないことがある。
	//
	// やり直す実装のために、fn は何度呼ばれても同じ結果になるように書く。外部のサービスは fn の中で呼ばない。
	InTx(ctx context.Context, fn func(ctx context.Context, tx Tx) error) error
	// ReadOrder は、見せるための注文を返す。DB では、書き込みを待たせないようにロックせずに読む（storetest は確かめない）。なければ ErrNotFound を返す。
	ReadOrder(ctx context.Context, id string) (domain.Order, error)
	// UnfinishedIDs は、Unfinished が true の注文のうち、番号が after より大きいものを、小さい順に limit 件まで返す。
	UnfinishedIDs(ctx context.Context, after string, limit int) ([]string, error)
}

// Tx は、まとめて保存する1回分の読み書きを表す。
type Tx interface {
	// Order は、保存した注文を返す。なければ ErrNotFound を返す。
	Order(ctx context.Context, id string) (domain.Order, error)
	// SaveOrder は、注文を保存する。同じ番号の注文があれば上書きする。
	SaveOrder(ctx context.Context, order domain.Order) error
}
