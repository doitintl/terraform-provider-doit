package violations_test

import (
	"testing"
	_ "violations"
)

func TestAccAssetResource_Import(t *testing.T) {} // want `uses redundant Resource suffix; rename prefix to TestAccAsset`
func TestAccAlert_(t *testing.T)               {} // want `has a trailing underscore with no case name`
func TestAccDataSource_Bad(t *testing.T)       {} // want `has unrecognized prefix "TestAccDataSource"`
func TestAccOnboardingBad(t *testing.T)        {} // want `onboarding test TestAccOnboardingBad must match`
