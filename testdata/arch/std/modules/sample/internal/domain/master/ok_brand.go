package master

import (
	"errors"
	"fmt"
)

var errInvalidBrand = errors.New("invalid brand")

// Brand は、番号と名前だけの型。似た型が並んでも、dupl は落ちない。
type Brand struct {
	id   string
	name Name
}

// NewBrand は、新しいBrandを作る。
func NewBrand(id, name string) (Brand, error) {
	if id == "" {
		return Brand{}, fmt.Errorf("%w: id is required", errInvalidBrand)
	}
	if name == "" {
		return Brand{}, fmt.Errorf("%w: name is required", errInvalidBrand)
	}
	return Brand{id: id, name: Name{value: name}}, nil
}

// ReconstructBrand は、部品の Reconstruct を呼んで全体を組み立てる。
func ReconstructBrand(id, name string) Brand {
	return Brand{id: id, name: ReconstructName(name)}
}

// ID は、番号を返す。
func (v Brand) ID() string { return v.id }

// Name は、名前を返す。
func (v Brand) Name() Name { return v.name }
