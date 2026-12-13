package testseparation

import "testing"

func init() {} // want `init\(\) must not be defined in a \*_internal_test\.go file`

func ExportedHelper() {} // want ExportedHelper:"internal_test:unit_internal_test.go"

func ShadowedExported() {} // want ShadowedExported:"internal_test:unit_internal_test.go"

type TestFixture struct{} // want TestFixture:"internal_test:unit_internal_test.go"

const TestLimit = 5 // want TestLimit:"internal_test:unit_internal_test.go"

func (*ProdType) ExportedMethod() {} // want ExportedMethod:"internal_test:unit_internal_test.go"

func unitOnlyHelper() {}

func TestUnit(t *testing.T) { // want TestUnit:"internal_test:unit_internal_test.go"
	ExportedHelper()
	ShadowedExported()
	unitOnlyHelper()
}

func TestAccBadInInternal(t *testing.T) {} // want `acceptance test TestAccBadInInternal must not be in a \*_internal_test\.go file` TestAccBadInInternal:"internal_test:unit_internal_test.go"
