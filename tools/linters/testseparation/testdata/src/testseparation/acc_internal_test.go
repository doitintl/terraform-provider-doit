package testseparation_test

import "testing"

func internalOnly() {}

func sharedAccHelper() {}

func innerHelper() {}

type TestExternalFixture struct{}

const (
	TestExternalLimit = 10
	internalMapKey    = "k"
	internalAliasKey  = "a"
	internalArrayIdx  = 0
	internalSliceIdx  = 1
	internalProdKey   = "p"
	internalURLKey    = "u"
)

func (*accHelperType) badInternalMethod() {} // want `method badInternalMethod on non-internal type accHelperType must not be defined in a \*_internal_test\.go file`

func TestHelperUnit(t *testing.T) {
	internalOnly()
	sharedAccHelper()
	innerHelper()
	var a accHelperType
	a.badInternalMethod()
	_, _, _, _, _, _, _ = TestExternalLimit, internalMapKey, internalAliasKey, internalArrayIdx, internalSliceIdx, internalProdKey, internalURLKey
}
