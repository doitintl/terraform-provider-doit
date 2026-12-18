package provider_test

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider"
	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const warehouseAddr = "doit_datahub_warehouse_integration.this"

func warehouseImportStep() resource.TestStep {
	return resource.TestStep{
		ResourceName:      warehouseAddr,
		ImportState:       true,
		ImportStateVerify: true,
		// A run can complete between the apply and import without changing the ETag.
		ImportStateVerifyIgnore: []string{"last_", "latest_data_time"},
	}
}

func TestAccDatahubWarehouseIntegration(t *testing.T) {
	f := newTestAccWarehouseFixture()
	minimal := f.config("", "")
	schedule := f.config("lookback_days = 5\n run_cadence_hours = 12", "")
	timeout := f.config(`timeouts = { update = "12m" }`, "")
	sameID := statecheck.CompareValue(compare.ValuesSame())
	sameEtag := statecheck.CompareValue(compare.ValuesSame())
	scheduleCheck := func(days, hours string) resource.TestCheckFunc {
		return resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr(warehouseAddr, "lookback_days", days),
			resource.TestCheckResourceAttr(warehouseAddr, "run_cadence_hours", hours),
		)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccWarehousePreCheck(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: minimal, Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet(warehouseAddr, "id"),
				resource.TestCheckResourceAttrSet(warehouseAddr, "etag"),
				resource.TestCheckResourceAttr(warehouseAddr, "dataset", f.target),
				resource.TestCheckResourceAttr(warehouseAddr, "bigquery.view", f.view),
				scheduleCheck("3", "8"),
			), ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(warehouseAddr, tfjsonpath.New("snowflake"), knownvalue.Null()),
				sameID.AddStateValue(warehouseAddr, tfjsonpath.New("id")),
			}},
			driftStep(minimal),
			warehouseImportStep(),
			importGeneratedConfigStep(warehouseAddr),
			{
				Config: schedule,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(warehouseAddr, plancheck.ResourceActionUpdate),
				}},
				Check: scheduleCheck("5", "12"),
			},
			driftStep(schedule),
			{
				Config:            minimal,
				Check:             scheduleCheck("3", "8"),
				ConfigStateChecks: []statecheck.StateCheck{sameEtag.AddStateValue(warehouseAddr, tfjsonpath.New("etag"))},
			},
			driftStep(minimal),
			{
				Config: timeout,
				ConfigStateChecks: []statecheck.StateCheck{
					sameID.AddStateValue(warehouseAddr, tfjsonpath.New("id")),
					sameEtag.AddStateValue(warehouseAddr, tfjsonpath.New("etag")),
				},
			},
			driftStep(timeout),
		},
	})
}

func TestAccDatahubWarehouseIntegration_ClearOverrides(t *testing.T) {
	f := newTestAccWarehouseFixture()
	project := os.Getenv("TEST_DATAHUB_BIGQUERY_PROJECT_ID")
	lookup := fmt.Sprintf(`
data "doit_cloudconnect_v2_gcp_connections" "source" {
  filter = "scopeKind:gcp_dataset|projectId:%s|datasetId:%s|featureIds:datahub-bigquery"
}
`, project, os.Getenv("TEST_DATAHUB_BIGQUERY_DATASET_ID"))
	fields := []string{"billing_project_id", "connection_id", "location", "max_bytes_billed"}
	overrides := []string{
		fmt.Sprintf("billing_project_id = %q", project),
		"connection_id = one(data.doit_cloudconnect_v2_gcp_connections.source.items).id",
		`location = "us"`,
		"max_bytes_billed = 10737418240",
	}
	config := func(schedule string) string { return lookup + f.config(schedule, strings.Join(overrides, "\n")) }
	full := config("")
	sameID := statecheck.CompareValue(compare.ValuesSame())
	steps := []resource.TestStep{
		{Config: full, Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr(warehouseAddr, "bigquery.billing_project_id", project),
			resource.TestCheckResourceAttrSet(warehouseAddr, "bigquery.connection_id"),
			resource.TestCheckResourceAttr(warehouseAddr, "bigquery.location", "us"),
			resource.TestCheckResourceAttr(warehouseAddr, "bigquery.max_bytes_billed", "10737418240"),
		), ConfigStateChecks: []statecheck.StateCheck{sameID.AddStateValue(warehouseAddr, tfjsonpath.New("id"))}},
		driftStep(full), warehouseImportStep(), importGeneratedConfigStep(warehouseAddr),
	}
	clearStep := func(cfg string, cleared []string) resource.TestStep {
		checks := []plancheck.PlanCheck{plancheck.ExpectResourceAction(warehouseAddr, plancheck.ResourceActionUpdate)}
		for _, name := range []string{
			"etag", "update_time", "status",
			"last_dispatch_time", "last_run_time", "last_success_time", "latest_data_time", "last_run_status",
			"last_error", "last_error_code", "last_rows_ingested", "last_rows_skipped", "last_rows_duplicate", "last_batch_id",
		} {
			checks = append(checks, plancheck.ExpectUnknownValue(warehouseAddr, tfjsonpath.New(name)))
		}
		values := []statecheck.StateCheck{sameID.AddStateValue(warehouseAddr, tfjsonpath.New("id"))}
		for _, field := range cleared {
			values = append(values, statecheck.ExpectKnownValue(warehouseAddr, tfjsonpath.New("bigquery").AtMapKey(field), knownvalue.Null()))
		}
		return resource.TestStep{Config: cfg, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: checks}, ConfigStateChecks: values}
	}
	for i := range fields {
		overrides[i] = ""
		cfg := config("")
		steps = append(steps, clearStep(cfg, fields[:i+1]), driftStep(cfg))
	}
	// A sibling change also marks omitted optional attributes unknown.
	changed := config("lookback_days = 6")
	steps = append(steps, resource.TestStep{Config: full}, clearStep(changed, fields), driftStep(changed))
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccWarehousePreCheck(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps:                    steps,
	})
}

func TestAccDatahubWarehouseIntegration_Replace(t *testing.T) {
	f := newTestAccWarehouseFixture()
	first := f.config("", "")
	f.view += "_other"
	second := f.config("", "")
	f.target += "-other"
	third := f.config("", "")
	replace := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(warehouseAddr, plancheck.ResourceActionDestroyBeforeCreate)}}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccWarehousePreCheck(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: first}, driftStep(first),
			{Config: second, ConfigPlanChecks: replace, Check: resource.TestCheckResourceAttr(warehouseAddr, "bigquery.view", f.view)}, driftStep(second),
			{Config: third, ConfigPlanChecks: replace, Check: resource.TestCheckResourceAttr(warehouseAddr, "dataset", f.target)}, driftStep(third),
		},
	})
}

func TestAccDatahubWarehouseIntegration_Disappears(t *testing.T) {
	cfg := newTestAccWarehouseFixture().config("", "")
	var id, etag string
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccWarehousePreCheck(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: cfg, Check: func(s *terraform.State) error {
				rs, ok := s.RootModule().Resources[warehouseAddr]
				if !ok {
					return fmt.Errorf("missing %s", warehouseAddr)
				}
				id, etag = rs.Primary.ID, rs.Primary.Attributes["etag"]
				return nil
			}},
			{PreConfig: func() {
				if err := provider.DeleteDatahubWarehouseIntegrationForTest(t.Context(), os.Getenv("DOIT_HOST"), os.Getenv("DOIT_API_TOKEN"), os.Getenv("DOIT_CUSTOMER_CONTEXT"), id, etag); err != nil {
					t.Fatal(err)
				}
			}, Config: cfg, PlanOnly: true, ExpectNonEmptyPlan: true},
		},
	})
}

func TestAccDatahubWarehouseIntegration_Validation(t *testing.T) {
	f := newTestAccWarehouseFixture()
	f.target = "google-cloud"
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccWarehousePreCheck(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: f.config("", ""), ExpectError: regexp.MustCompile(`datahub\.reserved_dataset`)},
		},
	})
}
