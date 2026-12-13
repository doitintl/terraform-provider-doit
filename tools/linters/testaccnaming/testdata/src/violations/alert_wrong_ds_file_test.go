package violations_test

import (
	"testing"
	_ "violations"
)

func TestAccAlertDataSource_WrongFile(t *testing.T) {} // want `must live in a file named alert_data_source\*_test\.go, not alert_wrong_ds_file_test\.go`
