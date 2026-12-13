package testmainbad_test

import "testing"

func TestMain(m *testing.M) {} // want `TestMain must be defined only in provider_test\.go`
