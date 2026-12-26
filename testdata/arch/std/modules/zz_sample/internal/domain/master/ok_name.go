package master

// Name は、名前。
type Name struct{ value string }

// ReconstructName は、保存した値から組み立て直す。
func ReconstructName(value string) Name { return Name{value: value} }

// String は、名前を文字列で返す。
func (n Name) String() string { return n.value }
