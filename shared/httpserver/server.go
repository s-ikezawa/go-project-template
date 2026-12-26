// Package httpserver は、すべてのモジュールに共通の HTTP の処理を持つ。業務のことは知らない。
package httpserver

import (
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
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

// rejectOverlaps は、重なる道があれば panic する。Echo が見つけるのは、書き方までまったく同じ道だけ。
func rejectOverlaps(routes echo.Routes) {
	param := regexp.MustCompile(`([^\\]):[^/]*`)
	seen := map[string][]echo.RouteInfo{}
	for _, r := range routes {
		// 引数の名前の違い、* のあとの名前、先頭の / の有無をそろえる。\: は、文字としてのコロン
		path := "/" + strings.TrimPrefix(r.Path, "/")
		if before, _, ok := strings.Cut(path, "*"); ok {
			path = before + "*"
		}
		path = param.ReplaceAllString(path, "$1:")
		for _, other := range seen[path] {
			// Any は、すべてのメソッドと重なる
			if r.Method == other.Method || r.Method == echo.RouteAny || other.Method == echo.RouteAny {
				panic(fmt.Sprintf("httpserver: %s %s は、すでにある %s %s と重なっています", r.Method, r.Path, other.Method, other.Path))
			}
		}
		seen[path] = append(seen[path], r)
	}
}
