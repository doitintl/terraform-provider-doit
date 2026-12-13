package testmaininternal

import "testing"

func TestMain(m *testing.M) {} // want `TestMain must be defined only in provider_test\.go` TestMain:"internal_test:provider_internal_test.go"
