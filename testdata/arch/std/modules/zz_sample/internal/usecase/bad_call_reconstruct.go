package bad

import "MODULE/modules/zz_sample/internal/domain/member"

var _ = member.Reconstruct("1") // want use of `member.Reconstruct` forbidden
