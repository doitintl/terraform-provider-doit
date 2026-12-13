package provider_test

import (
	"context"
	"regexp"
	"sync/atomic"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// Shared acceptance test helpers for non-onboarding resources and data sources.

// When data_source is omitted on create the API resolves it to billing-datahub
// for customers with DataHub metrics and to billing otherwise. These tests are
// tenant-agnostic: they assert the resolved value is one of the two and that it
// is stable, never which one.
var billingDataSourceResolved = knownvalue.StringRegexp(regexp.MustCompile(`^billing(-datahub)?$`))

// dataSourceStep returns a step applying cfg and checking the resolved
// data_source of addr at path, followed by the caller's drift check.
func dataSourceStep(cfg, addr string, path tfjsonpath.Path, want knownvalue.Check) resource.TestStep {
	return resource.TestStep{
		Config: cfg,
		ConfigStateChecks: []statecheck.StateCheck{
			statecheck.ExpectKnownValue(addr, path, want),
		},
	}
}

func driftStep(cfg string) resource.TestStep {
	return resource.TestStep{
		Config: cfg,
		ConfigPlanChecks: resource.ConfigPlanChecks{
			PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
		},
	}
}

// importGeneratedConfigStep imports address with an import block and
// -generate-config-out; the step fails unless the plan is empty.
func importGeneratedConfigStep(address string) resource.TestStep {
	return resource.TestStep{
		ResourceName:    address,
		ImportState:     true,
		ImportStateKind: resource.ImportBlockWithID,
		GenerateConfig:  true,
	}
}

type readDataSourceCountingProviderServer struct {
	tfprotov6.ProviderServer
	readDataSourceCalls *atomic.Int64
}

func (s *readDataSourceCountingProviderServer) ReadDataSource(ctx context.Context, req *tfprotov6.ReadDataSourceRequest) (*tfprotov6.ReadDataSourceResponse, error) {
	s.readDataSourceCalls.Add(1)

	return s.ProviderServer.ReadDataSource(ctx, req)
}
