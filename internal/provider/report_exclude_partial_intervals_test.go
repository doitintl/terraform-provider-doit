package provider_test

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// testAccReportExcludePartial is a monthly report over the last three months,
// current month included, so the option has a partial interval to exclude.
// excludeLine is the attribute under test, or "" to omit it.
func testAccReportExcludePartial(n int, description, excludeLine string) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name        = "test-exclude-partial-%d"
    description = %q
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation    = "total"
        time_interval  = "month"
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
        time_range = {
          mode            = "last"
          amount          = 3
          unit            = "month"
          include_current = true
        }
        %s
    }
}
`, n, description, excludeLine)
}

// TestAccReport_ExcludePartialIntervals covers the attribute's lifecycle. It has a
// schema default (false), so omitting it plans false and is sent explicitly: a PATCH
// that leaves the field out would keep a stored true.
func TestAccReport_ExcludePartialIntervals(t *testing.T) {
	n := acctest.RandInt()
	const address = "doit_report.this"
	excludePath := tfjsonpath.New("config").AtMapKey("exclude_partial_intervals")
	const on = "exclude_partial_intervals = true"

	emptyPlan := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}
	updateTo := func(want bool) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
			// The schema default plans a known value for an omitted attribute, not an
			// unknown one.
			plancheck.ExpectKnownValue(address, excludePath, knownvalue.Bool(want)),
		}}
	}
	hasValue := func(want bool) []statecheck.StateCheck {
		return []statecheck.StateCheck{statecheck.ExpectKnownValue(address, excludePath, knownvalue.Bool(want))}
	}
	importSteps := []resource.TestStep{
		{ResourceName: address, ImportState: true, ImportStateVerify: true},
		// Configuration generated for the import is valid and plans no change.
		{ResourceName: address, ImportState: true, ImportStateKind: resource.ImportBlockWithID, GenerateConfig: true},
	}

	steps := []resource.TestStep{
		// Create with the option on.
		{
			Config:            testAccReportExcludePartial(n, "one", on),
			ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectNonEmptyPlan()}},
			ConfigStateChecks: hasValue(true),
		},
		{Config: testAccReportExcludePartial(n, "one", on), ConfigPlanChecks: emptyPlan},
		// Another attribute changes: the stored true is kept.
		{Config: testAccReportExcludePartial(n, "two", on), ConfigPlanChecks: updateTo(true), ConfigStateChecks: hasValue(true)},
		{Config: testAccReportExcludePartial(n, "two", on), ConfigPlanChecks: emptyPlan},
	}
	steps = append(steps, importSteps...)
	steps = append(steps,
		// Remove the attribute alone: it plans the default and switches the option off.
		resource.TestStep{Config: testAccReportExcludePartial(n, "two", ""), ConfigPlanChecks: updateTo(false), ConfigStateChecks: hasValue(false)},
		resource.TestStep{Config: testAccReportExcludePartial(n, "two", ""), ConfigPlanChecks: emptyPlan},
	)
	steps = append(steps, importSteps...)
	steps = append(steps,
		// Turn it on again, together with another change.
		resource.TestStep{Config: testAccReportExcludePartial(n, "three", on), ConfigPlanChecks: updateTo(true), ConfigStateChecks: hasValue(true)},
		// Remove the attribute in the same step as a sibling change: false after one apply.
		resource.TestStep{Config: testAccReportExcludePartial(n, "four", ""), ConfigPlanChecks: updateTo(false), ConfigStateChecks: hasValue(false)},
		resource.TestStep{Config: testAccReportExcludePartial(n, "four", ""), ConfigPlanChecks: emptyPlan},
		// An explicit false is the same as omitting it.
		resource.TestStep{Config: testAccReportExcludePartial(n, "four", "exclude_partial_intervals = false"), ConfigPlanChecks: emptyPlan, ConfigStateChecks: hasValue(false)},
	)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps:                    steps,
	})
}

// TestAccReport_ExcludePartialIntervalsConfigOmitted pins that a report declared
// without config switches an option that was turned on outside Terraform (the
// console) off again: the plan shows the change to false, and the apply sends it.
func TestAccReport_ExcludePartialIntervalsConfigOmitted(t *testing.T) {
	n := acctest.RandInt()
	var reportID string
	cfg := fmt.Sprintf(`
resource "doit_report" "this" {
    name        = "test-exclude-partial-omitted-%d"
    description = "Report testing exclude_partial_intervals with config omitted"
}
`, n)
	const address = "doit_report.this"
	excludePath := tfjsonpath.New("config").AtMapKey("exclude_partial_intervals")
	storedIs := func(want bool) []statecheck.StateCheck {
		return []statecheck.StateCheck{statecheck.ExpectKnownValue(address, excludePath, knownvalue.Bool(want))}
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.TestCheckResourceAttrWith(address, "id", func(v string) error {
					reportID = v
					return nil
				}),
				ConfigStateChecks: storedIs(false),
			},
			// Turn the option on outside Terraform, then plan the same configuration.
			{
				PreConfig: func() {
					resp, err := getAPIClient(t).UpdateReportWithResponse(t.Context(), reportID, models.UpdateReportJSONRequestBody{
						Config: &models.ExternalConfigWrite{ExcludePartialIntervals: new(true)},
					})
					if err != nil || resp.StatusCode() != 200 {
						t.Fatalf("PATCH report: err=%v resp=%v", err, resp)
					}
				},
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
					// The plan shows the option going from true to false.
					plancheck.ExpectKnownValue(address, excludePath, knownvalue.Bool(false)),
				}},
				// The apply sends the false: the refresh before the next plan reads it back.
				ConfigStateChecks: storedIs(false),
			},
			{
				Config:            cfg,
				ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				ConfigStateChecks: storedIs(false),
			},
		},
	})
}

// TestAccReport_ExcludePartialIntervalsRejected verifies that a range that is always
// inside the current interval fails at plan time instead of at apply or run time.
func TestAccReport_ExcludePartialIntervalsRejected(t *testing.T) {
	n := acctest.RandInt()
	cfg := func(unit, interval string) string {
		return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-exclude-partial-rejected-%d"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = %q
        time_range = {
          mode = "current"
          unit = %q
        }
        exclude_partial_intervals = true
    }
}
`, n, interval, unit)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: cfg("month", "month"), PlanOnly: true, ExpectError: regexp.MustCompile(`No Complete Interval In Time Range`)},
			{Config: cfg("day", "year"), PlanOnly: true, ExpectError: regexp.MustCompile(`No Complete Interval In Time Range`)},
		},
	})
}

// TestAccReportQueryDataSource_ExcludePartialIntervalsRejected is the data source
// counterpart: the query always runs, so the API would fail the read with a 404.
func TestAccReportQueryDataSource_ExcludePartialIntervalsRejected(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `
data "doit_report_query" "test" {
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        time_range = {
          mode = "current"
          unit = "month"
        }
        exclude_partial_intervals = true
    }
}
`,
				ExpectError: regexp.MustCompile(`No Complete Interval In Time Range`),
			},
		},
	})
}

// excludePartialQueryRows reads the (year, month) of every row of a query over the
// year and month dimensions from result_json.
func excludePartialQueryRows(s *terraform.State, address string) ([][2]int, error) {
	rs, ok := s.RootModule().Resources[address]
	if !ok {
		return nil, fmt.Errorf("%s not found in state", address)
	}
	var result struct {
		Rows [][]any `json:"rows"`
	}
	if err := json.Unmarshal([]byte(rs.Primary.Attributes["result_json"]), &result); err != nil {
		return nil, fmt.Errorf("%s result_json: %w", address, err)
	}
	rows := make([][2]int, 0, len(result.Rows))
	for _, row := range result.Rows {
		if len(row) < 2 {
			return nil, fmt.Errorf("%s: row %v has fewer than two columns", address, row)
		}
		year, err1 := strconv.Atoi(fmt.Sprint(row[0]))
		month, err2 := strconv.Atoi(fmt.Sprint(row[1]))
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("%s: row %v does not start with year and month", address, row)
		}
		rows = append(rows, [2]int{year, month})
	}
	return rows, nil
}

// TestAccReportQueryDataSource_ExcludePartialIntervals runs the same monthly query
// with and without the option. The control holds a row for the current month, which
// is what the option removes, so the assertion can fail.
func TestAccReportQueryDataSource_ExcludePartialIntervals(t *testing.T) {
	query := func(name, excludeLine string) string {
		return fmt.Sprintf(`
data "doit_report_query" %q {
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation    = "total"
        time_interval  = "month"
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
        time_range = {
          mode            = "last"
          amount          = 3
          unit            = "month"
          include_current = true
        }
        dimensions = [
          {
            id   = "year"
            type = "datetime"
          },
          {
            id   = "month"
            type = "datetime"
          }
        ]
        %s
    }
}
`, name, excludeLine)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: query("excluded", "exclude_partial_intervals = true") + query("control", ""),
				Check: func(s *terraform.State) error {
					now := time.Now().UTC()
					current := [2]int{now.Year(), int(now.Month())}

					control, err := excludePartialQueryRows(s, "data.doit_report_query.control")
					if err != nil {
						return err
					}
					if !slices.Contains(control, current) {
						t.Skipf("the control query has no row for the current month %v (rows %v), so it cannot show the option's effect", current, control)
					}

					excluded, err := excludePartialQueryRows(s, "data.doit_report_query.excluded")
					if err != nil {
						return err
					}
					if len(excluded) == 0 {
						return fmt.Errorf("the query with exclude_partial_intervals returned no rows")
					}
					if slices.Contains(excluded, current) {
						return fmt.Errorf("exclude_partial_intervals = true still returned the current month %v (rows %v)", current, excluded)
					}
					return nil
				},
			},
		},
	})
}

// TestAccReportDataSource_ExcludePartialIntervals verifies that the report data
// source reads the option back.
func TestAccReportDataSource_ExcludePartialIntervals(t *testing.T) {
	n := acctest.RandInt()
	cfg := testAccReportExcludePartial(n, "data source", "exclude_partial_intervals = true") + `
data "doit_report" "this" {
    id = doit_report.this.id
}
`

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue(
					"data.doit_report.this",
					tfjsonpath.New("config").AtMapKey("exclude_partial_intervals"),
					knownvalue.Bool(true))},
			},
		},
	})
}
