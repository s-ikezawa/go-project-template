package memory_test

import (
	"testing"

	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/adapter/repository/memory"
	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/domain"
	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/usecase"
	"github.com/s-ikezawa/go-project-template/modules/inventory/internal/usecase/storetest"
)

func TestStore(t *testing.T) {
	storetest.Run(t, func(_ *testing.T, stock domain.Stock) usecase.Store { return memory.NewStore(stock) })
}
