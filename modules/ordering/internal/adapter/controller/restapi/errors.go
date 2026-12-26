package restapi

import (
	"errors"
	"net/http"

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/domain"
	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/usecase"
)

// errorStatus は、このモジュールのエラーを、HTTP の状態と、相手に見せる文に変える。業務のエラーを足したら、ここにも足す。
// err.Error() は返さない。包まれた SQL や SDK のエラーまで、相手に見えてしまう。
func errorStatus(err error) (status int, message string, ok bool) {
	if invalid, ok := errors.AsType[domain.InvalidOrderError](err); ok {
		return http.StatusBadRequest, invalid.Error(), true
	}
	switch {
	case errors.Is(err, usecase.ErrNotFound):
		return http.StatusNotFound, usecase.ErrNotFound.Error(), true
	case errors.Is(err, domain.ErrInsufficientStock):
		return http.StatusConflict, domain.ErrInsufficientStock.Error(), true
	case errors.Is(err, domain.ErrNotConfirmed):
		return http.StatusConflict, domain.ErrNotConfirmed.Error(), true
	case errors.Is(err, domain.ErrAlreadyCanceled):
		return http.StatusConflict, domain.ErrAlreadyCanceled.Error(), true
	case errors.Is(err, usecase.ErrUnavailable):
		return http.StatusServiceUnavailable, usecase.ErrUnavailable.Error(), true
	}
	return 0, "", false
}
