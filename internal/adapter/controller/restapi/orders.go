package restapi

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/s-ikezawa/go-project-template/internal/domain"
	"github.com/s-ikezawa/go-project-template/internal/usecase"
)

type orderHandler struct{ orders *usecase.Orders }

func (h orderHandler) register(g *echo.Group) {
	g.POST("", h.place)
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
	if err := echo.BindBody(c, &req); err != nil {
		return err
	}
	order, err := h.orders.Place(c.Request().Context(), req.ProductID, req.Quantity)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, newOrderResponse(order))
}

func (h orderHandler) cancel(c *echo.Context) error {
	order, err := h.orders.Cancel(c.Request().Context(), c.Param("id"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, newOrderResponse(order))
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
