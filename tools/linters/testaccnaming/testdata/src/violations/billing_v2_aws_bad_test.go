package violations_test

import (
	"testing"
	_ "violations"
)

func TestAccOnboardingGcpBillingAccount_WrongCloud(t *testing.T) {} // want `must live in a file named billing_v2_gcp_\*_test\.go, not billing_v2_aws_bad_test\.go`
