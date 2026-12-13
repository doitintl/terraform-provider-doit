package testseparation

func ExportedForAcc() {
	ProdFunc()
	unitOnlyHelper() // want `references unitOnlyHelper declared in unit_internal_test\.go`
}
