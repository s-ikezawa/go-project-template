package restapi

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/s-ikezawa/go-project-template/internal/domain"
	"github.com/s-ikezawa/go-project-template/internal/usecase"
)

type errorResponse struct {
	Error string `json:"error"`
}

// handleError は、各処理とミドルウェアが返したエラーを、応答に変える。
func handleError(c *echo.Context, err error) {
	if resp, unwrapErr := echo.UnwrapResponse(c.Response()); unwrapErr == nil && resp.Committed {
		return
	}
	status, message := errorStatus(err)
	if writeErr := c.JSON(status, errorResponse{Error: message}); writeErr != nil {
		c.Logger().ErrorContext(c.Request().Context(), "write error response", "error", writeErr)
	}
}

// errorStatus は、エラーを HTTP の状態と、相手に見せる文に変える。業務のエラーを足したら、ここにも足す。
// 外部のサービスの失敗と、知らないエラーの中身は、相手に見せない。
func errorStatus(err error) (status int, message string) {
	switch {
	case errors.Is(err, domain.ErrInvalidOrder):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, usecase.ErrNotFound):
		return http.StatusNotFound, err.Error()
	case errors.Is(err, domain.ErrInsufficientStock), errors.Is(err, domain.ErrAlreadyCanceled):
		return http.StatusConflict, err.Error()
	case errors.Is(err, usecase.ErrUnavailable):
		return http.StatusServiceUnavailable, http.StatusText(http.StatusServiceUnavailable)
	}
	// 道がない、本文が大きすぎるなど、echo が決めた状態
	if status := echo.StatusCode(err); status != 0 {
		return status, http.StatusText(status)
	}
	return http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError)
}
