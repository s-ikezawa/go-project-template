// Package restapi は、HTTP の要求を usecase の呼び出しに変える。
package restapi

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/domain"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/usecase"
	"github.com/s-ikezawa/go-project-template/shared/httpserver"
)

// API は、注文の API。
type API struct{ orders orderHandler }

// New は、注文の API を作る。機能を足すときは、機能ごとのファイルに register を作り、RegisterRoutes で呼ぶ。
func New(orders *usecase.Orders) API { return API{orders: orderHandler{orders: orders}} }

// RegisterRoutes は、API の道を登録する。どの Group にも、MapErrors を付ける。
func (a API) RegisterRoutes(e *echo.Echo) {
	a.orders.register(e.Group("/orders", httpserver.MapErrors(errorStatus)))
}

type orderHandler struct{ orders *usecase.Orders }

func (h orderHandler) register(g *echo.Group) {
	g.POST("", h.place)
	g.GET("/:id", h.find)
	g.POST("/:id/cancel", h.cancel)
}

type placeRequest struct {
	ProductID string `json:"product_id"`
	Quantity  int    `json:"quantity"`
}

type orderResponse struct {
	ID        string `json:"id"`
	ProductID string `json:"product_id"`
	Quantity  int    `json:"quantity"`
	UnitPrice int    `json:"unit_price"`
	Status    string `json:"status"`
}

func (h orderHandler) place(c *echo.Context) error {
	var req placeRequest
	if err := httpserver.BindJSON(c, &req); err != nil {
		return err
	}
	order, err := h.orders.Place(c.Request().Context(), req.ProductID, req.Quantity)
	if err != nil {
		return err
	}
	return c.JSON(statusOf(order, http.StatusCreated), newOrderResponse(order))
}

func (h orderHandler) find(c *echo.Context) error {
	order, err := h.orders.Find(c.Request().Context(), c.Param("id"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, newOrderResponse(order))
}

func (h orderHandler) cancel(c *echo.Context) error {
	order, err := h.orders.Cancel(c.Request().Context(), c.Param("id"))
	if err != nil {
		return err
	}
	return c.JSON(statusOf(order, http.StatusOK), newOrderResponse(order))
}

// statusOf は、まだ途中なら 202 を、終わっていれば done を返す。202 を受けた相手は、GET で結果を確かめる。
func statusOf(order domain.Order, done int) int {
	if order.Unfinished() {
		return http.StatusAccepted
	}
	return done
}

func newOrderResponse(order domain.Order) orderResponse {
	return orderResponse{
		ID:        order.ID(),
		ProductID: order.ProductID(),
		Quantity:  order.Quantity(),
		UnitPrice: order.UnitPrice(),
		Status:    string(order.Status()),
	}
}
