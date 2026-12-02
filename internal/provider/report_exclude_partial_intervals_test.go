package provider_test

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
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
// The data source is set to billing outside Terraform too, which differs from the CI
// tenant default (billing-datahub): the switch-off must keep it, although the API
// resets the data source of a config PATCH without dataSource.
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
	dataSourcePath := tfjsonpath.New("config").AtMapKey("data_source")
	storedIs := func(want bool) []statecheck.StateCheck {
		return []statecheck.StateCheck{
			statecheck.ExpectKnownValue(address, excludePath, knownvalue.Bool(want)),
			statecheck.ExpectKnownValue(address, dataSourcePath, knownvalue.StringExact("billing")),
		}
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
				// Control: a report created without config has the tenant default, so
				// the billing check below cannot pass by accident.
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, excludePath, knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(address, dataSourcePath, knownvalue.StringExact("billing-datahub")),
				},
			},
			// Turn the option on outside Terraform, then plan the same configuration.
			{
				PreConfig: func() {
					resp, err := getAPIClient(t).UpdateReportWithResponse(t.Context(), reportID, models.UpdateReportJSONRequestBody{
						Config: &models.ExternalConfigWrite{
							ExcludePartialIntervals: new(true),
							DataSource:              new(models.CloudAnalyticsExternalConfigWriteDataSource("billing")),
						},
					})
					if err != nil || resp.StatusCode() != 200 {
						t.Fatalf("PATCH report: err=%v resp=%v", err, resp)
					}
				},
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
					// The plan shows the option going from true to false, and keeps the source.
					plancheck.ExpectKnownValue(address, excludePath, knownvalue.Bool(false)),
					plancheck.ExpectKnownValue(address, dataSourcePath, knownvalue.StringExact("billing")),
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

// TestAccReport_ExcludePartialIntervalsConfigRemoved removes a config block that
// turned the option on. The plan switches it off, the apply keeps the stored data
// source (billing, not the tenant default), and the plan after it is empty: the
// metrics mirror of the removed block is not carried into state.
func TestAccReport_ExcludePartialIntervalsConfigRemoved(t *testing.T) {
	n := acctest.RandInt()
	const address = "doit_report.this"
	withConfig := fmt.Sprintf(`
resource "doit_report" "this" {
    name        = "test-exclude-partial-removed-%d"
    description = "Report testing the removal of a config block"
    config = {
        metrics       = [{ type = "basic", value = "cost" }]
        aggregation   = "total"
        time_interval = "month"
        currency      = "USD"
        data_source   = "billing"
        time_range = {
          mode            = "last"
          amount          = 3
          unit            = "month"
          include_current = true
        }
        exclude_partial_intervals = true
    }
}
`, n)
	withoutConfig := fmt.Sprintf(`
resource "doit_report" "this" {
    name        = "test-exclude-partial-removed-%d"
    description = "Report testing the removal of a config block"
}
`, n)
	configPath := tfjsonpath.New("config")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: withConfig},
			{
				Config: withoutConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
					plancheck.ExpectKnownValue(address, configPath.AtMapKey("exclude_partial_intervals"), knownvalue.Bool(false)),
				}},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, configPath.AtMapKey("exclude_partial_intervals"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(address, configPath.AtMapKey("data_source"), knownvalue.StringExact("billing")),
					statecheck.ExpectKnownValue(address, configPath.AtMapKey("metrics"), knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
			{
				Config:           withoutConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, configPath.AtMapKey("data_source"), knownvalue.StringExact("billing")),
				},
			},
		},
	})
}

// TestAccReport_ConfigOmittedDefaultsReset covers the other config attributes with a
// schema default on a report declared without config: values set outside Terraform
// plan back to their defaults in one update, and the plan after it is empty.
func TestAccReport_ConfigOmittedDefaultsReset(t *testing.T) {
	n := acctest.RandInt()
	var reportID string
	cfg := fmt.Sprintf(`
resource "doit_report" "this" {
    name        = "test-config-omitted-defaults-%d"
    description = "Report testing defaulted config attributes with config omitted"
}
`, n)
	const address = "doit_report.this"
	configPath := tfjsonpath.New("config")
	atDefaults := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(address, configPath.AtMapKey("include_subtotals"), knownvalue.Bool(false)),
		statecheck.ExpectKnownValue(address, configPath.AtMapKey("sort_groups"), knownvalue.StringExact("asc")),
		statecheck.ExpectKnownValue(address, configPath.AtMapKey("sort_dimensions"), knownvalue.StringExact("desc")),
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
				ConfigStateChecks: atDefaults,
			},
			{
				PreConfig: func() {
					resp, err := getAPIClient(t).UpdateReportWithResponse(t.Context(), reportID, models.UpdateReportJSONRequestBody{
						Config: &models.ExternalConfigWrite{
							IncludeSubtotals: new(true),
							SortGroups:       new(models.ExternalConfigWriteSortGroups("desc")),
							SortDimensions:   new(models.ExternalConfigWriteSortDimensions("asc")),
						},
					})
					if err != nil || resp.StatusCode() != 200 {
						t.Fatalf("PATCH report: err=%v resp=%v", err, resp)
					}
				},
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
					plancheck.ExpectKnownValue(address, configPath.AtMapKey("include_subtotals"), knownvalue.Bool(false)),
					plancheck.ExpectKnownValue(address, configPath.AtMapKey("sort_groups"), knownvalue.StringExact("asc")),
					plancheck.ExpectKnownValue(address, configPath.AtMapKey("sort_dimensions"), knownvalue.StringExact("desc")),
				}},
				ConfigStateChecks: atDefaults,
			},
			{
				Config:            cfg,
				ConfigPlanChecks:  resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				ConfigStateChecks: atDefaults,
			},
		},
	})
}

// TestAccReport_IncludeSubtotals verifies that include_subtotals reaches the API: set
// to true it reads back as true, and removing it switches it off.
func TestAccReport_IncludeSubtotals(t *testing.T) {
	n := acctest.RandInt()
	const address = "doit_report.this"
	cfg := func(line string) string {
		return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-include-subtotals-%d"
    config = {
        metrics       = [{ type = "basic", value = "cost" }]
        aggregation   = "total"
        time_interval = "month"
        %s
    }
}
`, n, line)
	}
	subtotalsPath := tfjsonpath.New("config").AtMapKey("include_subtotals")
	emptyPlan := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: cfg("include_subtotals = true"), ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue(address, subtotalsPath, knownvalue.Bool(true))}},
			{Config: cfg("include_subtotals = true"), ConfigPlanChecks: emptyPlan},
			{Config: cfg(""), ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue(address, subtotalsPath, knownvalue.Bool(false))}},
			{Config: cfg(""), ConfigPlanChecks: emptyPlan},
		},
	})
}

// TestAccReport_ComparativeSortRejected verifies that a comparative report fails at
// plan time unless sort_dimensions is "a_to_z", which the API requires: configured
// with sort_dimensions omitted (default "desc"), and declared without a config block
// after it was made comparative outside Terraform. A comparative report with "a_to_z"
// is accepted.
func TestAccReport_ComparativeSortRejected(t *testing.T) {
	n := acctest.RandInt()
	var reportID string
	configured := func(sortLine string) string {
		return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-comparative-sort-%d"
    config = {
        metrics        = [{ type = "basic", value = "cost" }]
        aggregation    = "total"
        time_interval  = "month"
        display_values = "absolute_change"
        %s
    }
}
`, n, sortLine)
	}
	omittedConfig := fmt.Sprintf(`
resource "doit_report" "omitted" {
    name = "test-comparative-sort-omitted-%d"
}
`, n)
	rejected := regexp.MustCompile(`Comparative Report Needs Alphabetical Sorting`)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: configured(""), PlanOnly: true, ExpectError: rejected},
			{Config: configured(`sort_dimensions = "desc"`), PlanOnly: true, ExpectError: rejected},
			{Config: configured(`sort_dimensions = "a_to_z"`)},
			{Config: configured(`sort_dimensions = "a_to_z"`), ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}},
			{
				Config: configured(`sort_dimensions = "a_to_z"`) + omittedConfig,
				Check: resource.TestCheckResourceAttrWith("doit_report.omitted", "id", func(v string) error {
					reportID = v
					return nil
				}),
			},
			{
				// The console makes the report comparative, with alphabetical sorting.
				PreConfig: func() {
					resp, err := getAPIClient(t).UpdateReportWithResponse(t.Context(), reportID, models.UpdateReportJSONRequestBody{
						Config: &models.ExternalConfigWrite{
							DisplayValues:  new(models.ExternalConfigWriteDisplayValues("absolute_change")),
							SortDimensions: new(models.ExternalConfigWriteSortDimensions("a_to_z")),
						},
					})
					if err != nil || resp.StatusCode() != 200 {
						t.Fatalf("PATCH report: err=%v resp=%v", err, resp)
					}
				},
				Config:      configured(`sort_dimensions = "a_to_z"`) + omittedConfig,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)Comparative Report Needs Alphabetical Sorting.*no .config. block`),
			},
		},
	})
}

// TestAccReport_ExcludePartialIntervalsKeepsStoredSecondary verifies that an update
// to the current month with a monthly interval is not rejected when it omits a stored
// secondary_time_range: the API keeps the stored range, with which the month has a
// complete day. Only planned, so the result does not depend on today's date.
func TestAccReport_ExcludePartialIntervalsKeepsStoredSecondary(t *testing.T) {
	n := acctest.RandInt()
	cfg := func(timeRange, secondary string) string {
		return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-exclude-partial-secondary-%d"
    config = {
        metrics       = [{ type = "basic", value = "cost" }]
        aggregation   = "total"
        time_interval = "month"
        time_range    = %s
        %s
        exclude_partial_intervals = true
    }
}
`, n, timeRange, secondary)
	}
	const lastThree = `{ mode = "last", amount = 3, unit = "month", include_current = true }`
	const currentMonth = `{ mode = "current", unit = "month" }`
	const secondary = `secondary_time_range = { amount = 1, unit = "year", include_current = false }`

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: cfg(lastThree, secondary)},
			// The stored secondary range is kept: planned as an update, not rejected.
			{Config: cfg(currentMonth, ""), PlanOnly: true, ExpectNonEmptyPlan: true},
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

	// With a secondary range, a month interval ends at the last complete day, so the
	// current month is not always empty and the plan must not be rejected.
	withSecondary := strings.Replace(cfg("month", "month"), "exclude_partial_intervals = true",
		"exclude_partial_intervals = true\n        secondary_time_range = {\n          amount          = 1\n          unit            = \"year\"\n          include_current = false\n        }", 1)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: cfg("month", "month"), PlanOnly: true, ExpectError: regexp.MustCompile(`No Complete Interval In Time Range`)},
			{Config: cfg("day", "year"), PlanOnly: true, ExpectError: regexp.MustCompile(`No Complete Interval In Time Range`)},
			{Config: withSecondary, PlanOnly: true, ExpectNonEmptyPlan: true},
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
				// An omitted attribute stays null in the data source's config, like the
				// other omitted config attributes.
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.doit_report_query.control",
						tfjsonpath.New("config").AtMapKey("exclude_partial_intervals"), knownvalue.Null()),
					statecheck.ExpectKnownValue("data.doit_report_query.excluded",
						tfjsonpath.New("config").AtMapKey("exclude_partial_intervals"), knownvalue.Bool(true)),
				},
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
