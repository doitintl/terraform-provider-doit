package testmainbad_test

import "testing"

func TestMain(m *testing.M) {} // want `unit test TestMain must be in a \*_internal_test\.go file`
