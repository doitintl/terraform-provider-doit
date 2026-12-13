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

func TestHelperUnit(t *testing.T) {
	internalOnly()
	sharedAccHelper()
	innerHelper()
	_, _, _, _, _, _, _ = TestExternalLimit, internalMapKey, internalAliasKey, internalArrayIdx, internalSliceIdx, internalProdKey, internalURLKey
}
