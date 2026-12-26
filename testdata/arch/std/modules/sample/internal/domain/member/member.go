package member

func Reconstruct(id string) string { return id }

type Record struct{ ID string }

func (r Record) Reconstruct() string { return r.ID }
