// Package httpserver は、すべてのモジュールに共通の HTTP の処理を持つ。業務のことは知らない。
package httpserver

import (
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
)

// Routes は、モジュールが自分の API を登録するための口。道がほかのモジュールと重なると、New が panic する。
type Routes interface {
	RegisterRoutes(e *echo.Echo)
}

// New は、すべてのモジュールの API をまとめて返す。
func New(logger *slog.Logger, modules ...Routes) http.Handler {
	e := echo.NewWithConfig(echo.Config{
		Logger: logger, HTTPErrorHandler: handleError,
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
	return e
}
