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
			Config: testAccReportExcludePartial(n, "one", on),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectNonEmptyPlan(),
				// The shape the doit_report range check relies on: on create the
				// framework plans an omitted secondary_time_range unknown, while the
				// configuration is null.
				plancheck.ExpectUnknownValue(address, tfjsonpath.New("config").AtMapKey("secondary_time_range")),
			}},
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
// without config keeps an option turned on outside Terraform (the console): config is
// Category B, so the stored config is kept although the attribute's schema default is
// false. The data source is set outside Terraform too (billing, not the CI tenant
// default billing-datahub); an update of another attribute must keep both.
func TestAccReport_ExcludePartialIntervalsConfigOmitted(t *testing.T) {
	n := acctest.RandInt()
	var reportID string
	cfg := func(description string) string {
		return fmt.Sprintf(`
resource "doit_report" "this" {
    name        = "test-exclude-partial-omitted-%d"
    description = %q
}
`, n, description)
	}
	const address = "doit_report.this"
	excludePath := tfjsonpath.New("config").AtMapKey("exclude_partial_intervals")
	dataSourcePath := tfjsonpath.New("config").AtMapKey("data_source")
	stored := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(address, excludePath, knownvalue.Bool(true)),
		statecheck.ExpectKnownValue(address, dataSourcePath, knownvalue.StringExact("billing")),
	}
	emptyPlan := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: cfg("one"),
				Check: resource.TestCheckResourceAttrWith(address, "id", func(v string) error {
					reportID = v
					return nil
				}),
				// Control: created without config, the report has the defaults, so the
				// checks below cannot pass by accident.
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, excludePath, knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(address, dataSourcePath, knownvalue.StringExact("billing-datahub")),
				},
			},
			// Change the report outside Terraform, then plan the same configuration.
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
				Config:            cfg("one"),
				ConfigPlanChecks:  emptyPlan,
				ConfigStateChecks: stored,
			},
			// Another attribute changes: the update sends no config, and the stored
			// config is kept.
			{
				Config: cfg("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
					plancheck.ExpectKnownValue(address, excludePath, knownvalue.Bool(true)),
				}},
				ConfigStateChecks: stored,
			},
			{Config: cfg("two"), ConfigPlanChecks: emptyPlan, ConfigStateChecks: stored},
		},
	})
}

// TestAccReport_ExcludePartialIntervalsConfigRemoved removes a config block that
// turned the option on. Without the block Terraform stops managing the config
// (Category B), so the plan is empty and the stored option, data source and metrics
// stay, although the schema default of the option is false and Terraform Core plans
// the removed metrics as null.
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
				Config:           withoutConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, configPath.AtMapKey("exclude_partial_intervals"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue(address, configPath.AtMapKey("data_source"), knownvalue.StringExact("billing")),
					statecheck.ExpectKnownValue(address, configPath.AtMapKey("metrics"), knownvalue.ListSizeExact(1)),
				},
			},
		},
	})
}

// TestAccReport_ConfigOmittedKeepsStoredConfig covers the other config attributes
// with a schema default on a report declared without config: values set outside
// Terraform are kept (config is Category B), on a plan without changes and on an
// update of another attribute, which sends no config.
func TestAccReport_ConfigOmittedKeepsStoredConfig(t *testing.T) {
	n := acctest.RandInt()
	var reportID string
	cfg := func(description string) string {
		return fmt.Sprintf(`
resource "doit_report" "this" {
    name        = "test-config-omitted-keeps-%d"
    description = %q
}
`, n, description)
	}
	const address = "doit_report.this"
	configPath := tfjsonpath.New("config")
	values := func(subtotals bool, sortGroups, sortDimensions string) []statecheck.StateCheck {
		return []statecheck.StateCheck{
			statecheck.ExpectKnownValue(address, configPath.AtMapKey("include_subtotals"), knownvalue.Bool(subtotals)),
			statecheck.ExpectKnownValue(address, configPath.AtMapKey("sort_groups"), knownvalue.StringExact(sortGroups)),
			statecheck.ExpectKnownValue(address, configPath.AtMapKey("sort_dimensions"), knownvalue.StringExact(sortDimensions)),
		}
	}
	emptyPlan := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: cfg("one"),
				Check: resource.TestCheckResourceAttrWith(address, "id", func(v string) error {
					reportID = v
					return nil
				}),
				// Control: the defaults, which the values set below differ from.
				ConfigStateChecks: values(false, "asc", "desc"),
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
				Config:            cfg("one"),
				ConfigPlanChecks:  emptyPlan,
				ConfigStateChecks: values(true, "desc", "asc"),
			},
			{
				Config: cfg("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
				}},
				ConfigStateChecks: values(true, "desc", "asc"),
			},
			{Config: cfg("two"), ConfigPlanChecks: emptyPlan, ConfigStateChecks: values(true, "desc", "asc")},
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
// inside the current interval fails at plan time when the API would reject the write:
// with a secondary_time_range, create and update return 400. Without one the API
// saves the report, so the plan only warns (the severity is pinned by the unit tests)
// and is not rejected.
func TestAccReport_ExcludePartialIntervalsRejected(t *testing.T) {
	n := acctest.RandInt()
	cfg := func(unit, interval, secondary string) string {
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
        %s
        exclude_partial_intervals = true
    }
}
`, n, interval, unit, secondary)
	}
	const secondary = `secondary_time_range = { amount = 1, unit = "year", include_current = false }`
	rejected := regexp.MustCompile(`No Complete Interval In Time Range`)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: cfg("quarter", "quarter", secondary), PlanOnly: true, ExpectError: rejected},
			{Config: cfg("day", "year", secondary), PlanOnly: true, ExpectError: rejected},
			// Saveable by the API: planned, not rejected.
			{Config: cfg("month", "month", ""), PlanOnly: true, ExpectNonEmptyPlan: true},
			// With a secondary range, a month interval uses the day rule: calendar
			// dependent, so not rejected.
			{Config: cfg("month", "month", secondary), PlanOnly: true, ExpectNonEmptyPlan: true},
		},
	})
}

// TestAccReport_ExcludePartialIntervalsAlwaysEmptyImport saves a report whose range
// never has a complete interval (the API accepts it without a secondary range; only
// running it fails) and imports it with generated configuration. Read writes these
// values, so the configuration generated from them must plan without an error.
func TestAccReport_ExcludePartialIntervalsAlwaysEmptyImport(t *testing.T) {
	n := acctest.RandInt()
	cfg := fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-exclude-partial-import-%d"
    config = {
        metrics       = [{ type = "basic", value = "cost" }]
        aggregation   = "total"
        time_interval = "year"
        time_range    = { mode = "current", unit = "year" }
        exclude_partial_intervals = true
    }
}
`, n)
	const address = "doit_report.this"

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue(address,
					tfjsonpath.New("config").AtMapKey("exclude_partial_intervals"), knownvalue.Bool(true))},
			},
			{ResourceName: address, ImportState: true, ImportStateKind: resource.ImportBlockWithID, GenerateConfig: true},
		},
	})
}

// TestAccReport_ExcludePartialIntervalsIgnoreChanges verifies that the check uses
// the planned value: lifecycle.ignore_changes keeps the stored false although the
// configuration says true, and a secondary range would make true an error (the
// current quarter with a quarterly interval and a one-year secondary range: valid
// without the option, 400 with it).
func TestAccReport_ExcludePartialIntervalsIgnoreChanges(t *testing.T) {
	n := acctest.RandInt()
	cfg := func(line, lifecycle string) string {
		return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-exclude-partial-ignore-%d"
    config = {
        metrics              = [{ type = "basic", value = "cost" }]
        aggregation          = "total"
        time_interval        = "quarter"
        time_range           = { mode = "current", unit = "quarter" }
        secondary_time_range = { amount = 1, unit = "year", include_current = false }
        %s
    }
    %s
}
`, n, line, lifecycle)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: cfg("", "")},
			// Control: without ignore_changes the same configuration is rejected.
			{Config: cfg("exclude_partial_intervals = true", ""), PlanOnly: true, ExpectError: regexp.MustCompile(`No Complete Interval In Time Range`)},
			{
				Config:           cfg("exclude_partial_intervals = true", "lifecycle {\n      ignore_changes = [config.exclude_partial_intervals]\n    }"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
		},
	})
}

// TestAccReport_ExcludePartialIntervalsInheritedSecondaryRejected pairs the provider with
// the API for an update that inherits a stored secondary_time_range. The report is valid
// without the option (the current quarter with a quarterly interval and a one-year
// secondary range). The API rejects a PATCH that turns the option on with 400, and the plan
// of the same change, with the secondary range omitted from the configuration so that it is
// the stored one, fails before an apply.
func TestAccReport_ExcludePartialIntervalsInheritedSecondaryRejected(t *testing.T) {
	n := acctest.RandInt()
	var reportID string
	cfg := func(excludeLine, secondary string) string {
		return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-exclude-partial-inherited-%d"
    config = {
        metrics       = [{ type = "basic", value = "cost" }]
        aggregation   = "total"
        time_interval = "quarter"
        time_range    = { mode = "current", unit = "quarter" }
        %s
        %s
    }
}
`, n, secondary, excludeLine)
	}
	const secondary = `secondary_time_range = { amount = 1, unit = "year", include_current = false }`

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: cfg("", secondary),
				Check: resource.TestCheckResourceAttrWith("doit_report.this", "id", func(v string) error {
					reportID = v
					return nil
				}),
			},
			{
				PreConfig: func() {
					resp, err := getAPIClient(t).UpdateReportWithResponse(t.Context(), reportID, models.UpdateReportJSONRequestBody{
						Config: &models.ExternalConfigWrite{ExcludePartialIntervals: new(true)},
					})
					if err == nil || !strings.Contains(err.Error(), "400") {
						t.Fatalf("the API accepted the PATCH or failed differently: err=%v resp=%v", err, resp)
					}
				},
				Config:      cfg("exclude_partial_intervals = true", ""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`No Complete Interval In Time Range`),
			},
			// The report is unchanged: the rejected PATCH did not apply.
			{Config: cfg("", secondary), ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}},
		},
	})
}

// TestAccReport_ExcludePartialIntervalsOverlap verifies that the overlap checks of the
// secondary range defer with the option on. The API clips both ranges to the last complete
// interval before it checks that they overlap, so custom ranges that overlap only in the days
// the clipping removes (the primary range ends today, the secondary starts today) are
// accepted with the option on and rejected with it off. TestAccExcludePartialIntervalsAPIParity
// pairs this with the API. Here the configuration is applied, planned again, and imported with
// generated configuration, which must plan.
func TestAccReport_ExcludePartialIntervalsOverlap(t *testing.T) {
	n := acctest.RandInt()
	today := time.Now().UTC().Truncate(24 * time.Hour)
	stamp := func(d time.Time) string { return d.Format("2006-01-02T15:04:05Z") }
	cfg := func(exclude bool) string {
		return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-exclude-partial-overlap-%d"
    config = {
        metrics       = [{ type = "basic", value = "cost" }]
        aggregation   = "total"
        time_interval = "day"
        time_range    = { mode = "custom" }
        custom_time_range = { from = %q, to = %q }
        secondary_time_range = {
          custom_time_range = { from = %q, to = %q }
        }
        exclude_partial_intervals = %t
    }
}
`, n, stamp(today.AddDate(0, 0, -7)), stamp(today), stamp(today), stamp(today.AddDate(0, 0, 7)), exclude)
	}
	const address = "doit_report.this"

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Control: with the option off the ranges overlap.
			{Config: cfg(false), PlanOnly: true, ExpectError: regexp.MustCompile(`Overlapping Secondary Time Range`)},
			{
				Config: cfg(true),
				ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue(address,
					tfjsonpath.New("config").AtMapKey("exclude_partial_intervals"), knownvalue.Bool(true))},
			},
			{Config: cfg(true), ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}},
			{ResourceName: address, ImportState: true, ImportStateKind: resource.ImportBlockWithID, GenerateConfig: true},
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

// TestAccReportQueryDataSource_ExcludePartialIntervalsSuggestedRange verifies that the
// range the validator's message suggests, the last complete interval, is accepted for
// every time_interval with the option on. Before 18:00 UTC the cutoff of an hour or
// day interval is the day before yesterday, but a range that already ends yesterday
// is not moved, so it does not become empty.
func TestAccReportQueryDataSource_ExcludePartialIntervalsSuggestedRange(t *testing.T) {
	intervals := []string{"hour", "day", "week", "month", "quarter", "year"}
	var config strings.Builder
	checks := make([]statecheck.StateCheck, 0, len(intervals))
	for _, interval := range intervals {
		unit := interval
		if interval == "hour" {
			unit = "day"
		}
		fmt.Fprintf(&config, `
data "doit_report_query" %[1]q {
    config = {
        metrics       = [{ type = "basic", value = "cost" }]
        aggregation   = "total"
        time_interval = %[1]q
        time_range = {
          mode            = "last"
          amount          = 1
          unit            = %[2]q
          include_current = false
        }
        exclude_partial_intervals = true
    }
}
`, interval, unit)
		checks = append(checks, statecheck.ExpectKnownValue("data.doit_report_query."+interval, tfjsonpath.New("result_json"), knownvalue.NotNull()))
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps:                    []resource.TestStep{{Config: config.String(), ConfigStateChecks: checks}},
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
