package usecase

import "context"

// Inventory は、在庫を引き当てるほかのモジュールを表す。cmd でつなぐ。
//
// 途中で落ちたり時間切れになったりすると、成功したかどうかがわからないので、同じ注文で何度も呼ぶ。
// 実装は、同じ番号で何度呼ばれても1回分だけ動かし、いつも同じ答えを返す。
type Inventory interface {
	// Reserve は、注文の数を引き当てる。足りなければ domain.ErrInsufficientStock を返す。
	Reserve(ctx context.Context, orderID, productID string, quantity int) error
	// Release は、注文で引き当てた在庫を戻す。
	Release(ctx context.Context, orderID string) error
}
