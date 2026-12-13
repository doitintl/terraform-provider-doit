package violations_test

import (
	"testing"
	_ "violations"
)

func TestAccAlert_FirstDS(t *testing.T)          {}
func TestAccAlertDataSource_Second(t *testing.T) {} // want `is mixed with TestAccAlert in alert_mixed_ds_test\.go`
