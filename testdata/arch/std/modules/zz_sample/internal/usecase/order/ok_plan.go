// Package order は、名前が似ているだけのものを使う。
package order

import "MODULE/modules/zz_sample/internal/domain/master"

// Done は、終わったかどうかを返す。
func Done(p master.ReconstructionPlan) bool { return p.Reconstructed }
