package testseparation

import "testing"

func init() {} // want `init\(\) must not be defined in a \*_internal_test\.go file`

func ExportedHelper() {} // want ExportedHelper:"internal_test:unit_internal_test.go"

func ShadowedExported() {} // want ShadowedExported:"internal_test:unit_internal_test.go"

type TestFixture struct{} // want TestFixture:"internal_test:unit_internal_test.go"

const TestLimit = 5 // want TestLimit:"internal_test:unit_internal_test.go"

func (*ProdType) ExportedMethod() {} // want `method ExportedMethod on non-internal type ProdType must not be defined in a \*_internal_test\.go file` ExportedMethod:"internal_test:unit_internal_test.go"

// Unexported helper methods on production types in package foo are allowed
// (they cannot satisfy exported interfaces outside package foo).
func (*ProdType) unexportedHelper() {}

// Exported methods on test-only types declared in *_internal_test.go are allowed
// (acceptance tests cannot reference internalFake without triggering Uses).
type internalFake struct{}

func (*internalFake) ExportedFakeMethod() {} // want ExportedFakeMethod:"internal_test:unit_internal_test.go"

func unitOnlyHelper() {}

func TestUnit(t *testing.T) { // want TestUnit:"internal_test:unit_internal_test.go"
	ExportedHelper()
	ShadowedExported()
	unitOnlyHelper()
	var p ProdType
	p.unexportedHelper()
	var f internalFake
	f.ExportedFakeMethod()
}

func TestAccBadInInternal(t *testing.T) {} // want `acceptance test TestAccBadInInternal must not be in a \*_internal_test\.go file` TestAccBadInInternal:"internal_test:unit_internal_test.go"
