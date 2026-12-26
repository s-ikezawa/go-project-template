// Package httpserver は、すべてのモジュールに共通の HTTP の処理を持つ。業務のことは知らない。
package httpserver

import (
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
)

// Routes は、モジュールが自分の API を登録するための口。モジュールは、ほかのモジュールと重ならない道を使う。
type Routes interface {
	RegisterRoutes(e *echo.Echo)
}

// New は、すべてのモジュールの API をまとめて返す。
func New(logger *slog.Logger, modules ...Routes) http.Handler {
	e := echo.NewWithConfig(echo.Config{Logger: logger, HTTPErrorHandler: handleError})
	e.Use(middlewares(logger)...)
	for _, module := range modules {
		module.RegisterRoutes(e)
	}
	return e
}
