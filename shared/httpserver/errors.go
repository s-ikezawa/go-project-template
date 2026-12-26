package httpserver

import (
	"context"
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"
)

type errorResponse struct {
	Error string `json:"error"`
}

// publicError は、相手に見せる状態と文を付けたエラー。元のエラーは、記録のために残す。
type publicError struct {
	status  int
	message string
	err     error
}

func (e publicError) Error() string { return e.err.Error() }
func (e publicError) Unwrap() error { return e.err }

// MapErrors は、モジュールの業務のエラーを、HTTP の状態と、相手に見せる文に変える。モジュールの Group に付ける。
//
// toStatus は、知らないエラーなら ok に false を返す。message に err.Error() を渡さない。
// 包まれた SQL や SDK のエラーまで、相手に見えてしまう。
func MapErrors(toStatus func(err error) (status int, message string, ok bool)) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			err := next(c)
			if err == nil {
				return nil
			}
			if status, message, ok := toStatus(err); ok {
				return publicError{status: status, message: message, err: err}
			}
			return err
		}
	}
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

func errorStatus(err error) (status int, message string) {
	if public, ok := errors.AsType[publicError](err); ok {
		return public.status, public.message
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return http.StatusServiceUnavailable, http.StatusText(http.StatusServiceUnavailable)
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
