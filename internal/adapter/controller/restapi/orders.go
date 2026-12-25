// Package restapi は、HTTP の要求を usecase の呼び出しに変える。
package restapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/s-ikezawa/go-project-template/internal/domain"
	"github.com/s-ikezawa/go-project-template/internal/usecase"
)

const maxBodyBytes = 1 << 20

type handler struct {
	orders *usecase.Orders
	logger *slog.Logger
}

// New は、注文の API を返す。
func New(orders *usecase.Orders, logger *slog.Logger) http.Handler {
	h := handler{orders: orders, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", h.place)
	mux.HandleFunc("POST /orders/{id}/cancel", h.cancel)
	return mux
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

type errorResponse struct {
	Error string `json:"error"`
}

func (h handler) place(w http.ResponseWriter, r *http.Request) {
	var req placeRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&req); err != nil {
		h.write(w, r, http.StatusBadRequest, errorResponse{Error: "invalid json"})
		return
	}
	order, err := h.orders.Place(r.Context(), req.ProductID, req.Quantity)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	h.write(w, r, http.StatusCreated, newOrderResponse(order))
}

func (h handler) cancel(w http.ResponseWriter, r *http.Request) {
	order, err := h.orders.Cancel(r.Context(), r.PathValue("id"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	h.write(w, r, http.StatusOK, newOrderResponse(order))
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

// writeError は、業務のエラーを HTTP の状態に変える。外部のサービスの失敗と、知らないエラーの中身は、記録だけして返さない。
func (h handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidOrder):
		h.write(w, r, http.StatusBadRequest, errorResponse{Error: err.Error()})
	case errors.Is(err, usecase.ErrNotFound):
		h.write(w, r, http.StatusNotFound, errorResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrInsufficientStock), errors.Is(err, domain.ErrAlreadyCanceled):
		h.write(w, r, http.StatusConflict, errorResponse{Error: err.Error()})
	case errors.Is(err, usecase.ErrUnavailable):
		h.logger.ErrorContext(r.Context(), "service unavailable", "error", err)
		h.write(w, r, http.StatusServiceUnavailable, errorResponse{Error: "service unavailable"})
	default:
		h.logger.ErrorContext(r.Context(), "request failed", "error", err)
		h.write(w, r, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
	}
}

func (h handler) write(w http.ResponseWriter, r *http.Request, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		h.logger.ErrorContext(r.Context(), "write response", "error", err)
	}
}
