package bad

import "MODULE/internal/domain/member"

func _(r member.Record) string {
	return r.Reconstruct() // want use of `r.Reconstruct` forbidden
}
