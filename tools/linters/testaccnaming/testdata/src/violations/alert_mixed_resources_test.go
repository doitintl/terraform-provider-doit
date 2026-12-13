package violations_test

import (
	"testing"
	_ "violations"
)

func TestAccAlert_FirstRes(t *testing.T) {}
func TestAccBudget_Second(t *testing.T)  {} // want `is mixed with TestAccAlert in alert_mixed_resources_test\.go`
