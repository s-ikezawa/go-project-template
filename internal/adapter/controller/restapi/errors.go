package restapi

import (
	"context"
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
// err.Error() は返さない。包まれた SQL や SDK のエラーまで、相手に見えてしまう。
func errorStatus(err error) (status int, message string) {
	if invalid, ok := errors.AsType[domain.InvalidOrderError](err); ok {
		return http.StatusBadRequest, invalid.Error()
	}
	switch {
	case errors.Is(err, usecase.ErrNotFound):
		return http.StatusNotFound, usecase.ErrNotFound.Error()
	case errors.Is(err, domain.ErrInsufficientStock):
		return http.StatusConflict, domain.ErrInsufficientStock.Error()
	case errors.Is(err, domain.ErrAlreadyCanceled):
		return http.StatusConflict, domain.ErrAlreadyCanceled.Error()
	case errors.Is(err, usecase.ErrUnavailable), errors.Is(err, context.DeadlineExceeded):
		return http.StatusServiceUnavailable, usecase.ErrUnavailable.Error()
	}
	status = echoStatus(err)
	return status, http.StatusText(status)
}

// echoStatus は、URL がない、本文が大きすぎるなど、echo が決めた状態を返す。ほかのエラーは 500 にする。
// 包まれたエラーからは探さない。SDK のエラーが持つ、相手のサービスの状態を返してしまう。
func echoStatus(err error) int {
	if httpErr, ok := errors.AsType[*echo.HTTPError](err); ok {
		return httpErr.Code
	}
	if status := echo.StatusCode(err); status != 0 && errors.Unwrap(err) == nil {
		return status
	}
	return http.StatusInternalServerError
}
