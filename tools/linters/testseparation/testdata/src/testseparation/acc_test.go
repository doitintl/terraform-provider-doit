package testseparation_test

import (
	"fmt"
	"net/url"
	helper "strings"
	"testing"

	"testseparation"
)

type structWithField struct {
	internalOnly int
}

func (structWithField) TestMethod() {}

func TestingHelper() {}

type counts map[string]int
type countsAlias = counts
type table [2]int
type entries []int

func TestAccValid(t *testing.T) {
	validAccHelper()
	outerHelper()
	testseparation.ExportedForAcc()

	// Local variable shadowing an internal_test helper is allowed.
	internalOnly := 1
	_ = structWithField{internalOnly: internalOnly}

	// Local variable shadowing the imported base package is allowed.
	testseparation := struct{ ExportedHelper func() }{}
	_ = testseparation.ExportedHelper

	// Aliased and default imports shadowing same-package internal helpers are allowed.
	_ = helper.Contains("abc", "a")
	_ = fmt.Sprintf("ok")
}

func TestAccViolations(t *testing.T) {
	sharedAccHelper() // want `references sharedAccHelper declared in acc_internal_test\.go`

	testseparation.ExportedHelper() // want `references ExportedHelper declared in unit_internal_test\.go`

	var p testseparation.ProdType
	p.ExportedMethod() // want `references ExportedMethod declared in unit_internal_test\.go`

	// Test*-prefixed declarations in *_internal_test.go must not be referenced either.
	_ = TestExternalFixture{} // want `references TestExternalFixture declared in acc_internal_test\.go`
	_ = TestExternalLimit     // want `references TestExternalLimit declared in acc_internal_test\.go`
	TestHelperUnit(t)         // want `references TestHelperUnit declared in acc_internal_test\.go`

	_ = testseparation.TestFixture{} // want `references TestFixture declared in unit_internal_test\.go`
	_ = testseparation.TestLimit     // want `references TestLimit declared in unit_internal_test\.go`

	// Named, aliased, cross-package, and stdlib collection literal keys.
	type localMap map[string]int
	_ = counts{
		internalMapKey: 1, // want `references internalMapKey declared in acc_internal_test\.go`
	}
	_ = countsAlias{
		internalAliasKey: 2, // want `references internalAliasKey declared in acc_internal_test\.go`
	}
	_ = table{
		internalArrayIdx: 3, // want `references internalArrayIdx declared in acc_internal_test\.go`
	}
	_ = entries{
		internalSliceIdx: 4, // want `references internalSliceIdx declared in acc_internal_test\.go`
	}
	_ = sharedCounts{
		internalMapKey: 5, // want `references internalMapKey declared in acc_internal_test\.go`
	}
	_ = localMap{
		internalMapKey: 6, // want `references internalMapKey declared in acc_internal_test\.go`
	}
	_ = testseparation.ProdMap{
		internalProdKey: 7, // want `references internalProdKey declared in acc_internal_test\.go`
	}
	_ = url.Values{
		internalURLKey: {"v"}, // want `references internalURLKey declared in acc_internal_test\.go`
	}
}

func TestUnitInAccFile(t *testing.T) {} // want `unit test TestUnitInAccFile must be in a \*_internal_test\.go file`
