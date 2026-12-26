// Package httpserver は、すべてのモジュールに共通の HTTP の処理を持つ。業務のことは知らない。
package httpserver

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"
)

// Routes は、モジュールが自分の API を登録するための口。道がほかのモジュールと重なると、New が panic する。/orders/:id と /orders/:order_id のように、名前だけ違うものも重なりと見なす。
type Routes interface {
	RegisterRoutes(e *echo.Echo)
}

// New は、すべてのモジュールの API をまとめて返す。
func New(logger *slog.Logger, modules ...Routes) http.Handler {
	e := echo.NewWithConfig(echo.Config{
		Logger: logger, HTTPErrorHandler: handleError,
		// Group にミドルウェアを付けると足される、404 用の道をなくす。あると、メソッドの違いが 405 ではなく 404 になる。
		// 全体のミドルウェアは e.Use で付けるので、道がないときにも動く
		NoGroupAutoRegister404Routes: true,
		// 何も渡さないと、同じ道をあとから登録したモジュールが、黙って前のモジュールの API を奪う
		Router: echo.NewRouter(echo.RouterConfig{
			AllowOverwritingRoute: false,
			// SKU%3A1 のような番号を、c.Param が SKU:1 で返すようにする
			UnescapePathParamValues: true,
		}),
	})
	e.Use(middlewares(logger)...)
	for _, module := range modules {
		module.RegisterRoutes(e)
	}
	rejectOverlaps(e.Router().Routes())
	return e
}

// rejectOverlaps は、重なる道があれば panic する。Echo は、:id と :order_id のように名前だけ違う道の重なりを見つけない。
func rejectOverlaps(routes echo.Routes) {
	seen := map[string]string{}
	for _, r := range routes {
		segments := strings.Split(r.Path, "/")
		for i, segment := range segments {
			if name, _, ok := strings.Cut(segment, ":"); ok {
				segments[i] = name + ":"
			}
		}
		key := r.Method + " " + strings.Join(segments, "/")
		if other, ok := seen[key]; ok {
			panic(fmt.Sprintf("httpserver: %s %s は、すでにある %s と重なっています", r.Method, r.Path, other))
		}
		seen[key] = r.Path
	}
}
