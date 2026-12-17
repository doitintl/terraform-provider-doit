package provider_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccAllocation_SentinelRestore tests that a single allocation with a
// NullFallback sentinel value (e.g. "[Label N/A]") in component values
// round-trips correctly — after apply the state still contains "[Label N/A]"
// and no "inconsistent result" error is produced.
//
// The API strips NullFallback sentinels from the values list and returns
// values=[] with include_null=true. The provider must preserve the user's
// planned values in state to avoid a list-length mismatch.
func TestAccAllocation_SentinelRestore(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with "[Label N/A]" sentinel. Must not crash
			// with "inconsistent result".
			{
				Config: testAccAllocationSentinelOnly(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.sentinel",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.sentinel",
						tfjsonpath.New("rule").AtMapKey("components"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"include_null": knownvalue.Bool(true),
								// The sentinel must be preserved in state.
								"values": knownvalue.ListExact([]knownvalue.Check{
									knownvalue.StringExact("[Service N/A]"),
								}),
							}),
						}),
					),
				},
			},
			// Step 2: Re-apply — verify no drift.
			{
				Config: testAccAllocationSentinelOnly(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationSentinelOnly(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "sentinel" {
    name        = "%s-sentinel"
    description = "test allocation with sentinel value"
    rule = {
       formula = "A"
       components = [
        {
           key          = "service_description"
           mode         = "is"
           type         = "fixed"
           include_null = true
           values       = ["[Service N/A]"]
         }
       ]
    }
}
`, rName)
}

// TestAccAllocation_SentinelMixed tests that a single allocation with BOTH a
// NullFallback sentinel AND real values round-trips without "inconsistent result".
//
// The API strips the sentinel from the values list and sets include_null=true.
// If the provider writes the API response (which has N-1 values) to state,
// Terraform sees each value shifted by one index and crashes. The provider
// must preserve the user's planned values in state.
func TestAccAllocation_SentinelMixed(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAllocationSentinelMixed(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.sentinel_mixed",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.sentinel_mixed",
						tfjsonpath.New("rule").AtMapKey("components"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"include_null": knownvalue.Bool(true),
								"values": knownvalue.ListExact([]knownvalue.Check{
									// Both must be preserved in state.
									knownvalue.StringExact("[Service N/A]"),
									knownvalue.StringExact("AmazonCloudWatch"),
								}),
							}),
						}),
					),
				},
			},
			// Step 2: Re-apply — verify no drift.
			{
				Config: testAccAllocationSentinelMixed(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationSentinelMixed(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "sentinel_mixed" {
    name        = "%s-sentinel-mixed"
    description = "test allocation with sentinel and real values"
    rule = {
       formula = "A"
       components = [
        {
           key          = "service_description"
           mode         = "is"
           type         = "fixed"
           include_null = true
           values       = ["[Service N/A]", "AmazonCloudWatch"]
         }
       ]
    }
}
`, rName)
}

func TestAccAllocation_DuplicateSentinelValueOrder(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)
	config := fmt.Sprintf(`
resource "doit_allocation" "duplicate_sentinel_order" {
    name        = "%s-duplicate-sentinel-order"
    description = "test duplicate components with different sentinel positions"
    rule = {
        formula = "A OR B OR C"
        components = [
            {
                key          = "service_description"
                mode         = "is"
                type         = "fixed"
                include_null = true
                values       = ["[Service N/A]", "AmazonCloudWatch"]
            },
            {
                key          = "service_description"
                mode         = "is"
                type         = "fixed"
                include_null = true
                values       = ["AmazonCloudWatch", "[Service N/A]"]
            },
            {
                key          = "service_description"
                mode         = "is"
                type         = "fixed"
                include_null = true
                values       = ["AmazonCloudWatch"]
            },
        ]
    }
}
`, rName)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.duplicate_sentinel_order",
						tfjsonpath.New("rule").AtMapKey("components"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"values": knownvalue.ListExact([]knownvalue.Check{
									knownvalue.StringExact("[Service N/A]"), knownvalue.StringExact("AmazonCloudWatch"),
								}),
							}),
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"values": knownvalue.ListExact([]knownvalue.Check{
									knownvalue.StringExact("AmazonCloudWatch"), knownvalue.StringExact("[Service N/A]"),
								}),
							}),
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"values": knownvalue.ListExact([]knownvalue.Check{
									knownvalue.StringExact("AmazonCloudWatch"),
								}),
							}),
						}),
					),
				},
			},
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// TestAccAllocation_CanonicalServiceName tests that a single allocation with a
// long canonical service_description value creates successfully and produces no
// drift on re-apply.
//
// Asserts:
//   - Step 1: Create with canonical name succeeds
//   - Step 2: Re-apply produces empty plan (no drift)
func TestAccAllocation_CanonicalServiceName(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with the canonical service name.
			{
				Config: testAccAllocationCanonicalServiceName(rName),
			},
			// Step 2: Verify no drift on re-apply.
			{
				Config: testAccAllocationCanonicalServiceName(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccAllocation_SuffixedValueRejected verifies that the API rejects filter
// values with known suffixes (e.g. "(EKS)") with a 400 error.
//
// Historical context: The API previously silently stripped known suffixes. As of
// April 2026, it now returns a 400 error instructing the user to use the
// canonical name. This test ensures we detect if the API behavior changes again.
//
// Asserts:
//   - Step 1: Create with suffixed value fails with expected error message
func TestAccAllocation_SuffixedValueRejected(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationSuffixedServiceName(rName),
				ExpectError: regexp.MustCompile(`invalid filter value`),
			},
		},
	})
}

func testAccAllocationCanonicalServiceName(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "norm" {
    name        = "%s-value-norm"
    description = "test allocation with canonical service name"
    rule = {
       formula = "A"
       components = [
        {
           key    = "service_description"
           mode   = "is"
           type   = "fixed"
           values = ["Amazon Elastic Container Service for Kubernetes"]
         }
       ]
    }
}
`, rName)
}

func testAccAllocationSuffixedServiceName(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "norm" {
    name        = "%s-value-norm"
    description = "test allocation with suffixed service name"
    rule = {
       formula = "A"
       components = [
        {
           key    = "service_description"
           mode   = "is"
           type   = "fixed"
           values = ["Amazon Elastic Container Service for Kubernetes (EKS)"]
         }
       ]
    }
}
`, rName)
}
