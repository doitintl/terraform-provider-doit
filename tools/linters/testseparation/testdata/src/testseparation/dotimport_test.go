package testseparation_test

import (
	"testing"

	. "testseparation"
)

func TestAccDotImport(t *testing.T) {
	ExportedHelper() // want `references ExportedHelper declared in unit_internal_test\.go`

	// Local shadowing of a dot-imported helper is still allowed.
	ShadowedExported := 1
	_ = ShadowedExported
}
