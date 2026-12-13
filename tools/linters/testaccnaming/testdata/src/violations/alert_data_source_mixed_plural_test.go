package violations_test

import (
	"testing"
	_ "violations"
)

func TestAccAlertDataSource_First(t *testing.T)   {}
func TestAccAlertsDataSource_Second(t *testing.T) {} // want `is mixed with TestAccAlertDataSource in alert_data_source_mixed_plural_test\.go`
