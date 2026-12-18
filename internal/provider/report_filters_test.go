package provider_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccReport_WithFilterEmptyValues tests that a filter with values = [] is handled
// correctly. This exercises the report filter value handling logic where types.ListNull
// was used for filter values when the API returned nil.
func TestAccReport_WithFilterEmptyValues(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithFilterEmptyValues(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.filter_empty_values",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListSizeExact(1)),
				},
			},
			// Step 2: Re-apply - verify no drift
			{
				Config: testAccReportWithFilterEmptyValues(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithFilterEmptyValues(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "filter_empty_values" {
  name = "test-filter-empty-values-%d"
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
    filters = [
      {
        id      = "cloud_provider"
        type    = "fixed"
        inverse = false
        values  = []
        mode    = "is"
      }
    ]
  }
}
`, i)
}

// TestAccReport_IncludeNull tests that the include_null property on report filters
// round-trips correctly without causing drift.
func TestAccReport_IncludeNull(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithIncludeNull(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":         knownvalue.StringExact("fixed"),
								"id":           knownvalue.StringExact("country"),
								"mode":         knownvalue.StringExact("is"),
								"include_null": knownvalue.Bool(true),
								"values":       knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("BE")}),
							}),
						}),
					),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccReportWithIncludeNull(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithIncludeNull(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-include-null-%d"
	description = "Report testing include_null filter property"
	config = {
		metrics = [{
		  type  = "basic"
		  value = "cost"
		}]
		aggregation   = "total"
		time_interval = "month"
		filters = [
		  {
			id           = "country"
			type         = "fixed"
			inverse      = false
			include_null = true
			values       = ["BE"]
			mode         = "is"
		  }
		]
		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

// TestAccReport_FilterValuesPreservedOnUpdate verifies that filter values survive
// a report update that modifies an unrelated field (labels). This reproduces the
// scenario where the API's ToFilter() normalization dropped filter values during
// an update, causing "element 0 has vanished" errors.
// See: https://github.com/doitintl/df-dci-automations/actions/runs/23549764622
func TestAccReport_FilterValuesPreservedOnUpdate(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create a report with filters and no labels
			{
				Config: testAccReportFilterValuesStep1(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.filter_update",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.filter_update",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":         knownvalue.StringExact("fixed"),
								"id":           knownvalue.StringExact("service_description"),
								"mode":         knownvalue.StringExact("is"),
								"include_null": knownvalue.Bool(true),
								"values":       knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("Compute Engine")}),
							}),
						}),
					),
				},
			},
			// Step 2: Verify no drift before update
			{
				Config: testAccReportFilterValuesStep1(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Update by adding a label — filter values must survive
			{
				Config: testAccReportFilterValuesStep2(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.filter_update",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					// Verify labels were added
					statecheck.ExpectKnownValue(
						"doit_report.filter_update",
						tfjsonpath.New("labels"),
						knownvalue.ListSizeExact(1)),
					// Verify filter values survived the update
					statecheck.ExpectKnownValue(
						"doit_report.filter_update",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":         knownvalue.StringExact("fixed"),
								"id":           knownvalue.StringExact("service_description"),
								"mode":         knownvalue.StringExact("is"),
								"include_null": knownvalue.Bool(true),
								"values":       knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("Compute Engine")}),
							}),
						}),
					),
				},
			},
			// Step 4: Verify no drift after update
			{
				Config: testAccReportFilterValuesStep2(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccReport_CaseInsensitive tests that the case_insensitive property on report filters
// round-trips correctly without causing drift. Uses mode="contains" with a lowercase
// value to exercise the case-insensitive matching path.
func TestAccReport_CaseInsensitive(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithCaseInsensitive(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":             knownvalue.StringExact("fixed"),
								"id":               knownvalue.StringExact("country"),
								"mode":             knownvalue.StringExact("contains"),
								"case_insensitive": knownvalue.Bool(true),
								"values":           knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("be")}),
							}),
						}),
					),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccReportWithCaseInsensitive(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// Step 1: Report with filter, no labels.
func testAccReportFilterValuesStep1(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "filter_update" {
    name = "test-filter-update-%d"
    description = "Report testing filter values survive update"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        filters = [
          {
            id           = "service_description"
            type         = "fixed"
            include_null = true
            values       = ["Compute Engine"]
            mode         = "is"
          }
        ]
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

// Step 2: Same report but with a label added (triggers update).
func testAccReportFilterValuesStep2(i int) string {
	return fmt.Sprintf(`
resource "doit_label" "filter_test" {
  name  = "test-filter-update-label-%d"
  color = "blue"
}

resource "doit_report" "filter_update" {
    name = "test-filter-update-%d"
    description = "Report testing filter values survive update"
    labels = [doit_label.filter_test.id]
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        filters = [
          {
            id           = "service_description"
            type         = "fixed"
            include_null = true
            values       = ["Compute Engine"]
            mode         = "is"
          }
        ]
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i, i)
}

func testAccReportWithCaseInsensitive(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-case-insensitive-%d"
	description = "Report testing case_insensitive filter property"
	config = {
		metrics = [{
		  type  = "basic"
		  value = "cost"
		}]
		aggregation   = "total"
		time_interval = "month"
		filters = [
		  {
			id               = "country"
			type             = "fixed"
			inverse          = false
			case_insensitive = true
			values           = ["be"]
			mode             = "contains"
		  }
		]
		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

// TestAccReport_FilterWithoutInverse verifies that a filter config omitting
// the optional `inverse` attribute creates successfully and produces no drift
// on re-apply. The `inverse` field uses ValueBoolPointer() so it is sent as
// nil (omitted via omitempty) when unset, matching alert/budget behaviour.
func TestAccReport_FilterWithoutInverse(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportFilterWithoutInverse(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.no_inverse",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.no_inverse",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":   knownvalue.StringExact("fixed"),
								"id":     knownvalue.StringExact("cloud_provider"),
								"mode":   knownvalue.StringExact("is"),
								"values": knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("google-cloud")}),
							}),
						}),
					),
				},
			},
			// Re-apply the same config and assert an empty plan,
			// confirming the omitted inverse field causes no state drift.
			{
				Config: testAccReportFilterWithoutInverse(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportFilterWithoutInverse(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "no_inverse" {
    name = "test-no-inverse-%d"
	description = "Report testing filter without inverse field set"
	config = {
		metrics = [{
		  type  = "basic"
		  value = "cost"
		}]
		aggregation   = "total"
		time_interval = "month"
		filters = [
		  {
			id     = "cloud_provider"
			type   = "fixed"
			values = ["google-cloud"]
			mode   = "is"
		  }
		]
		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

// TestAccReport_FilterValuesNAStripped reproduces the exact bug where using legacy
// "[... N/A]" filter values causes "Provider produced inconsistent result" errors.
// The DoIT API silently strips these values and converts them to includeNull: true.
// For example, sending values=["[Customer N/A]"] returns values=[] + includeNull=true.
// Without the defensive fix, the provider sees the values vanish and crashes.
// See: https://github.com/doitintl/df-dci-automations/actions/runs/23655331590
// See: https://doitintl.atlassian.net/browse/CMP-38116
func TestAccReport_FilterValuesNAStripped(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with [Customer N/A] — the API will strip this value
			// and return values=[] + includeNull=true. The provider must preserve
			// the user's configured values to avoid "element 0 has vanished".
			{
				Config: testAccReportFilterNAStrippedConfig(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.filter_na_stripped",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"values": knownvalue.ListExact([]knownvalue.Check{
									knownvalue.StringExact("[Customer N/A]"),
								}),
							}),
						}),
					),
				},
			},
			// Step 2: Verify no drift on re-plan — this is the critical check.
			// Without the fix, the provider would return values=[] from the API
			// response, causing Terraform to detect drift every time.
			{
				Config: testAccReportFilterNAStrippedConfig(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccReport_FilterValuesMixedWithNA covers the scenario where a filter
// contains BOTH a real value AND a legacy "[... N/A]" sentinel, e.g.:
//
//	values = ["Compute Engine", "[Service N/A]"]
//
// The API strips the sentinel and returns values=["Compute Engine"] + includeNull=true.
// Unlike the pure-NA case (where the API returns values=[] and the blunt fallback fires),
// here apiHasValues=true, and the provider must use include_null-based detection to
// restore the "[Service N/A]" sentinel so that state continues to match configuration
// and no perpetual drift is introduced.
// See: https://doitintl.atlassian.net/browse/CMP-38116
func TestAccReport_FilterValuesMixedWithNA(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with ["Compute Engine", "[Service N/A]"].
			// The API will return values=["Compute Engine"] + includeNull=true.
			// The provider must restore the "[Service N/A]" sentinel so that
			// the state matches the plan exactly.
			{
				Config: testAccReportFilterMixedNAConfig(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.filter_mixed_na",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"id":   knownvalue.StringExact("service_description"),
								"mode": knownvalue.StringExact("is"),
								// Both the real value and the sentinel must be present in state.
								"values": knownvalue.ListExact([]knownvalue.Check{
									knownvalue.StringExact("Compute Engine"),
									knownvalue.StringExact("[Service N/A]"),
								}),
							}),
						}),
					),
				},
			},
			// Step 2: Verify no drift on re-plan.
			// Without the smarter fix, the provider returns values=["Compute Engine"]
			// (API response, without the sentinel), causing perpetual drift.
			{
				Config: testAccReportFilterMixedNAConfig(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportFilterMixedNAConfig(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "filter_mixed_na" {
    name = "test-filter-mixed-na-%d"
    description = "Reproduces API-stripping of N/A sentinel when mixed with real values"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        filters = [
          {
            id      = "service_description"
            type    = "fixed"
            inverse = false
            values  = ["Compute Engine", "[Service N/A]"]
            mode    = "is"
          }
        ]
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

func testAccReportFilterNAStrippedConfig(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "filter_na_stripped" {
    name = "test-filter-na-stripped-%d"
    description = "Reproduces API stripping N/A filter values"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        filters = [
          {
            id      = "csp_primary_domain"
            type    = "fixed"
            inverse = true
            values  = ["[Customer N/A]"]
            mode    = "is"
          }
        ]
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

// TestAccReport_IncludeNullOnlyNoValues tests that a filter with include_null = true
// and NO values is accepted by the API and round-trips without drift.
//
// PR #51575 (fix(analytics): allow include_null and empty values public-api) is
// deployed and the report API accepts this configuration. This test verifies the
// full round-trip: the provider sends include_null=true with an empty values list,
// the API stores it, and the provider reads it back without drift.
//
// If this test fails with a provider inconsistency error, check that report.go
// correctly maps a nil/empty API values list to an empty Terraform list (not null)
// when includeNull=true is set in the filter.
func TestAccReport_IncludeNullOnlyNoValues(t *testing.T) {

	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportIncludeNullOnlyNoValues(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":         knownvalue.StringExact("fixed"),
								"id":           knownvalue.StringExact("service_description"),
								"mode":         knownvalue.StringExact("is"),
								"include_null": knownvalue.Bool(true),
								// values must be empty — no sentinel needed
								"values": knownvalue.ListExact([]knownvalue.Check{}),
							}),
						}),
					),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccReportIncludeNullOnlyNoValues(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportIncludeNullOnlyNoValues(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name        = "test-report-include-null-only-%d"
    description = "Report testing include_null=true with no values (pending PR #51575)"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        filters = [
          {
            id           = "service_description"
            type         = "fixed"
            inverse      = false
            include_null = true
            values       = []
            mode         = "is"
          }
        ]
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

func TestAccReport_ClearFilterMode(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with mode explicitly set.
			{
				Config: testAccReportWithFilterMode(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":   knownvalue.StringExact("fixed"),
								"id":     knownvalue.StringExact("cloud_provider"),
								"mode":   knownvalue.StringExact("contains"),
								"values": knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("amazon")}),
							}),
						}),
					),
				},
			},
			// Step 2: Drift check.
			{
				Config: testAccReportWithFilterMode(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Clear mode by omitting it from config.
			{
				Config: testAccReportWithFilterModeCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_report.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("doit_report.this", "config.filters.0.mode"),
				),
			},
			// Step 4: Drift check — cleared mode should produce no drift.
			{
				Config: testAccReportWithFilterModeCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithFilterMode(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-clear-filter-mode-%d"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        filters = [
          {
            id      = "cloud_provider"
            type    = "fixed"
            inverse = false
            mode    = "contains"
            values  = ["amazon"]
          }
        ]
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

func testAccReportWithFilterModeCleared(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-clear-filter-mode-%d"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        filters = [
          {
            id      = "cloud_provider"
            type    = "fixed"
            inverse = false
            values  = ["amazon"]
          }
        ]
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}
