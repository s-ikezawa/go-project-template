// Package ok は、要求の ctx を使うミドルウェアを、ctx を受け取る関数で組み立てる。
package ok

import "context"

type request interface{ Context() context.Context }

type handler func(r request) error

type verifier func(ctx context.Context) error

func auth(verify verifier) func(next handler) handler {
	return func(next handler) handler {
		return func(r request) error {
			if err := verify(r.Context()); err != nil {
				return err
			}
			return next(r)
		}
	}
}

// New は、入り口を作る。
func New(ctx context.Context, open func(context.Context) error, verify verifier, next handler) (func(r request) error, error) {
	if err := open(ctx); err != nil {
		return nil, err
	}
	return auth(verify)(next), nil
}
