// Package restapi は、HTTP の要求を usecase の呼び出しに変える。
package restapi

import (
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/s-ikezawa/go-project-template/internal/usecase"
)

// New は、すべての API をまとめて返す。機能を足すときは、機能ごとのファイルに register を作り、ここで呼ぶ。
func New(orders *usecase.Orders, logger *slog.Logger) http.Handler {
	e := echo.NewWithConfig(echo.Config{Logger: logger, HTTPErrorHandler: handleError})
	e.Use(middlewares(logger)...)

	orderHandler{orders: orders}.register(e.Group("/orders"))
	return e
}
