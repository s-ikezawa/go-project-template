package memory_test

import (
	"testing"

	"github.com/s-ikezawa/go-project-template/internal/adapter/repository/memory"
	"github.com/s-ikezawa/go-project-template/internal/domain"
	"github.com/s-ikezawa/go-project-template/internal/usecase"
	"github.com/s-ikezawa/go-project-template/internal/usecase/storetest"
)

func TestStore(t *testing.T) {
	storetest.Run(t, func(_ *testing.T, stock domain.Stock) usecase.Store { return memory.NewStore(stock) })
}
