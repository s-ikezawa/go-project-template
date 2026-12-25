package master

import (
	"errors"
	"fmt"
)

var errInvalidCategory = errors.New("invalid category")

// Category は、番号と名前だけの型。似た型が並んでも、dupl は落ちない。
type Category struct {
	id   string
	name Name
}

// NewCategory は、新しいCategoryを作る。
func NewCategory(id, name string) (Category, error) {
	if id == "" {
		return Category{}, fmt.Errorf("%w: id is required", errInvalidCategory)
	}
	if name == "" {
		return Category{}, fmt.Errorf("%w: name is required", errInvalidCategory)
	}
	return Category{id: id, name: Name{value: name}}, nil
}

// ReconstructCategory は、部品の Reconstruct を呼んで全体を組み立てる。
func ReconstructCategory(id, name string) Category {
	return Category{id: id, name: ReconstructName(name)}
}

// ID は、番号を返す。
func (v Category) ID() string { return v.id }

// Name は、名前を返す。
func (v Category) Name() Name { return v.name }
