// Package restapi は、HTTP の要求を usecase の呼び出しに変える。
package restapi

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/usecase"
	"github.com/s-ikezawa/go-project-template/shared/httpserver"
)

// API は、在庫の API。
type API struct{ stocks *usecase.Stocks }

// New は、在庫の API を作る。
func New(stocks *usecase.Stocks) API { return API{stocks: stocks} }

// RegisterRoutes は、API の道を登録する。
func (a API) RegisterRoutes(e *echo.Echo) {
	g := e.Group("/stocks", httpserver.MapErrors(errorStatus))
	g.GET("/:product_id", a.find)
}

type stockResponse struct {
	ProductID string `json:"product_id"`
	Available int    `json:"available"`
}

func (a API) find(c *echo.Context) error {
	stock, err := a.stocks.Find(c.Request().Context(), c.Param("product_id"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, stockResponse{ProductID: stock.ProductID(), Available: stock.Available()})
}

// errorStatus は、このモジュールのエラーを、HTTP の状態と、相手に見せる文に変える。業務のエラーを足したら、ここにも足す。
func errorStatus(err error) (status int, message string, ok bool) {
	if errors.Is(err, usecase.ErrNotFound) {
		return http.StatusNotFound, usecase.ErrNotFound.Error(), true
	}
	return 0, "", false
}
