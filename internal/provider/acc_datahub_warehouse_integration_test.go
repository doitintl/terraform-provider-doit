package provider_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
)

func testAccWarehousePreCheck(t *testing.T) func() {
	return func() {
		testAccPreCheckFunc(t)()
		requireAccTestVars(t, "TEST_DATAHUB_BIGQUERY_PROJECT_ID", "TEST_DATAHUB_BIGQUERY_DATASET_ID")
	}
}

// Each test owns its target dataset and points to a nonexistent view so the
// initial run cannot ingest events. The existing connection is read only.
type testAccWarehouseFixture struct {
	target, view string
}

func newTestAccWarehouseFixture() testAccWarehouseFixture {
	return testAccWarehouseFixture{target: acctest.RandomWithPrefix("tf-acc-warehouse"), view: "tf_missing_" + acctest.RandString(16)}
}

func (f testAccWarehouseFixture) config(schedule, overrides string) string {
	return f.namedConfig("this", schedule, overrides)
}

func (f testAccWarehouseFixture) namedConfig(name, schedule, overrides string) string {
	return fmt.Sprintf(`
resource "doit_datahub_warehouse_integration" %q {
  warehouse_type = "bigquery"
  dataset        = %q
  %s
  bigquery = {
    project_id = %q
    dataset    = %q
    view       = %q
    %s
  }
}
`, name, f.target, schedule, os.Getenv("TEST_DATAHUB_BIGQUERY_PROJECT_ID"), os.Getenv("TEST_DATAHUB_BIGQUERY_DATASET_ID"), f.view, overrides)
}
