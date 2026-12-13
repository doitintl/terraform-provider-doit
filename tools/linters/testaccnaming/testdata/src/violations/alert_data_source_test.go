package violations_test

import (
	"testing"
	_ "violations"
)

func TestAccAlert_WrongDataSourceFile(t *testing.T) {} // want `must live in a file named alert_\*_test\.go \(excluding alert_data_source_test\.go\), not alert_data_source_test\.go`
