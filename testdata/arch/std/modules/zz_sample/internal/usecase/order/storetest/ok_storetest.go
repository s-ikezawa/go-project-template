// Package storetest は、業務ごとに分けた、保存先の確認の道具。
package storetest

import (
	"testing"

	"MODULE/modules/zz_sample/internal/domain/member"
)

// Run は、保存先を確かめる。
func Run(t *testing.T, load func(t *testing.T) string) {
	t.Helper()
	t.Run("読める", func(t *testing.T) { loads(t, load(t)) })
}

func loads(t *testing.T, got string) {
	if want := member.Reconstruct("1"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
