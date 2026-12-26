package bad

import "MODULE/modules/sample/internal/domain/member"

func _(r member.Record) string {
	return r.Reconstruct() // want use of `r.Reconstruct` forbidden
}
