package violations_test

import (
	"testing"
	_ "violations"
)

func TestAccAlert_FirstOnb(t *testing.T)                    {}
func TestAccOnboardingAwsBillingAccount_Mixed(t *testing.T) {} // want `is mixed with TestAccAlert in alert_mixed_onboarding_test\.go`
