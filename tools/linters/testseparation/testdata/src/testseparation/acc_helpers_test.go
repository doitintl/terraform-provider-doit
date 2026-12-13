package testseparation_test

type sharedCounts map[string]int

type accHelperType struct{}

func validAccHelper() {}

func outerHelper() {
	innerHelper() // want `references innerHelper declared in acc_internal_test\.go`
}
