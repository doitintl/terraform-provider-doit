package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSelectAcceptanceTests(t *testing.T) {
	t.Parallel()

	baseFiles := func() map[string]string {
		return map[string]string{
			"go.mod": "module github.com/doitintl/terraform-provider-doit\n\ngo 1.27.4\n",
			"internal/provider/provider_registry.go": `package provider

import (
	"context"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

func (p *doitProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewAlertDataSource,
		NewPs4cGcpBillingAccountDataSource,
		NewBillingV2AwsAccountDataSource,
		NewBillingV2GcpAccountDataSource,
		NewCloudconnectV2AwsRequirementsDataSource,
		NewCloudconnectV2AzureRequirementsDataSource,
	}
}

func (p *doitProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewAlertResource,
		NewBudgetResource,
		NewLabelResource,
		NewRoleResource,
		NewBillingV2AwsAccountResource,
		NewBillingV2GcpAccountResource,
	}
}
`,
			"internal/provider/models/models_gen.go": `package models

type Client struct{}
type ClientOption func(*Client) error

func NewClient(server string, opts ...ClientOption) (*Client, error) { return &Client{}, nil }
func (c *Client) applyEditors() {}

type ClientInterface interface {
	GetAlert(id string) error
	GetBudget(id string) error
	GetGcpBillingAccount(id string) error
}

type ClientWithResponses struct{ ClientInterface }
type ClientWithResponsesInterface interface {
	GetAlertWithResponse(id string) (*GetAlertResp, error)
	GetBudgetWithResponse(id string) (*GetBudgetResp, error)
	GetGcpBillingAccountWithResponse(id string) (*GetGcpBillingAccountResp, error)
}

type AlertModel struct {
	Name string
}
type BudgetModel struct {
	Amount float64
}
type Ps4cGcpModel struct {
	Id string
}
type UnusedModel struct {
	X int
}

type GetAlertResp struct{ JSON200 *AlertModel }
type GetBudgetResp struct{ JSON200 *BudgetModel }
type GetGcpBillingAccountResp struct{ JSON200 *Ps4cGcpModel }

func ParseGetAlertResp() (*GetAlertResp, error) { return &GetAlertResp{}, nil }
func ParseGetBudgetResp() (*GetBudgetResp, error) { return &GetBudgetResp{}, nil }
func ParseGetGcpBillingAccountResp() (*GetGcpBillingAccountResp, error) { return &GetGcpBillingAccountResp{}, nil }

func (c *ClientWithResponses) GetAlertWithResponse(id string) (*GetAlertResp, error) {
	_ = c.GetAlert(id)
	return ParseGetAlertResp()
}
func (c *ClientWithResponses) GetBudgetWithResponse(id string) (*GetBudgetResp, error) {
	_ = c.GetBudget(id)
	return ParseGetBudgetResp()
}
func (c *ClientWithResponses) GetGcpBillingAccountWithResponse(id string) (*GetGcpBillingAccountResp, error) {
	_ = c.GetGcpBillingAccount(id)
	return ParseGetGcpBillingAccountResp()
}
`,
			"internal/provider/models/v2/models_gen.go": `package v2

type Client struct{}
type ClientOption func(*Client) error

func NewClient(server string, opts ...ClientOption) (*Client, error) { return &Client{}, nil }

type ClientInterface interface {
	GetAwsBillingAccount(id string) error
	GetGcpBillingAccount(id string) error
}

type ClientWithResponses struct{ ClientInterface }
type ClientWithResponsesInterface interface {
	GetAwsBillingAccountWithResponse(id string) (*GetAwsBillingAccountResp, error)
	GetGcpBillingAccountWithResponse(id string) (*GetGcpBillingAccountResp, error)
}

type AwsBillingModel struct {
	AccountId string
}
type GcpBillingModel struct {
	BillingId string
}

type GetAwsBillingAccountResp struct{ JSON200 *AwsBillingModel }
type GetGcpBillingAccountResp struct{ JSON200 *GcpBillingModel }

func (c *ClientWithResponses) GetAwsBillingAccountWithResponse(id string) (*GetAwsBillingAccountResp, error) {
	return &GetAwsBillingAccountResp{}, nil
}
func (c *ClientWithResponses) GetGcpBillingAccountWithResponse(id string) (*GetGcpBillingAccountResp, error) {
	return &GetGcpBillingAccountResp{}, nil
}
`,
			"internal/provider/resource_alert/alert_resource_gen.go":                   "package resource_alert\n\ntype AlertResourceModel struct{}\n",
			"internal/provider/datasource_cloudconnect_v2_aws_requirements/req_gen.go": "package datasource_cloudconnect_v2_aws_requirements\n\ntype ReqModel struct{}\n",
			"internal/provider/shared_helpers.go": `package provider

const (
	StatusFirst = iota
	StatusSecond
)

func sharedHelperForThree() string {
	if StatusFirst == 0 {
		return "ok"
	}
	return "no"
}

func unusedHelper() string {
	return "unused"
}
`,
			"internal/provider/alert_resource.go": `package provider

import (
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_alert"
)

type alertResource struct {
	client models.ClientWithResponsesInterface
}

func NewAlertResource() any { return &alertResource{} }

func (r *alertResource) Create() {
	_, _ = r.client.GetAlertWithResponse("1")
	_ = resource_alert.AlertResourceModel{}
	_ = sharedHelperForThree()
}
`,
			"internal/provider/alert_plan_modifiers.go": `package provider

func (r *alertResource) ModifyPlan() {}
`,
			"internal/provider/alert_data_source.go": `package provider

import "github.com/doitintl/terraform-provider-doit/internal/provider/models"

type alertDataSource struct {
	client *models.ClientWithResponses
}

func NewAlertDataSource() any { return &alertDataSource{} }

func (d *alertDataSource) Read() {
	_, _ = d.client.GetAlertWithResponse("1")
}
`,
			"internal/provider/budget_resource.go": `package provider

import "github.com/doitintl/terraform-provider-doit/internal/provider/models"

type budgetResource struct {
	client *models.ClientWithResponses
}

func NewBudgetResource() any { return &budgetResource{} }

func (r *budgetResource) Create() {
	_, _ = r.client.GetBudgetWithResponse("1")
	_ = sharedHelperForThree()
}
`,
			"internal/provider/label_resource.go": `package provider

type labelResource struct{}

func NewLabelResource() any { return &labelResource{} }

func (r *labelResource) Create() {
	_ = sharedHelperForThree()
}
`,
			"internal/provider/role_resource.go": `package provider

type roleResource struct{}

func NewRoleResource() any { return &roleResource{} }
`,
			"internal/provider/ps4c_gcp_billing_account_data_source.go": `package provider

import "github.com/doitintl/terraform-provider-doit/internal/provider/models"

type ps4cGcpBillingAccountDataSource struct {
	client *models.ClientWithResponses
}

func NewPs4cGcpBillingAccountDataSource() any { return &ps4cGcpBillingAccountDataSource{} }

func (d *ps4cGcpBillingAccountDataSource) Read() {
	_, _ = d.client.GetGcpBillingAccountWithResponse("1")
}
`,
			"internal/provider/billing_v2_aws_account_resource.go": `package provider

import modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"

type billingV2AwsAccountResource struct {
	client *modelsv2.ClientWithResponses
}

func NewBillingV2AwsAccountResource() any { return &billingV2AwsAccountResource{} }

func (r *billingV2AwsAccountResource) Create() {
	_, _ = r.client.GetAwsBillingAccountWithResponse("1")
}
`,
			"internal/provider/billing_v2_aws_account_data_source.go": `package provider

type billingV2AwsAccountDataSource struct{}

func NewBillingV2AwsAccountDataSource() any { return &billingV2AwsAccountDataSource{} }
`,
			"internal/provider/billing_v2_gcp_account_resource.go": `package provider

import modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"

type billingV2GcpAccountResource struct {
	client *modelsv2.ClientWithResponses
}

func NewBillingV2GcpAccountResource() any { return &billingV2GcpAccountResource{} }

func (r *billingV2GcpAccountResource) Create() {
	_, _ = r.client.GetGcpBillingAccountWithResponse("1")
}
`,
			"internal/provider/billing_v2_gcp_account_data_source.go": `package provider

import modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"

type billingV2GcpAccountDataSource struct {
	client *modelsv2.ClientWithResponses
}

func NewBillingV2GcpAccountDataSource() any { return &billingV2GcpAccountDataSource{} }

func (d *billingV2GcpAccountDataSource) Read() {
	_, _ = d.client.GetGcpBillingAccountWithResponse("1")
}
`,
			"internal/provider/cloudconnect_v2_aws_requirements_data_source.go": `package provider

import "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_requirements"

type cloudconnectV2AwsRequirementsDataSource struct{}

func NewCloudconnectV2AwsRequirementsDataSource() any { return &cloudconnectV2AwsRequirementsDataSource{} }

func (d *cloudconnectV2AwsRequirementsDataSource) Read() {
	_ = datasource_cloudconnect_v2_aws_requirements.ReqModel{}
}
`,
			"internal/provider/cloudconnect_v2_azure_requirements_data_source.go": `package provider

import "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_requirements"

type cloudconnectV2AzureRequirementsDataSource struct{}

func NewCloudconnectV2AzureRequirementsDataSource() any { return &cloudconnectV2AzureRequirementsDataSource{} }

func (d *cloudconnectV2AzureRequirementsDataSource) Read() {
	_ = datasource_cloudconnect_v2_aws_requirements.ReqModel{}
}
`,
			"internal/provider/export_test.go": `package provider

func AlertExportHelper() string { return "alert" }
`,
			"internal/provider/acc_helpers_test.go": `package provider_test

func sharedAccHelperForRole() string { return "role" }
`,
			"internal/provider/onboarding_acc_test.go": `package provider_test

func testAccOnboardingPreCheck() {}
`,
			"internal/provider/alert_resource_test.go": `package provider_test

import (
	"testing"
	"github.com/doitintl/terraform-provider-doit/internal/provider"
)

func TestAccAlert_Basic(t *testing.T) { _ = provider.AlertExportHelper() }
func TestAccAlert_Update(t *testing.T) {}
`,
			"internal/provider/alert_data_source_test.go": `package provider_test

import "testing"

func TestAccAlertDataSource_Basic(t *testing.T) {}
`,
			"internal/provider/budget_resource_test.go": `package provider_test

import "testing"

func TestAccBudget_Basic(t *testing.T) {}
`,
			"internal/provider/label_resource_test.go": `package provider_test

import "testing"

func TestAccLabel_Basic(t *testing.T) {}
`,
			"internal/provider/role_resource_test.go": `package provider_test

import "testing"

func TestAccRole_Basic(t *testing.T) { _ = sharedAccHelperForRole() }
func TestAccRole_Extra(t *testing.T) {}
`,
			"internal/provider/ps4c_gcp_billing_account_data_source_test.go": `package provider_test

import "testing"

func TestAccPs4cGcpBillingAccountDataSource_Basic(t *testing.T) {}
`,
			"internal/provider/cloudconnect_v2_aws_requirements_data_source_test.go": `package provider_test

import "testing"

func TestAccCloudconnectV2AwsRequirementsDataSource_Core(t *testing.T) {}
`,
			"internal/provider/cloudconnect_v2_azure_requirements_data_source_test.go": `package provider_test

import "testing"

func TestAccCloudconnectV2AzureRequirementsDataSource_Discovery(t *testing.T) {}
`,
			"internal/provider/billing_v2_aws_account_resource_test.go": `package provider_test

import "testing"

func TestAccOnboardingAwsBillingAccount(t *testing.T) { testAccOnboardingPreCheck() }
`,
			"internal/provider/billing_v2_gcp_account_resource_test.go": `package provider_test

import "testing"

const gcpConfig = ` + "`" + `
resource "doit_billing_v2_gcp_account" "this" {}
data "doit_billing_v2_gcp_account" "this" {}
` + "`" + `

func TestAccOnboardingGcpBillingAccount_Lifecycle(t *testing.T) {
	testAccOnboardingPreCheck()
	_ = gcpConfig
}
`,
		}
	}

	writeTree := func(t *testing.T, files map[string]string) string {
		t.Helper()
		dir := t.TempDir()
		for rel, content := range files {
			abs := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
				t.Fatalf("mkdir %s: %v", abs, err)
			}
			if err := os.WriteFile(abs, []byte(content), 0o600); err != nil {
				t.Fatalf("write %s: %v", abs, err)
			}
		}
		return dir
	}

	runCase := func(t *testing.T, files map[string]string, diffs []FileDiff, threshold float64) *SelectionResult {
		t.Helper()
		dir := writeTree(t, files)
		g, err := buildRepoGraph(dir)
		if err != nil {
			t.Fatalf("buildRepoGraph: %v", err)
		}
		return selectAcceptanceTests(g, diffs, SelectOptions{Threshold: threshold})
	}

	t.Run("1_single_resource_edit", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		line := lineContaining(t, files["internal/provider/label_resource.go"], `func (r *labelResource) Create()`)
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/label_resource.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, 0.50)

		assertResult(t, res, ModeSubset, "^TestAccLabel(_|$)", 1, []string{"TestAccLabel"}, []string{})
	})

	t.Run("2_models_v1_single_type_edit", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		line := lineContaining(t, files["internal/provider/models/models_gen.go"], `Name string`)
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/models/models_gen.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, 0.50)

		assertResult(t, res, ModeSubset, "^(TestAccAlert|TestAccAlertDataSource)(_|$)", 3, []string{"TestAccAlert", "TestAccAlertDataSource"}, []string{})
	})

	t.Run("3_models_v1_client_interface_single_method_line", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		line := lineContaining(t, files["internal/provider/models/models_gen.go"], `GetBudgetWithResponse(id string)`)
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/models/models_gen.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, 0.50)

		assertResult(t, res, ModeSubset, "^TestAccBudget(_|$)", 1, []string{"TestAccBudget"}, []string{})
	})

	t.Run("4_models_comment_only_edit", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		files["internal/provider/models/models_gen.go"] = strings.Replace(
			files["internal/provider/models/models_gen.go"],
			"type BudgetModel struct {",
			"// BudgetModel updated doc.\ntype BudgetModel struct {",
			1,
		)
		line := lineContaining(t, files["internal/provider/models/models_gen.go"], "// BudgetModel updated doc.")
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/models/models_gen.go",
			Status: StatusModified,
			Hunks: []DiffHunk{{
				NewStart:     line,
				NewCount:     1,
				AddedLines:   []string{"// BudgetModel updated doc."},
				RemovedLines: []string{"// BudgetModel old doc."},
			}},
		}}, 0.50)

		assertResult(t, res, ModeNone, "", 0, []string{}, []string{})
	})

	t.Run("5_models_unused_type", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		line := lineContaining(t, files["internal/provider/models/models_gen.go"], `X int`)
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/models/models_gen.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, 0.50)

		assertResult(t, res, ModeNone, "", 0, []string{}, []string{})
	})

	t.Run("6_models_v1_core_client_edit", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		line := lineContaining(t, files["internal/provider/models/models_gen.go"], `func NewClient(`)
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/models/models_gen.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, 0.50)

		assertResult(t, res, ModeFull, "^TestAcc", 10, nil, []string{})
	})

	t.Run("7_models_v2_billing_only_edit", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		line := lineContaining(t, files["internal/provider/models/v2/models_gen.go"], `AccountId string`)
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/models/v2/models_gen.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, 0.50)

		assertResult(t, res, ModeNone, "", 0, []string{}, []string{"aws"})
	})

	t.Run("models_v2_datahub_main_suite", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		registry := "internal/provider/provider_registry.go"
		files[registry] = strings.Replace(files[registry], "NewRoleResource,", "NewRoleResource, NewDatahubWarehouseIntegrationResource,", 1)
		files[modelsV2RelPath] += `
type WarehouseIntegration struct {
	WarehouseType string
}
func (c *ClientWithResponses) GetDatahubWarehouseIntegrationWithResponse(id string) (*WarehouseIntegration, error) {
	return &WarehouseIntegration{}, nil
}
`
		files["internal/provider/datahub_warehouse_integration_resource.go"] = `package provider

import modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"

type datahubWarehouseIntegrationResource struct{ client *modelsv2.ClientWithResponses }
func NewDatahubWarehouseIntegrationResource() any { return &datahubWarehouseIntegrationResource{} }
func (r *datahubWarehouseIntegrationResource) Read() {
	_, _ = r.client.GetDatahubWarehouseIntegrationWithResponse("id")
}
`
		files["internal/provider/datahub_warehouse_integration_resource_test.go"] = `package provider_test

import "testing"

func TestAccDatahubWarehouseIntegration_Basic(t *testing.T) {}
`
		for _, marker := range []string{"WarehouseType string", "return &WarehouseIntegration{}"} {
			line := lineContaining(t, files[modelsV2RelPath], marker)
			res := runCase(t, files, []FileDiff{{
				Path: modelsV2RelPath, Status: StatusModified,
				Hunks: []DiffHunk{{NewStart: line, NewCount: 1}},
			}}, 0.50)
			assertResult(t, res, ModeSubset, "^TestAccDatahubWarehouseIntegration(_|$)", 1, []string{"TestAccDatahubWarehouseIntegration"}, []string{})
		}

		testDatahubGeneratedClientDiff(t, files)
	})

	t.Run("8_models_v2_overlapping_method_disambiguation", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		line := lineContaining(t, files["internal/provider/models/v2/models_gen.go"], `BillingId string`)
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/models/v2/models_gen.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, 0.50)

		// Must select onboarding gcp (via billing_v2_gcp_account_*), NOT v1 Ps4cGcpBillingAccountDataSource.
		assertResult(t, res, ModeNone, "", 0, []string{}, []string{"gcp"})
	})

	t.Run("9_registry_new_resource_and_onboarding_registration", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		lineRole := lineContaining(t, files["internal/provider/provider_registry.go"], `NewRoleResource,`)
		resMain := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/provider_registry.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: lineRole, NewCount: 1}},
		}}, 0.50)
		assertResult(t, resMain, ModeSubset, "^TestAccRole(_|$)", 2, []string{"TestAccRole"}, []string{})

		lineOnb := lineContaining(t, files["internal/provider/provider_registry.go"], `NewBillingV2AwsAccountResource,`)
		resOnb := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/provider_registry.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: lineOnb, NewCount: 1}},
		}}, 0.50)
		assertResult(t, resOnb, ModeNone, "", 0, []string{}, []string{"aws"})
	})

	t.Run("10_unused_helper_in_shared_file", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		line := lineContaining(t, files["internal/provider/shared_helpers.go"], `return "unused"`)
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/shared_helpers.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, 0.50)

		assertResult(t, res, ModeNone, "", 0, []string{}, []string{})
	})

	t.Run("11_shared_helper_used_by_three_entities", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		line := lineContaining(t, files["internal/provider/shared_helpers.go"], `return "ok"`)
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/shared_helpers.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, 0.50)

		// Alert (2) + AlertDataSource (1) + Budget (1) + Label (1) = 5/10 <= 50% (0.50*10 = 5.0).
		assertResult(t, res, ModeSubset, "^(TestAccAlert|TestAccAlertDataSource|TestAccBudget|TestAccLabel)(_|$)", 5, []string{"TestAccAlert", "TestAccAlertDataSource", "TestAccBudget", "TestAccLabel"}, []string{})
	})

	t.Run("12_shared_helper_exceeds_threshold_escalates_full", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		line := lineContaining(t, files["internal/provider/shared_helpers.go"], `return "ok"`)
		// With threshold 0.30, 5/10 (50%) exceeds 30% -> full.
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/shared_helpers.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, 0.30)

		assertResult(t, res, ModeFull, "^TestAcc", 10, []string{"TestAccAlert", "TestAccAlertDataSource", "TestAccBudget", "TestAccLabel"}, []string{})
	})

	t.Run("13_generated_schema_single_and_shared", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		resSingle := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/resource_alert/alert_resource_gen.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: 3, NewCount: 1}},
		}}, 0.50)
		assertResult(t, resSingle, ModeSubset, "^(TestAccAlert|TestAccAlertDataSource)(_|$)", 3, []string{"TestAccAlert", "TestAccAlertDataSource"}, []string{})

		resShared := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/datasource_cloudconnect_v2_aws_requirements/req_gen.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: 3, NewCount: 1}},
		}}, 0.50)
		assertResult(t, resShared, ModeSubset, "^(TestAccCloudconnectV2AwsRequirementsDataSource|TestAccCloudconnectV2AzureRequirementsDataSource)(_|$)", 2,
			[]string{"TestAccCloudconnectV2AwsRequirementsDataSource", "TestAccCloudconnectV2AzureRequirementsDataSource"}, []string{})
	})

	t.Run("14_unit_test_only_change", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/alert_internal_test.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: 10, NewCount: 2}},
		}}, 0.50)

		assertResult(t, res, ModeNone, "", 0, []string{}, []string{})
	})

	t.Run("15_docs_examples_tools_change", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		res := runCase(t, files, []FileDiff{
			{Path: "docs/resources/alert.md", Status: StatusModified},
			{Path: "examples/resources/doit_alert/resource.tf", Status: StatusModified},
			{Path: "tools/select-acc-tests/main.go", Status: StatusModified},
		}, 0.50)

		assertResult(t, res, ModeNone, "", 0, []string{}, []string{})
	})

	t.Run("16_core_plumbing_files", func(t *testing.T) {
		t.Parallel()
		corePaths := []string{
			"internal/provider/provider.go",
			"internal/provider/client.go",
			"internal/provider/timeouts.go",
			"internal/provider/api_error.go",
			"internal/provider/api_problem.go",
			"internal/provider/provider_test.go",
			"go.mod",
			"GNUmakefile",
			".github/workflows/tests.yml",
		}
		for _, p := range corePaths {
			t.Run(p, func(t *testing.T) {
				t.Parallel()
				files := baseFiles()
				res := runCase(t, files, []FileDiff{{
					Path:   p,
					Status: StatusModified,
					Hunks:  []DiffHunk{{NewStart: 1, NewCount: 1}},
				}}, 0.50)
				assertResult(t, res, ModeFull, "^TestAcc", 10, []string{}, []string{})
			})
		}
	})

	t.Run("17_deleted_files", func(t *testing.T) {
		t.Parallel()
		t.Run("deleted_internal_test", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/alert_internal_test.go",
				Status: StatusDeleted,
			}}, 0.50)
			assertResult(t, res, ModeNone, "", 0, []string{}, []string{})
		})

		t.Run("deleted_optional_interface_method_file", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			delete(files, "internal/provider/alert_plan_modifiers.go")
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/alert_plan_modifiers.go",
				Status: StatusDeleted,
				Hunks: []DiffHunk{{
					OldStart:     1,
					OldCount:     3,
					NewStart:     0,
					NewCount:     0,
					RemovedLines: []string{"package provider", "", "func (r *alertResource) ModifyPlan() {}"},
				}},
			}}, 0.50)
			assertResult(t, res, ModeSubset, "^(TestAccAlert|TestAccAlertDataSource)(_|$)", 3, []string{"TestAccAlert", "TestAccAlertDataSource"}, []string{})
		})

		t.Run("deleted_removed_entity_and_tests", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			// Remove NewRoleResource from registry and delete role_resource.go + role_resource_test.go.
			files["internal/provider/provider_registry.go"] = strings.Replace(
				files["internal/provider/provider_registry.go"],
				"\t\tNewRoleResource,\n",
				"",
				1,
			)
			delete(files, "internal/provider/role_resource.go")
			delete(files, "internal/provider/role_resource_test.go")

			regLine := lineContaining(t, files["internal/provider/provider_registry.go"], `NewLabelResource,`)
			res := runCase(t, files, []FileDiff{
				{
					Path:   "internal/provider/provider_registry.go",
					Status: StatusModified,
					Hunks: []DiffHunk{{
						NewStart:     regLine,
						NewCount:     0,
						RemovedLines: []string{"\t\tNewRoleResource,"},
					}},
				},
				{
					Path:   "internal/provider/role_resource.go",
					Status: StatusDeleted,
					Hunks: []DiffHunk{{
						RemovedLines: []string{"package provider", "func NewRoleResource() any { return nil }"},
					}},
				},
				{
					Path:   "internal/provider/role_resource_test.go",
					Status: StatusDeleted,
					Hunks: []DiffHunk{{
						RemovedLines: []string{"func TestAccRole_Basic(t *testing.T) {}"},
					}},
				},
			}, 0.50)
			assertResult(t, res, ModeNone, "", 0, []string{}, []string{})
		})

		t.Run("deleted_core_file", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/timeouts.go",
				Status: StatusDeleted,
			}}, 0.50)
			assertResult(t, res, ModeFull, "^TestAcc", 10, nil, []string{})
		})
	})

	t.Run("18_shared_acceptance_helpers_and_export_test", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		lineExport := lineContaining(t, files["internal/provider/export_test.go"], `func AlertExportHelper()`)
		resExport := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/export_test.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: lineExport, NewCount: 1}},
		}}, 0.50)
		assertResult(t, resExport, ModeSubset, "^TestAccAlert(_|$)", 2, []string{"TestAccAlert"}, []string{})

		lineAcc := lineContaining(t, files["internal/provider/acc_helpers_test.go"], `func sharedAccHelperForRole()`)
		resAcc := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/acc_helpers_test.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: lineAcc, NewCount: 1}},
		}}, 0.50)
		assertResult(t, resAcc, ModeSubset, "^TestAccRole(_|$)", 2, []string{"TestAccRole"}, []string{})

		lineOnb := lineContaining(t, files["internal/provider/onboarding_acc_test.go"], `func testAccOnboardingPreCheck()`)
		resOnb := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/onboarding_acc_test.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: lineOnb, NewCount: 1}},
		}}, 0.50)
		assertResult(t, resOnb, ModeNone, "", 0, []string{}, []string{"aws", "gcp"})
	})

	t.Run("19_iota_const_block_edit", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		line := lineContaining(t, files["internal/provider/shared_helpers.go"], `StatusSecond`)
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/shared_helpers.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, 0.50)

		// Modifying StatusSecond in the iota block seeds StatusFirst too -> sharedHelperForThree -> 3 entities (+ Alert companion DS).
		assertResult(t, res, ModeSubset, "^(TestAccAlert|TestAccAlertDataSource|TestAccBudget|TestAccLabel)(_|$)", 5, []string{"TestAccAlert", "TestAccAlertDataSource", "TestAccBudget", "TestAccLabel"}, []string{})
	})

	t.Run("20_unparseable_or_ambiguous_diff", func(t *testing.T) {
		t.Parallel()
		if _, err := parseUnifiedDiff("diff --git a/foo.go b/foo.go\n@@ malformed @@\n"); err == nil {
			t.Fatal("expected parseUnifiedDiff error for malformed hunk header, got nil")
		}

		// Modified line outside any mapped declaration in a tracked non-core Go file escalates to full + all onboarding clouds.
		files := baseFiles()
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/label_resource.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: 1, NewCount: 1}},
		}}, 0.50)
		assertResult(t, res, ModeFull, "^TestAcc", 10, []string{}, []string{"aws", "azure", "gcp"})
	})

	t.Run("21_init_functions", func(t *testing.T) {
		t.Parallel()
		t.Run("modified_init_func", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/shared_helpers.go"] += "\nfunc init() {\n\t_ = 1\n}\n"
			line := lineContaining(t, files["internal/provider/shared_helpers.go"], `_ = 1`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/shared_helpers.go",
				Status: StatusModified,
				Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
			}}, 0.50)
			assertResult(t, res, ModeFull, "^TestAcc", 10, []string{}, []string{"aws", "azure", "gcp"})
		})

		t.Run("helper_called_only_by_init", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/shared_helpers.go"] += "\nfunc initOnlyHelper() string { return \"x\" }\n\nfunc init() {\n\t_ = initOnlyHelper()\n}\n"
			line := lineContaining(t, files["internal/provider/shared_helpers.go"], `func initOnlyHelper()`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/shared_helpers.go",
				Status: StatusModified,
				Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
			}}, 0.50)
			assertResult(t, res, ModeFull, "^TestAcc", 10, []string{}, []string{"aws", "azure", "gcp"})
		})

		t.Run("added_file_with_init", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/new_init.go"] = "package provider\n\nfunc init() {}\n"
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/new_init.go",
				Status: StatusAdded,
			}}, 0.50)
			assertResult(t, res, ModeFull, "^TestAcc", 10, []string{}, []string{"aws", "azure", "gcp"})
		})
	})

	t.Run("22_registry_removed_entities_surviving_tests", func(t *testing.T) {
		t.Parallel()
		t.Run("pure_deletion_main_entity_with_surviving_tests", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/provider_registry.go"] = strings.Replace(
				files["internal/provider/provider_registry.go"],
				"\t\tNewAlertResource,\n",
				"",
				1,
			)
			anchorLine := lineContaining(t, files["internal/provider/provider_registry.go"], `NewBudgetResource,`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/provider_registry.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     anchorLine,
					NewCount:     0,
					RemovedLines: []string{"\t\tNewAlertResource,"},
				}},
			}}, 0.50)
			assertResult(t, res, ModeSubset, "^(TestAccAlert|TestAccAlertDataSource)(_|$)", 3, []string{"TestAccAlert", "TestAccAlertDataSource"}, []string{})
		})

		t.Run("replacement_main_entity_with_surviving_tests", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/provider_registry.go"] = strings.Replace(
				files["internal/provider/provider_registry.go"],
				"\t\tNewAlertResource,\n",
				"\t\tNewLabelResource,\n",
				1,
			)
			line := lineContaining(t, files["internal/provider/provider_registry.go"], `NewLabelResource,`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/provider_registry.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     line,
					NewCount:     1,
					AddedLines:   []string{"\t\tNewLabelResource,"},
					RemovedLines: []string{"\t\tNewAlertResource,"},
				}},
			}}, 0.50)
			assertResult(t, res, ModeSubset, "^(TestAccAlert|TestAccAlertDataSource|TestAccLabel)(_|$)", 4, []string{"TestAccAlert", "TestAccAlertDataSource", "TestAccLabel"}, []string{})
		})

		t.Run("pure_deletion_onboarding_entity_with_surviving_tests", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/provider_registry.go"] = strings.Replace(
				files["internal/provider/provider_registry.go"],
				"\t\tNewBillingV2AwsAccountResource,\n",
				"",
				1,
			)
			anchorLine := lineContaining(t, files["internal/provider/provider_registry.go"], `NewBillingV2GcpAccountResource,`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/provider_registry.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     anchorLine,
					NewCount:     0,
					RemovedLines: []string{"\t\tNewBillingV2AwsAccountResource,"},
				}},
			}}, 0.50)
			assertResult(t, res, ModeNone, "", 0, []string{}, []string{"aws"})
		})
	})

	t.Run("23_replacement_hunk_removed_headers", func(t *testing.T) {
		t.Parallel()
		t.Run("replacement_hunk_removes_receiver_method", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/alert_plan_modifiers.go"] = "package provider\n\nfunc unusedReplacement() {}\n"
			line := lineContaining(t, files["internal/provider/alert_plan_modifiers.go"], `func unusedReplacement()`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/alert_plan_modifiers.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     line,
					NewCount:     1,
					AddedLines:   []string{"func unusedReplacement() {}"},
					RemovedLines: []string{"func (r *alertResource) ModifyPlan() {}"},
				}},
			}}, 0.50)
			assertResult(t, res, ModeSubset, "^(TestAccAlert|TestAccAlertDataSource)(_|$)", 3, []string{"TestAccAlert", "TestAccAlertDataSource"}, []string{})
		})

		t.Run("replacement_hunk_removes_init", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/alert_plan_modifiers.go"] = "package provider\n\nfunc unusedReplacement() {}\n"
			line := lineContaining(t, files["internal/provider/alert_plan_modifiers.go"], `func unusedReplacement()`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/alert_plan_modifiers.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     line,
					NewCount:     1,
					AddedLines:   []string{"func unusedReplacement() {}"},
					RemovedLines: []string{"func init() {}"},
				}},
			}}, 0.50)
			assertResult(t, res, ModeFull, "^TestAcc", 10, []string{}, []string{"aws", "azure", "gcp"})
		})
	})

	t.Run("24_removed_blank_imports", func(t *testing.T) {
		t.Parallel()
		t.Run("pure_deletion_blank_import_in_block", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/label_resource.go"] = `package provider

import (
	"strings"
)

type labelResource struct{}

func NewLabelResource() any { return &labelResource{} }
func (r *labelResource) Create() { _ = strings.TrimSpace("x"); _ = sharedHelperForThree() }
`
			line := lineContaining(t, files["internal/provider/label_resource.go"], `"strings"`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/label_resource.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     line,
					NewCount:     0,
					RemovedLines: []string{"\t_ \"net/http/pprof\""},
				}},
			}}, 0.50)
			assertResult(t, res, ModeFull, "^TestAcc", 10, []string{}, []string{"aws", "azure", "gcp"})
		})

		t.Run("delete_standalone_blank_import", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			line := lineContaining(t, files["internal/provider/label_resource.go"], `type labelResource struct{}`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/label_resource.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     line,
					NewCount:     0,
					RemovedLines: []string{`import _ "net/http/pprof"`},
				}},
			}}, 0.50)
			assertResult(t, res, ModeFull, "^TestAcc", 10, []string{}, []string{"aws", "azure", "gcp"})
		})

		t.Run("replace_blank_import_with_normal_import", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/label_resource.go"] = `package provider

import (
	"fmt"
)

type labelResource struct{}

func NewLabelResource() any { return &labelResource{} }
func (r *labelResource) Create() { _ = fmt.Sprint(1); _ = sharedHelperForThree() }
`
			line := lineContaining(t, files["internal/provider/label_resource.go"], `"fmt"`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/label_resource.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     line,
					NewCount:     1,
					AddedLines:   []string{"\t\"fmt\""},
					RemovedLines: []string{"\t_ \"net/http/pprof\""},
				}},
			}}, 0.50)
			assertResult(t, res, ModeFull, "^TestAcc", 10, []string{}, []string{"aws", "azure", "gcp"})
		})
	})

	t.Run("25_external_import_substitution", func(t *testing.T) {
		t.Parallel()
		t.Run("single_hunk_external_substitution", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/label_resource.go"] = `package provider

import (
	json "github.com/example/fastjson"
)

type labelResource struct{}

func NewLabelResource() any { return &labelResource{} }
func (r *labelResource) Create() { _, _ = json.Marshal(1); _ = sharedHelperForThree() }
`
			line := lineContaining(t, files["internal/provider/label_resource.go"], `fastjson`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/label_resource.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     line,
					NewCount:     1,
					AddedLines:   []string{"\tjson \"github.com/example/fastjson\""},
					RemovedLines: []string{"\t\"encoding/json\""},
				}},
			}}, 0.50)
			assertResult(t, res, ModeSubset, "^TestAccLabel(_|$)", 1, []string{"TestAccLabel"}, []string{})
		})

		t.Run("split_hunks_external_substitution", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/label_resource.go"] = `package provider

import (
	"fmt"
	json "github.com/z/fastjson"
)

type labelResource struct{}

func NewLabelResource() any { return &labelResource{} }
func (r *labelResource) Create() { _ = fmt.Sprint(1); _, _ = json.Marshal(1); _ = sharedHelperForThree() }
`
			fmtLine := lineContaining(t, files["internal/provider/label_resource.go"], `"fmt"`)
			jsonLine := lineContaining(t, files["internal/provider/label_resource.go"], `fastjson`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/label_resource.go",
				Status: StatusModified,
				Hunks: []DiffHunk{
					{
						NewStart:     fmtLine,
						NewCount:     0,
						RemovedLines: []string{"\t\"encoding/json\""},
					},
					{
						NewStart:   jsonLine,
						NewCount:   1,
						AddedLines: []string{"\tjson \"github.com/z/fastjson\""},
					},
				},
			}}, 0.50)
			assertResult(t, res, ModeSubset, "^TestAccLabel(_|$)", 1, []string{"TestAccLabel"}, []string{})
		})

		t.Run("pure_import_reordering_remains_none", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/shared_helpers.go"] = `package provider

import (
	"fmt"
	"strings"
)

const (
	StatusFirst = iota
	StatusSecond
)

func sharedHelperForThree() string {
	if StatusFirst == 0 {
		return "ok"
	}
	return "no"
}

func unusedHelper() string {
	return fmt.Sprint(strings.TrimSpace("unused"))
}
`
			fmtLine := lineContaining(t, files["internal/provider/shared_helpers.go"], `"fmt"`)
			stringsLine := lineContaining(t, files["internal/provider/shared_helpers.go"], `"strings"`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/shared_helpers.go",
				Status: StatusModified,
				Hunks: []DiffHunk{
					{
						NewStart:   fmtLine,
						NewCount:   1,
						AddedLines: []string{"\t\"fmt\""},
					},
					{
						NewStart:     stringsLine + 1,
						NewCount:     0,
						RemovedLines: []string{"\t\"fmt\""},
					},
				},
			}}, 0.50)
			assertResult(t, res, ModeNone, "", 0, []string{}, []string{})
		})

		t.Run("add_unused_helper_with_new_import_remains_none", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/shared_helpers.go"] = `package provider

import (
	"strings"
)

const (
	StatusFirst = iota
	StatusSecond
)

func sharedHelperForThree() string {
	if StatusFirst == 0 {
		return "ok"
	}
	return "no"
}

func unusedHelper() string {
	return "unused"
}

func unusedWithStrings() string {
	return strings.TrimSpace("x")
}
`
			impLine := lineContaining(t, files["internal/provider/shared_helpers.go"], `"strings"`)
			fnLine := lineContaining(t, files["internal/provider/shared_helpers.go"], `func unusedWithStrings()`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/shared_helpers.go",
				Status: StatusModified,
				Hunks: []DiffHunk{
					{
						NewStart:   impLine,
						NewCount:   1,
						AddedLines: []string{"\t\"strings\""},
					},
					{
						NewStart:   fnLine,
						NewCount:   3,
						AddedLines: []string{"func unusedWithStrings() string {", "\treturn strings.TrimSpace(\"x\")", "}"},
					},
				},
			}}, 0.50)
			assertResult(t, res, ModeNone, "", 0, []string{}, []string{})
		})
	})

	t.Run("26_plain_unified_diff_and_unrecognized_input", func(t *testing.T) {
		t.Parallel()
		plainDiff := "--- a/internal/provider/label_resource.go\n+++ b/internal/provider/label_resource.go\n@@ -3,1 +3,1 @@\n-type labelResource struct{}\n+type labelResource struct{ x int }\n"
		parsed, err := parseUnifiedDiff(plainDiff)
		if err != nil {
			t.Fatalf("parseUnifiedDiff plain failed: %v", err)
		}
		if len(parsed) != 1 || parsed[0].Path != "internal/provider/label_resource.go" || len(parsed[0].Hunks) != 1 {
			t.Fatalf("unexpected parsed plain diff: %+v", parsed)
		}

		if _, err := parseUnifiedDiff("not a valid diff\njust random text\n"); err == nil {
			t.Fatal("expected parseUnifiedDiff error for unrecognized non-empty text, got nil")
		}
	})

	t.Run("27_inherited_const_dependencies", func(t *testing.T) {
		t.Parallel()
		t.Run("non_iota_inherited_const", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/shared_helpers.go"] += `
const sharedConstBase = 42

const (
	firstConst  = sharedConstBase
	secondConst
)
`
			files["internal/provider/label_resource.go"] = `package provider

type labelResource struct{}

func NewLabelResource() any { return &labelResource{} }

func (r *labelResource) Create() {
	_ = sharedHelperForThree()
	_ = secondConst
}
`
			line := lineContaining(t, files["internal/provider/shared_helpers.go"], `sharedConstBase = 42`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/shared_helpers.go",
				Status: StatusModified,
				Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
			}}, 0.50)
			assertResult(t, res, ModeSubset, "^TestAccLabel(_|$)", 1, []string{"TestAccLabel"}, []string{})
		})

		t.Run("iota_inherited_const_expression", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/shared_helpers.go"] += `
const sharedIotaBase = 10

const (
	iotaA = sharedIotaBase + iota
	iotaB
)
`
			files["internal/provider/label_resource.go"] = `package provider

type labelResource struct{}

func NewLabelResource() any { return &labelResource{} }

func (r *labelResource) Create() {
	_ = sharedHelperForThree()
	_ = iotaB
}
`
			line := lineContaining(t, files["internal/provider/shared_helpers.go"], `sharedIotaBase = 10`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/shared_helpers.go",
				Status: StatusModified,
				Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
			}}, 0.50)
			assertResult(t, res, ModeSubset, "^TestAccLabel(_|$)", 1, []string{"TestAccLabel"}, []string{})
		})
	})

	t.Run("28_executable_package_var_initializers", func(t *testing.T) {
		t.Parallel()
		t.Run("blank_var_initializer_reaches_init", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/shared_helpers.go"] += `
func registerGlobal() int { return 1 }

var _ = registerGlobal()
`
			line := lineContaining(t, files["internal/provider/shared_helpers.go"], `func registerGlobal()`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/shared_helpers.go",
				Status: StatusModified,
				Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
			}}, 0.50)
			assertResult(t, res, ModeFull, "^TestAcc", 10, []string{}, []string{"aws", "azure", "gcp"})
		})

		t.Run("unreferenced_named_var_initializer", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/shared_helpers.go"] += `
func registerUnread() int { return 1 }

var UnreadInit = registerUnread()
`
			line := lineContaining(t, files["internal/provider/shared_helpers.go"], `func registerUnread()`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/shared_helpers.go",
				Status: StatusModified,
				Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
			}}, 0.50)
			assertResult(t, res, ModeFull, "^TestAcc", 10, []string{}, []string{"aws", "azure", "gcp"})
		})

		t.Run("referenced_named_var_traces_only_callers", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/shared_helpers.go"] += `
func buildLabelTag() string { return "tag" }

var labelTag = buildLabelTag()
`
			files["internal/provider/label_resource.go"] = `package provider

type labelResource struct{}

func NewLabelResource() any { return &labelResource{} }
func (r *labelResource) Create() { _ = labelTag; _ = sharedHelperForThree() }
`
			line := lineContaining(t, files["internal/provider/shared_helpers.go"], `func buildLabelTag()`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/shared_helpers.go",
				Status: StatusModified,
				Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
			}}, 0.50)
			assertResult(t, res, ModeSubset, "^TestAccLabel(_|$)", 1, []string{"TestAccLabel"}, []string{})
		})

		t.Run("type_conversion_blank_var_not_treated_as_init", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/label_resource.go"] = `package provider

type labelResource struct{}

var _ any = (*labelResource)(nil)

func NewLabelResource() any { return &labelResource{} }
func (r *labelResource) Create() { _ = sharedHelperForThree() }
`
			line := lineContaining(t, files["internal/provider/label_resource.go"], `var _ any`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/label_resource.go",
				Status: StatusModified,
				Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
			}}, 0.50)
			assertResult(t, res, ModeSubset, "^TestAccLabel(_|$)", 1, []string{"TestAccLabel"}, []string{})
		})
	})

	t.Run("29_acceptance_test_in_package_provider", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		files["internal/provider/label_extra_test.go"] = `package provider

import "testing"

func TestAccLabel_InProviderPkg(t *testing.T) {}
`
		line := lineContaining(t, files["internal/provider/label_extra_test.go"], `func TestAccLabel_InProviderPkg`)
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/label_extra_test.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, 0.50)
		// Total main tests is 11 now (10 + 1 in package provider), and Label has 2 tests.
		assertResult(t, res, ModeSubset, "^TestAccLabel(_|$)", 2, []string{"TestAccLabel"}, []string{})
	})

	t.Run("30_struct_field_names_not_indexed_as_refs", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		files["internal/provider/models/models_gen.go"] = strings.Replace(
			files["internal/provider/models/models_gen.go"],
			"type AlertModel struct {\n\tName string\n}",
			"type Value struct {\n\tRaw string\n}\n\ntype AlertModel struct {\n\tName  string\n\tValue float64\n}",
			1,
		)
		line := lineContaining(t, files["internal/provider/models/models_gen.go"], `Raw string`)
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/models/models_gen.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, 0.50)
		assertResult(t, res, ModeNone, "", 0, []string{}, []string{})
	})

	t.Run("31_whitespace_and_raw_string_classification", func(t *testing.T) {
		t.Parallel()
		t.Run("whitespace_reindent_ignored", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			line := lineContaining(t, files["internal/provider/shared_helpers.go"], `return "ok"`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/shared_helpers.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     line,
					NewCount:     1,
					AddedLines:   []string{"\t\t\treturn \"ok\""},
					RemovedLines: []string{"\t\treturn \"ok\""},
				}},
			}}, 0.50)
			assertResult(t, res, ModeNone, "", 0, []string{}, []string{})
		})

		t.Run("whitespace_inside_raw_string_not_ignored", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/label_resource.go"] = `package provider

type labelResource struct{}

const rawCfg = ` + "`" + `
line1
  line2
` + "`" + `

func NewLabelResource() any { _ = rawCfg; return &labelResource{} }
func (r *labelResource) Create() { _ = sharedHelperForThree() }
`
			line := lineContaining(t, files["internal/provider/label_resource.go"], `  line2`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/label_resource.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     line,
					NewCount:     1,
					AddedLines:   []string{"  line2"},
					RemovedLines: []string{"line2"},
				}},
			}}, 0.50)
			assertResult(t, res, ModeSubset, "^TestAccLabel(_|$)", 1, []string{"TestAccLabel"}, []string{})
		})

		t.Run("pure_deletion_inside_raw_string_in_provider_and_gen_pkg", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/label_resource.go"] = `package provider

type labelResource struct{}

const rawDoc = ` + "`" + `
first line
last line
` + "`" + `

func NewLabelResource() any { _ = rawDoc; return &labelResource{} }
func (r *labelResource) Create() { _ = sharedHelperForThree() }
`
			firstLine := lineContaining(t, files["internal/provider/label_resource.go"], `first line`)
			resProv := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/label_resource.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     firstLine,
					NewCount:     0,
					RemovedLines: []string{"// comment-looking text inside raw string"},
				}},
			}}, 0.50)
			assertResult(t, resProv, ModeSubset, "^TestAccLabel(_|$)", 1, []string{"TestAccLabel"}, []string{})

			files["internal/provider/resource_alert/alert_resource_gen.go"] = `package resource_alert

const SchemaDesc = ` + "`" + `
first line
last line
` + "`" + `
type AlertResourceModel struct{}
`
			genFirstLine := lineContaining(t, files["internal/provider/resource_alert/alert_resource_gen.go"], `first line`)
			resGen := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/resource_alert/alert_resource_gen.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     genFirstLine,
					NewCount:     0,
					RemovedLines: []string{"// deleted raw string line"},
				}},
			}}, 0.50)
			assertResult(t, resGen, ModeSubset, "^(TestAccAlert|TestAccAlertDataSource)(_|$)", 3, []string{"TestAccAlert", "TestAccAlertDataSource"}, []string{})
		})
	})

	t.Run("32_models_endpoint_signature_replacement_not_core", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		lineV1 := lineContaining(t, files["internal/provider/models/models_gen.go"], `func (c *ClientWithResponses) GetBudgetWithResponse`)
		resV1 := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/models/models_gen.go",
			Status: StatusModified,
			Hunks: []DiffHunk{{
				NewStart:     lineV1,
				NewCount:     1,
				AddedLines:   []string{"func (c *ClientWithResponses) GetBudgetWithResponse(id string) (*GetBudgetResp, error) {"},
				RemovedLines: []string{"func (c *ClientWithResponses) GetBudgetWithResponse(old string) (*GetBudgetResp, error) {"},
			}},
		}}, 0.50)
		assertResult(t, resV1, ModeSubset, "^TestAccBudget(_|$)", 1, []string{"TestAccBudget"}, []string{})

		lineV2 := lineContaining(t, files["internal/provider/models/v2/models_gen.go"], `func (c *ClientWithResponses) GetAwsBillingAccountWithResponse`)
		resV2 := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/models/v2/models_gen.go",
			Status: StatusModified,
			Hunks: []DiffHunk{{
				NewStart:     lineV2,
				NewCount:     1,
				AddedLines:   []string{"func (c *ClientWithResponses) GetAwsBillingAccountWithResponse(id string) (*GetAwsBillingAccountResp, error) {"},
				RemovedLines: []string{"func (c *ClientWithResponses) GetAwsBillingAccountWithResponse(old string) (*GetAwsBillingAccountResp, error) {"},
			}},
		}}, 0.50)
		assertResult(t, resV2, ModeNone, "", 0, []string{}, []string{"aws"})

		lineApply := lineContaining(t, files["internal/provider/models/models_gen.go"], `func (c *Client) applyEditors()`)
		resCore := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/models/models_gen.go",
			Status: StatusModified,
			Hunks: []DiffHunk{{
				NewStart:     lineApply,
				NewCount:     1,
				AddedLines:   []string{"func (c *Client) applyEditors() {}"},
				RemovedLines: []string{"func (c *Client) applyEditors(old int) {}"},
			}},
		}}, 0.50)
		assertResult(t, resCore, ModeFull, "^TestAcc", 10, []string{}, []string{})
	})

	t.Run("33_deleted_client_interface_method_signature", func(t *testing.T) {
		t.Parallel()
		t.Run("delete_first_interface_method", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/models/models_gen.go"] = strings.Replace(
				files["internal/provider/models/models_gen.go"],
				"\tGetAlertWithResponse(id string) (*GetAlertResp, error)\n",
				"",
				1,
			)
			ifaceLine := lineContaining(t, files["internal/provider/models/models_gen.go"], `type ClientWithResponsesInterface interface`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/models/models_gen.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     ifaceLine,
					NewCount:     0,
					RemovedLines: []string{"\tGetAlertWithResponse(id string) (*GetAlertResp, error)"},
				}},
			}}, 0.50)
			assertResult(t, res, ModeSubset, "^(TestAccAlert|TestAccAlertDataSource)(_|$)", 3, []string{"TestAccAlert", "TestAccAlertDataSource"}, []string{})
		})

		t.Run("delete_later_interface_method_does_not_hit_previous", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/models/models_gen.go"] = strings.Replace(
				files["internal/provider/models/models_gen.go"],
				"\tGetBudgetWithResponse(id string) (*GetBudgetResp, error)\n",
				"",
				1,
			)
			prevLine := lineContaining(t, files["internal/provider/models/models_gen.go"], `GetAlertWithResponse(id string)`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/models/models_gen.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     prevLine,
					NewCount:     0,
					RemovedLines: []string{"\tGetBudgetWithResponse(id string) (*GetBudgetResp, error)"},
				}},
			}}, 0.50)
			assertResult(t, res, ModeSubset, "^TestAccBudget(_|$)", 1, []string{"TestAccBudget"}, []string{})
		})
	})

	t.Run("34_unmapped_pure_deletions_and_build_directives", func(t *testing.T) {
		t.Parallel()
		t.Run("delete_go_build_directive_in_provider", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/label_resource.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     1,
					NewCount:     0,
					RemovedLines: []string{"//go:build linux", ""},
				}},
			}}, 0.50)
			assertResult(t, res, ModeFull, "^TestAcc", 10, []string{}, []string{"aws", "azure", "gcp"})
		})

		t.Run("delete_go_build_directive_in_models", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/models/models_gen.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     1,
					NewCount:     0,
					RemovedLines: []string{"//go:build linux", ""},
				}},
			}}, 0.50)
			assertResult(t, res, ModeFull, "^TestAcc", 10, []string{}, []string{})
		})

		t.Run("delete_dead_unused_helper_remains_none", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/shared_helpers.go"] = strings.Replace(
				files["internal/provider/shared_helpers.go"],
				"func unusedHelper() string {\n\treturn \"unused\"\n}\n",
				"",
				1,
			)
			line := lineContaining(t, files["internal/provider/shared_helpers.go"], `return "no"`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/shared_helpers.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:     line + 2,
					NewCount:     0,
					RemovedLines: []string{"func unusedHelper() string {", "\treturn \"unused\"", "}"},
				}},
			}}, 0.50)
			assertResult(t, res, ModeNone, "", 0, []string{}, []string{})
		})
	})

	t.Run("35_non_core_fallbacks_select_all_onboarding_clouds", func(t *testing.T) {
		t.Parallel()
		t.Run("unmapped_hunk_in_onboarding_file", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			files["internal/provider/billing_v2_aws_account_resource_test.go"] = "//go:build ignore\n\n" +
				files["internal/provider/billing_v2_aws_account_resource_test.go"]
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/billing_v2_aws_account_resource_test.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart:   1,
					NewCount:   1,
					AddedLines: []string{"//go:build ignore"},
				}},
			}}, 0.50)
			assertResult(t, res, ModeFull, "^TestAcc", 10, []string{}, []string{"aws", "azure", "gcp"})
		})

		t.Run("structural_edit_in_provider_registry", func(t *testing.T) {
			t.Parallel()
			files := baseFiles()
			line := lineContaining(t, files["internal/provider/provider_registry.go"], `func (p *doitProvider) Resources`)
			res := runCase(t, files, []FileDiff{{
				Path:   "internal/provider/provider_registry.go",
				Status: StatusModified,
				Hunks: []DiffHunk{{
					NewStart: line,
					NewCount: 1,
				}},
			}}, 0.50)
			assertResult(t, res, ModeFull, "^TestAcc", 10, []string{}, []string{"aws", "azure", "gcp"})
		})
	})
}

func TestDiffErrorFallback(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	for rel, content := range map[string]string{
		"go.mod": "module github.com/doitintl/terraform-provider-doit\n\ngo 1.27.4\n",
		"internal/provider/provider_registry.go": `package provider

import "context"

func (p *doitProvider) Resources(_ context.Context) []func() any {
	return []func() any{NewAlertResource}
}
`,
		"internal/provider/alert_resource.go": `package provider

func NewAlertResource() any { return nil }
`,
		"internal/provider/alert_resource_test.go": `package provider_test

import "testing"

func TestAccAlert_Basic(t *testing.T) {}
`,
	} {
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", abs, err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", abs, err)
		}
	}

	binPath := filepath.Join(t.TempDir(), "select-acc-tests")
	buildCmd := exec.CommandContext(t.Context(), "go", "build", "-o", binPath, ".")
	out, err := buildCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(out))
	}

	// #nosec G204 -- invoking test-built binary inside temp directory.
	runCmd := exec.CommandContext(t.Context(), binPath, "-repo", dir, "-diff-file", filepath.Join(dir, "missing.diff"), "-format", "json")
	jsonOut, err := runCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("selector failed: %v\n%s", err, string(jsonOut))
	}

	var res SelectionResult
	if err := json.Unmarshal(jsonOut, &res); err != nil {
		t.Fatalf("json.Unmarshal(%q): %v", string(jsonOut), err)
	}
	assertResult(t, &res, ModeFull, "^TestAcc", 1, []string{}, []string{"aws", "azure", "gcp"})
}

// Add DataHub operations on either side of unchanged billing operations.
// With many identical method bodies, Myers can pair the old bodies with new
// ones and report changes to billing. Exercise both ways we obtain the diff.
func testDatahubGeneratedClientDiff(t *testing.T, files map[string]string) {
	t.Helper()
	methods := func(prefix string) string {
		var b strings.Builder
		for i := range 120 {
			fmt.Fprintf(&b, `func (c *ClientWithResponses) %s%dWithResponse(id string) (string, error) {
	return id, nil
}

`, prefix, i)
		}
		return b.String()
	}
	const gcp = "internal/provider/billing_v2_gcp_account_resource.go"
	const datahub = "internal/provider/datahub_warehouse_integration_resource.go"
	files[gcp] = strings.Replace(files[gcp], "GetGcpBillingAccountWithResponse", "GetGcpBillingAccount60WithResponse", 1)
	files[datahub] = strings.Replace(files[datahub], "GetDatahubWarehouseIntegrationWithResponse", "GetDatahubWarehouseIntegration60WithResponse", 1)
	common := files[modelsV2RelPath] + "\n"
	billing := methods("GetGcpBillingAccount")
	files[modelsV2RelPath] = common + billing
	dir := writeTestRepoFiles(t, files)
	git := func(args ...string) {
		t.Helper()
		if _, err := runGit(dir, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	git("init", "-b", "main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.com")
	git("config", "commit.gpgsign", "false")
	git("config", "core.hooksPath", "/dev/null")
	git("config", "diff.algorithm", "myers")
	git("add", ".")
	git("commit", "-m", "base")
	git("checkout", "-b", "datahub")

	updated := common + methods("GetDatahubWarehouseIntegration") + billing + methods("UpdateDatahubWarehouseIntegration")
	if err := os.WriteFile(filepath.Join(dir, modelsV2RelPath), []byte(updated), 0o600); err != nil {
		t.Fatal(err)
	}
	g, err := buildRepoGraph(dir)
	if err != nil {
		t.Fatal(err)
	}
	check := func(t *testing.T, head string) {
		t.Helper()
		diffs, err := loadGitDiff(dir, "main", head, false)
		if err != nil {
			t.Fatal(err)
		}
		res := selectAcceptanceTests(g, diffs, SelectOptions{Threshold: 0.50})
		assertResult(t, res, ModeSubset, "^TestAccDatahubWarehouseIntegration(_|$)", 1, []string{"TestAccDatahubWarehouseIntegration"}, []string{})
	}
	t.Run("worktree", func(t *testing.T) { check(t, "") })
	git("commit", "-am", "add DataHub methods")
	t.Run("explicit_head", func(t *testing.T) { check(t, "HEAD") })
}

func TestGitIntegrationAndOutputFormats(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile := func(rel, content string) {
		t.Helper()
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", abs, err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", abs, err)
		}
	}
	gitExec := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	gitExec("init", "-b", "main")
	gitExec("config", "user.name", "Test")
	gitExec("config", "user.email", "test@example.com")
	gitExec("config", "commit.gpgsign", "false")
	gitExec("config", "core.hooksPath", "/dev/null")
	gitExec("config", "color.ui", "always")
	gitExec("config", "diff.noprefix", "true")

	writeFile("go.mod", "module github.com/doitintl/terraform-provider-doit\n\ngo 1.27.4\n")
	writeFile("internal/provider/provider_registry.go", `package provider

import "context"

func (p *doitProvider) Resources(_ context.Context) []func() any {
	return []func() any{
		NewAlertResource,
		NewBudgetResource,
		NewLabelResource,
	}
}
`)
	writeFile("internal/provider/alert_resource.go", `package provider

type alertResource struct{}

func NewAlertResource() any { return &alertResource{} }
func (r *alertResource) Create() {}
`)
	writeFile("internal/provider/budget_resource.go", `package provider

type budgetResource struct{}

func NewBudgetResource() any { return &budgetResource{} }
`)
	writeFile("internal/provider/label_resource.go", `package provider

type labelResource struct{}

func NewLabelResource() any { return &labelResource{} }
`)
	writeFile("internal/provider/alert_resource_test.go", `package provider_test

import "testing"

func TestAccAlert_Basic(t *testing.T) {}
`)
	writeFile("internal/provider/budget_resource_test.go", `package provider_test

import "testing"

func TestAccBudget_Basic(t *testing.T) {}
`)
	writeFile("internal/provider/label_resource_test.go", `package provider_test

import "testing"

func TestAccLabel_Basic(t *testing.T) {}
`)
	gitExec("add", ".")
	gitExec("commit", "-m", "initial")

	// Branch and add an uncommitted modification + untracked file.
	gitExec("checkout", "-b", "feat/test")
	writeFile("internal/provider/alert_resource.go", `package provider

type alertResource struct{}

func NewAlertResource() any { return &alertResource{} }
func (r *alertResource) Create() { _ = 1 }
`)
	writeFile("internal/provider/alert_internal_test.go", `package provider

import "testing"

func TestAlertHelper(t *testing.T) {}
`)

	g, err := buildRepoGraph(dir)
	if err != nil {
		t.Fatalf("buildRepoGraph: %v", err)
	}
	diffs, err := loadGitDiff(dir, "main", "", false)
	if err != nil {
		t.Fatalf("loadGitDiff: %v", err)
	}
	res := selectAcceptanceTests(g, diffs, SelectOptions{Threshold: 0.50})
	assertResult(t, res, ModeSubset, "^TestAccAlert(_|$)", 1, []string{"TestAccAlert"}, []string{})

	// Verify github-output formatting.
	outPath := filepath.Join(dir, "github_output.txt")
	f, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	if writeErr := writeOutput(f, "github-output", res); writeErr != nil {
		t.Fatalf("writeOutput: %v", writeErr)
	}
	_ = f.Close()

	// #nosec G304 -- reading test temp output file.
	gotOut, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	wantOut := "mode=subset\nregex=^TestAccAlert(_|$)\ncount=1\ntotal=3\nonboarding_clouds=[]\n" +
		"serial_regex=\nserial_count=0\nparallel_count=1\nparallel_skip=\n"
	if string(gotOut) != wantOut {
		t.Fatalf("github-output mismatch:\ngot:\n%s\nwant:\n%s", string(gotOut), wantOut)
	}

	// Verify json output marshals non-null onboarding_clouds.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	if err := enc.Encode(res); err != nil {
		t.Fatalf("json encode: %v", err)
	}
	if !strings.Contains(buf.String(), `"onboarding_clouds":[]`) {
		t.Fatalf("expected non-null empty onboarding_clouds array in json, got %s", buf.String())
	}
}

func TestHeadValidation(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile := func(rel, content string) {
		t.Helper()
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", abs, err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", abs, err)
		}
	}
	gitExec := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	gitExec("init", "-b", "main")
	gitExec("config", "user.name", "Test")
	gitExec("config", "user.email", "test@example.com")
	gitExec("config", "commit.gpgsign", "false")
	gitExec("config", "core.hooksPath", "/dev/null")

	writeFile("go.mod", "module github.com/doitintl/terraform-provider-doit\n\ngo 1.27.4\n")
	writeFile("internal/provider/provider_registry.go", `package provider

import "context"

func (p *doitProvider) Resources(_ context.Context) []func() any {
	return []func() any{NewAlertResource}
}
`)
	writeFile("internal/provider/alert_resource.go", `package provider

func NewAlertResource() any { return nil }
`)
	writeFile("internal/provider/alert_resource_test.go", `package provider_test

import "testing"

func TestAccAlert_Basic(t *testing.T) {}
`)
	gitExec("add", ".")
	gitExec("commit", "-m", "initial")

	gitExec("checkout", "-b", "feat/head-check")
	writeFile("internal/provider/alert_resource.go", `package provider

func NewAlertResource() any { return 1 }
`)
	gitExec("add", ".")
	gitExec("commit", "-m", "second")

	binPath := filepath.Join(t.TempDir(), "select-acc-tests")
	buildCmd := exec.CommandContext(t.Context(), "go", "build", "-o", binPath, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(out))
	}

	// 1. Mismatched -head (diffing main..main while checked out at feat/head-check) must fail.
	// #nosec G204 -- invoking test-built binary inside temp directory.
	mismatchCmd := exec.CommandContext(t.Context(), binPath, "-repo", dir, "-base", "main", "-head", "main")
	if out, err := mismatchCmd.CombinedOutput(); err == nil {
		t.Fatalf("expected failure when -head != checked-out HEAD, got success:\n%s", string(out))
	}

	// 2. Dirty tracked file while -head HEAD is specified must fail.
	writeFile("internal/provider/alert_resource.go", `package provider

func NewAlertResource() any { return 2 }
`)
	// #nosec G204 -- invoking test-built binary inside temp directory.
	dirtyCmd := exec.CommandContext(t.Context(), binPath, "-repo", dir, "-base", "main", "-head", "HEAD")
	if out, err := dirtyCmd.CombinedOutput(); err == nil {
		t.Fatalf("expected failure when working tree has uncommitted changes with -head HEAD, got success:\n%s", string(out))
	}
}

func writeTestRepoFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", abs, err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", abs, err)
		}
	}
	return dir
}

func TestUnaliasedModelsV2Import(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"go.mod": "module github.com/doitintl/terraform-provider-doit\n\ngo 1.27.4\n",
		"internal/provider/provider_registry.go": `package provider

import "context"

func (p *doitProvider) Resources(_ context.Context) []func() any {
	return []func() any{NewAlertResource, NewBillingV2AwsAccountResource}
}
`,
		"internal/provider/models/v2/models_gen.go": `package modelsv2

type SomeV2Model struct {
	ID string
}
type Client struct{}
type ClientInterface interface {
	GetAwsBillingAccount(id string) error
}
type ClientWithResponses struct{ ClientInterface }
type ClientWithResponsesInterface interface {
	GetAwsBillingAccountWithResponse(id string) (*SomeV2Model, error)
}
`,
		"internal/provider/alert_resource.go": `package provider

type alertResource struct{}

func NewAlertResource() any { return &alertResource{} }
`,
		"internal/provider/alert_resource_test.go": `package provider_test

import "testing"

func TestAccAlert_Basic(t *testing.T) {}
`,
		"internal/provider/billing_v2_aws_account_resource.go": `package provider

import "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"

type billingV2AwsAccountResource struct {
	client *modelsv2.ClientWithResponses
}

func NewBillingV2AwsAccountResource() any { return &billingV2AwsAccountResource{} }

func (r *billingV2AwsAccountResource) Create() {
	_ = modelsv2.SomeV2Model{}
}
`,
		"internal/provider/billing_v2_aws_account_resource_test.go": `package provider_test

import "testing"

func TestAccOnboardingAwsBillingAccount(t *testing.T) {}
`,
	}

	dir := writeTestRepoFiles(t, files)
	g, err := buildRepoGraph(dir)
	if err != nil {
		t.Fatalf("buildRepoGraph: %v", err)
	}

	line := lineContaining(t, files["internal/provider/models/v2/models_gen.go"], "ID string")
	res := selectAcceptanceTests(g, []FileDiff{{
		Path:   modelsV2RelPath,
		Status: StatusModified,
		Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
	}}, SelectOptions{Threshold: 0.50})

	assertResult(t, res, ModeNone, "", 0, []string{}, []string{"aws"})
}

func TestClientReceiverCrossFileVersionDisambiguation(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"go.mod": "module github.com/doitintl/terraform-provider-doit\n\ngo 1.27.4\n",
		"internal/provider/provider_registry.go": `package provider

import "context"

func (p *doitProvider) DataSources(_ context.Context) []func() any {
	return []func() any{NewPs4cGcpBillingAccountDataSource}
}

func (p *doitProvider) Resources(_ context.Context) []func() any {
	return []func() any{NewAlertResource, NewBudgetResource, NewLabelResource, NewRoleResource, NewBillingV2GcpAccountResource}
}
`,
		"internal/provider/models/models_gen.go": `package models

type Client struct{}
type ClientInterface interface {
	GetGcpBillingAccount(id string) error
}
type ClientWithResponses struct{ ClientInterface }
type ClientWithResponsesInterface interface {
	GetGcpBillingAccountWithResponse(id string) (*GcpResp, error)
}
type AlertModel struct{ Name string }
type GcpResp struct{ ID string }

func (c *ClientWithResponses) GetGcpBillingAccountWithResponse(id string) (*GcpResp, error) {
	_ = c.GetGcpBillingAccount(id)
	return &GcpResp{}, nil
}
`,
		"internal/provider/models/v2/models_gen.go": `package modelsv2

type Client struct{}
type ClientInterface interface {
	GetGcpBillingAccount(id string) error
}
type ClientWithResponses struct{ ClientInterface }
type ClientWithResponsesInterface interface {
	GetGcpBillingAccountWithResponse(id string) (*GcpV2Resp, error)
}
type GcpV2Resp struct{ ID string }

func (c *ClientWithResponses) GetGcpBillingAccountWithResponse(id string) (*GcpV2Resp, error) {
	_ = c.GetGcpBillingAccount(id)
	return &GcpV2Resp{}, nil
}
`,
		// File A declares the struct field as *modelsv2.ClientWithResponses.
		"internal/provider/billing_v2_gcp_account_resource.go": `package provider

import modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"

type billingV2GcpAccountResource struct {
	client *modelsv2.ClientWithResponses
}

func NewBillingV2GcpAccountResource() any { return &billingV2GcpAccountResource{} }
`,
		// File B imports ONLY v1 models for an unrelated type, while calling r.client (which is v2).
		"internal/provider/billing_v2_gcp_account_read.go": `package provider

import "github.com/doitintl/terraform-provider-doit/internal/provider/models"

func (r *billingV2GcpAccountResource) Read() {
	_ = models.AlertModel{}
	_, _ = r.client.GetGcpBillingAccountWithResponse("1")
}
`,
		"internal/provider/ps4c_gcp_billing_account_data_source.go": `package provider

import "github.com/doitintl/terraform-provider-doit/internal/provider/models"

type ps4cGcpBillingAccountDataSource struct {
	client *models.ClientWithResponses
}

func NewPs4cGcpBillingAccountDataSource() any { return &ps4cGcpBillingAccountDataSource{} }

func (d *ps4cGcpBillingAccountDataSource) Read() {
	_, _ = d.client.GetGcpBillingAccountWithResponse("1")
}
`,
		// Unproven receiver (chained helper returning an interface/struct not resolved via struct field/param)
		// in a file importing v1 should conservatively retain both v1 and v2 links.
		"internal/provider/budget_resource.go": `package provider

import "github.com/doitintl/terraform-provider-doit/internal/provider/models"

type budgetResource struct{}

func NewBudgetResource() any { return &budgetResource{} }

func unprovenClient() interface {
	GetGcpBillingAccountWithResponse(string) (*models.GcpResp, error)
} {
	return nil
}

func (r *budgetResource) Read() {
	_, _ = unprovenClient().GetGcpBillingAccountWithResponse("1")
}
`,
		"internal/provider/alert_resource.go": `package provider

type alertResource struct{}

func NewAlertResource() any { return &alertResource{} }
`,
		"internal/provider/label_resource.go": `package provider

type labelResource struct{}

func NewLabelResource() any { return &labelResource{} }
`,
		"internal/provider/role_resource.go": `package provider

type roleResource struct{}

func NewRoleResource() any { return &roleResource{} }
`,
		"internal/provider/alert_resource_test.go": `package provider_test

import "testing"

func TestAccAlert_Basic(t *testing.T) {}
`,
		"internal/provider/budget_resource_test.go": `package provider_test

import "testing"

func TestAccBudget_Basic(t *testing.T) {}
`,
		"internal/provider/label_resource_test.go": `package provider_test

import "testing"

func TestAccLabel_Basic(t *testing.T) {}
`,
		"internal/provider/role_resource_test.go": `package provider_test

import "testing"

func TestAccRole_Basic(t *testing.T) {}
`,
		"internal/provider/ps4c_gcp_billing_account_data_source_test.go": `package provider_test

import "testing"

func TestAccPs4cGcpBillingAccountDataSource_Basic(t *testing.T) {}
`,
		"internal/provider/billing_v2_gcp_account_resource_test.go": `package provider_test

import "testing"

func TestAccOnboardingGcpBillingAccount(t *testing.T) {}
`,
	}

	dir := writeTestRepoFiles(t, files)
	g, err := buildRepoGraph(dir)
	if err != nil {
		t.Fatalf("buildRepoGraph: %v", err)
	}

	t.Run("v2_method_edit_hits_cross_file_v2_receiver_and_unproven_caller", func(t *testing.T) {
		t.Parallel()
		line := lineContaining(t, files[modelsV2RelPath], `_ = c.GetGcpBillingAccount(id)`)
		res := selectAcceptanceTests(g, []FileDiff{{
			Path:   modelsV2RelPath,
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, SelectOptions{Threshold: 0.50})

		assertResult(t, res, ModeSubset, "^TestAccBudget(_|$)", 1, []string{"TestAccBudget"}, []string{"gcp"})
	})

	t.Run("v1_method_edit_does_not_falsely_select_proven_v2_receiver", func(t *testing.T) {
		t.Parallel()
		line := lineContaining(t, files[modelsV1RelPath], `_ = c.GetGcpBillingAccount(id)`)
		res := selectAcceptanceTests(g, []FileDiff{{
			Path:   modelsV1RelPath,
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, SelectOptions{Threshold: 0.50})

		assertResult(t, res, ModeSubset, "^(TestAccBudget|TestAccPs4cGcpBillingAccountDataSource)(_|$)", 2, []string{"TestAccBudget", "TestAccPs4cGcpBillingAccountDataSource"}, []string{})
	})
}

func TestBlockCommentBoundariesNotIgnored(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"go.mod": "module github.com/doitintl/terraform-provider-doit\n\ngo 1.27.4\n",
		"internal/provider/provider_registry.go": `package provider

import "context"

func (p *doitProvider) Resources(_ context.Context) []func() any {
	return []func() any{NewAlertResource, NewBudgetResource, NewLabelResource}
}
`,
		"internal/provider/alert_resource.go": `package provider

type alertResource struct{}

func NewAlertResource() any { return &alertResource{} }

func (r *alertResource) Create() {
	/*
	x := 1
	_ = x
	*/
}
`,
		"internal/provider/budget_resource.go": `package provider

type budgetResource struct{}

func NewBudgetResource() any { return &budgetResource{} }
`,
		"internal/provider/label_resource.go": `package provider

type labelResource struct{}

func NewLabelResource() any { return &labelResource{} }
`,
		"internal/provider/alert_resource_test.go": `package provider_test

import "testing"

func TestAccAlert_Basic(t *testing.T) {}
`,
		"internal/provider/budget_resource_test.go": `package provider_test

import "testing"

func TestAccBudget_Basic(t *testing.T) {}
`,
		"internal/provider/label_resource_test.go": `package provider_test

import "testing"

func TestAccLabel_Basic(t *testing.T) {}
`,
	}

	dir := writeTestRepoFiles(t, files)
	g, err := buildRepoGraph(dir)
	if err != nil {
		t.Fatalf("buildRepoGraph: %v", err)
	}

	openLine := lineContaining(t, files["internal/provider/alert_resource.go"], "/*")
	closeLine := lineContaining(t, files["internal/provider/alert_resource.go"], "*/")

	res := selectAcceptanceTests(g, []FileDiff{{
		Path:   "internal/provider/alert_resource.go",
		Status: StatusModified,
		Hunks: []DiffHunk{
			{NewStart: openLine, NewCount: 1, AddedLines: []string{"\t/*"}},
			{NewStart: closeLine, NewCount: 1, AddedLines: []string{"\t*/"}},
		},
	}}, SelectOptions{Threshold: 0.50})

	assertResult(t, res, ModeSubset, "^TestAccAlert(_|$)", 1, []string{"TestAccAlert"}, []string{})
}

func TestTruncatedAndExtraDiffHunkBodiesRejected(t *testing.T) {
	t.Parallel()

	t.Run("incomplete_at_eof", func(t *testing.T) {
		t.Parallel()
		raw := "diff --git a/internal/provider/alert_resource.go b/internal/provider/alert_resource.go\n" +
			"--- a/internal/provider/alert_resource.go\n" +
			"+++ b/internal/provider/alert_resource.go\n" +
			"@@ -1,2 +1,2 @@\n" +
			"-// old\n" +
			"+// new\n"
		if _, err := parseUnifiedDiff(raw); err == nil {
			t.Fatal("expected error for truncated hunk at EOF, got nil")
		}
	})

	t.Run("incomplete_before_next_hunk", func(t *testing.T) {
		t.Parallel()
		raw := "diff --git a/internal/provider/alert_resource.go b/internal/provider/alert_resource.go\n" +
			"--- a/internal/provider/alert_resource.go\n" +
			"+++ b/internal/provider/alert_resource.go\n" +
			"@@ -1,2 +1,2 @@\n" +
			"-// old\n" +
			"+// new\n" +
			"@@ -5,1 +5,1 @@\n" +
			"-// a\n" +
			"+// b\n"
		if _, err := parseUnifiedDiff(raw); err == nil {
			t.Fatal("expected error for truncated hunk before next @@, got nil")
		}
	})

	t.Run("incomplete_before_next_file", func(t *testing.T) {
		t.Parallel()
		raw := "diff --git a/internal/provider/alert_resource.go b/internal/provider/alert_resource.go\n" +
			"--- a/internal/provider/alert_resource.go\n" +
			"+++ b/internal/provider/alert_resource.go\n" +
			"@@ -1,2 +1,2 @@\n" +
			"-// old\n" +
			"+// new\n" +
			"diff --git a/internal/provider/budget_resource.go b/internal/provider/budget_resource.go\n" +
			"--- a/internal/provider/budget_resource.go\n" +
			"+++ b/internal/provider/budget_resource.go\n" +
			"@@ -1,1 +1,1 @@\n" +
			"-// a\n" +
			"+// b\n"
		if _, err := parseUnifiedDiff(raw); err == nil {
			t.Fatal("expected error for truncated hunk before next file, got nil")
		}
	})

	t.Run("extra_body_line", func(t *testing.T) {
		t.Parallel()
		raw := "diff --git a/internal/provider/alert_resource.go b/internal/provider/alert_resource.go\n" +
			"--- a/internal/provider/alert_resource.go\n" +
			"+++ b/internal/provider/alert_resource.go\n" +
			"@@ -1,1 +1,1 @@\n" +
			"-// old\n" +
			"+// new\n" +
			"+// extra\n"
		if _, err := parseUnifiedDiff(raw); err == nil {
			t.Fatal("expected error for extra hunk body line, got nil")
		}
	})

	t.Run("valid_no_newline_marker_and_plain_multifile", func(t *testing.T) {
		t.Parallel()
		raw := "--- a/internal/provider/alert_resource.go\n" +
			"+++ b/internal/provider/alert_resource.go\n" +
			"@@ -1,1 +1,1 @@\n" +
			"-// old\n" +
			"\\ No newline at end of file\n" +
			"+// new\n" +
			"\\ No newline at end of file\n" +
			"--- a/internal/provider/budget_resource.go\n" +
			"+++ b/internal/provider/budget_resource.go\n" +
			"@@ -2,1 +2,1 @@\n" +
			"-// x\n" +
			"+// y\n"
		diffs, err := parseUnifiedDiff(raw)
		if err != nil {
			t.Fatalf("unexpected error for valid diff: %v", err)
		}
		if len(diffs) != 2 {
			t.Fatalf("got %d file diffs, want 2", len(diffs))
		}
	})

	t.Run("cli_diff_file_truncated_hunk_triggers_fallback", func(t *testing.T) {
		t.Parallel()
		files := map[string]string{
			"go.mod": "module github.com/doitintl/terraform-provider-doit\n\ngo 1.27.4\n",
			"internal/provider/provider_registry.go": `package provider

import "context"

func (p *doitProvider) Resources(_ context.Context) []func() any {
	return []func() any{NewAlertResource}
}
`,
			"internal/provider/alert_resource.go": `package provider

// new
func NewAlertResource() any { return nil }
`,
			"internal/provider/alert_resource_test.go": `package provider_test

import "testing"

func TestAccAlert_Basic(t *testing.T) {}
`,
		}
		dir := writeTestRepoFiles(t, files)
		diffPath := filepath.Join(t.TempDir(), "truncated.diff")
		truncated := "diff --git a/internal/provider/alert_resource.go b/internal/provider/alert_resource.go\n" +
			"--- a/internal/provider/alert_resource.go\n" +
			"+++ b/internal/provider/alert_resource.go\n" +
			"@@ -3,2 +3,2 @@\n" +
			"-// old\n" +
			"+// new\n"
		if err := os.WriteFile(diffPath, []byte(truncated), 0o600); err != nil {
			t.Fatalf("write diff file: %v", err)
		}

		binPath := filepath.Join(t.TempDir(), "select-acc-tests")
		buildCmd := exec.CommandContext(t.Context(), "go", "build", "-o", binPath, ".")
		if out, err := buildCmd.CombinedOutput(); err != nil {
			t.Fatalf("go build failed: %v\n%s", err, string(out))
		}
		// #nosec G204 -- invoking test-built binary inside temp directory.
		runCmd := exec.CommandContext(t.Context(), binPath, "-repo", dir, "-diff-file", diffPath, "-format", "json")
		jsonOut, err := runCmd.CombinedOutput()
		if err != nil {
			t.Fatalf("selector failed: %v\n%s", err, string(jsonOut))
		}
		var res SelectionResult
		if err := json.Unmarshal(jsonOut, &res); err != nil {
			t.Fatalf("json.Unmarshal(%q): %v", string(jsonOut), err)
		}
		assertResult(t, &res, ModeFull, "^TestAcc", 1, []string{}, []string{"aws", "azure", "gcp"})
	})
}

func TestZeroLineDeletionAfterDeclEndNotAttributedToPrevDecl(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"go.mod": "module github.com/doitintl/terraform-provider-doit\n\ngo 1.27.4\n",
		"internal/provider/provider_registry.go": `package provider

import "context"

func (p *doitProvider) Resources(_ context.Context) []func() any {
	return []func() any{NewAlertResource, NewBudgetResource}
}
`,
		"internal/provider/models/models_gen.go": `package models

type UsedModel struct {
	Name string
}

type ClientInterface interface {
	GetAlert(id string) error
}
`,
		"internal/provider/alert_resource.go": `package provider

import "github.com/doitintl/terraform-provider-doit/internal/provider/models"

type alertResource struct{}

func NewAlertResource() any { return &alertResource{} }

func (r *alertResource) Create() {
	_ = models.UsedModel{}
	_ = usedHelper()
}
`,
		"internal/provider/budget_resource.go": `package provider

type budgetResource struct{}

func NewBudgetResource() any { return &budgetResource{} }
`,
		"internal/provider/shared_helpers.go": `package provider

func usedHelper() string {
	return "ok"
}
`,
		"internal/provider/alert_resource_test.go": `package provider_test

import "testing"

func TestAccAlert_Basic(t *testing.T) {}
`,
		"internal/provider/budget_resource_test.go": `package provider_test

import "testing"

func TestAccBudget_Basic(t *testing.T) {}
`,
	}

	dir := writeTestRepoFiles(t, files)
	g, err := buildRepoGraph(dir)
	if err != nil {
		t.Fatalf("buildRepoGraph: %v", err)
	}

	t.Run("provider_unused_helper_after_used_helper_end", func(t *testing.T) {
		t.Parallel()
		usedEnd := lineContaining(t, files["internal/provider/shared_helpers.go"], "}")
		res := selectAcceptanceTests(g, []FileDiff{{
			Path:   "internal/provider/shared_helpers.go",
			Status: StatusModified,
			Hunks: []DiffHunk{{
				NewStart: usedEnd,
				NewCount: 0,
				RemovedLines: []string{
					"",
					"func unusedHelper() string {",
					"\treturn \"unused\"",
					"}",
				},
			}},
		}}, SelectOptions{Threshold: 0.50})

		assertResult(t, res, ModeNone, "", 0, []string{}, []string{})
	})

	t.Run("models_unused_type_after_used_type_end", func(t *testing.T) {
		t.Parallel()
		usedEnd := lineContaining(t, files[modelsV1RelPath], "}")
		res := selectAcceptanceTests(g, []FileDiff{{
			Path:   modelsV1RelPath,
			Status: StatusModified,
			Hunks: []DiffHunk{{
				NewStart: usedEnd,
				NewCount: 0,
				RemovedLines: []string{
					"",
					"type UnusedModel struct {",
					"\tX int",
					"}",
				},
			}},
		}}, SelectOptions{Threshold: 0.50})

		assertResult(t, res, ModeNone, "", 0, []string{}, []string{})
	})

	t.Run("models_unused_type_after_client_interface_end", func(t *testing.T) {
		t.Parallel()
		ifaceEnd := lineContaining(t, files[modelsV1RelPath], "}")
		// lineContaining finds the first '}'; find the second '}' which closes ClientInterface.
		lines := strings.Split(files[modelsV1RelPath], "\n")
		for i := ifaceEnd; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "}" {
				ifaceEnd = i + 1
				break
			}
		}
		res := selectAcceptanceTests(g, []FileDiff{{
			Path:   modelsV1RelPath,
			Status: StatusModified,
			Hunks: []DiffHunk{{
				NewStart: ifaceEnd,
				NewCount: 0,
				RemovedLines: []string{
					"",
					"type UnusedAfterIface struct {",
					"\tX int",
					"}",
				},
			}},
		}}, SelectOptions{Threshold: 0.50})

		assertResult(t, res, ModeNone, "", 0, []string{}, []string{})
	})
}

func TestCompanionDataSourceSelection(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"go.mod": "module github.com/doitintl/terraform-provider-doit\n\ngo 1.27.4\n",
		"internal/provider/provider_registry.go": `package provider

import "context"

func (p *doitProvider) DataSources(_ context.Context) []func() any {
	return []func() any{NewAlertDataSource}
}

func (p *doitProvider) Resources(_ context.Context) []func() any {
	return []func() any{NewAlertResource, NewBudgetResource, NewLabelResource, NewRoleResource, NewFolderResource}
}
`,
		"internal/provider/alert_resource.go": `package provider

type alertResource struct{}

func NewAlertResource() any { return &alertResource{} }
func (r *alertResource) Create() { _ = 1 }
`,
		"internal/provider/alert_data_source.go": `package provider

type alertDataSource struct{}

func NewAlertDataSource() any { return &alertDataSource{} }
func (d *alertDataSource) Read() { _ = 1 }
`,
		"internal/provider/budget_resource.go": `package provider

type budgetResource struct{}

func NewBudgetResource() any { return &budgetResource{} }
`,
		"internal/provider/label_resource.go": `package provider

type labelResource struct{}

func NewLabelResource() any { return &labelResource{} }
func (r *labelResource) Create() { _ = 1 }
`,
		"internal/provider/role_resource.go": `package provider

type roleResource struct{}

func NewRoleResource() any { return &roleResource{} }
`,
		"internal/provider/folder_resource.go": `package provider

type folderResource struct{}

func NewFolderResource() any { return &folderResource{} }
`,
		"internal/provider/alert_resource_test.go": `package provider_test

import "testing"

func TestAccAlert_Basic(t *testing.T) {}
func TestAccAlert_Update(t *testing.T) {}
`,
		"internal/provider/alert_data_source_test.go": `package provider_test

import "testing"

func TestAccAlertDataSource_Basic(t *testing.T) {}
`,
		"internal/provider/budget_resource_test.go": `package provider_test

import "testing"

func TestAccBudget_Basic(t *testing.T) {}
`,
		"internal/provider/label_resource_test.go": `package provider_test

import "testing"

func TestAccLabel_Basic(t *testing.T) {}
`,
		"internal/provider/role_resource_test.go": `package provider_test

import "testing"

func TestAccRole_Basic(t *testing.T) {}
`,
		"internal/provider/folder_resource_test.go": `package provider_test

import "testing"

func TestAccFolder_Basic(t *testing.T) {}
`,
	}

	dir := writeTestRepoFiles(t, files)
	g, err := buildRepoGraph(dir)
	if err != nil {
		t.Fatalf("buildRepoGraph: %v", err)
	}

	t.Run("resource_edit_selects_companion_singular_data_source", func(t *testing.T) {
		t.Parallel()
		line := lineContaining(t, files["internal/provider/alert_resource.go"], `func (r *alertResource) Create()`)
		res := selectAcceptanceTests(g, []FileDiff{{
			Path:   "internal/provider/alert_resource.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, SelectOptions{Threshold: 0.50})

		assertResult(t, res, ModeSubset, "^(TestAccAlert|TestAccAlertDataSource)(_|$)", 3, []string{"TestAccAlert", "TestAccAlertDataSource"}, []string{})
		foundCompanionTrace := false
		for _, tr := range res.Traces {
			if tr.Target == "TestAccAlertDataSource" && len(tr.Path) > 0 && tr.Path[len(tr.Path)-1] == "companion-data-source:TestAccAlertDataSource" {
				foundCompanionTrace = true
				break
			}
		}
		if !foundCompanionTrace {
			t.Fatalf("expected companion-data-source trace for TestAccAlertDataSource, got %+v", res.Traces)
		}
	})

	t.Run("data_source_edit_does_not_select_resource", func(t *testing.T) {
		t.Parallel()
		line := lineContaining(t, files["internal/provider/alert_data_source.go"], `func (d *alertDataSource) Read()`)
		res := selectAcceptanceTests(g, []FileDiff{{
			Path:   "internal/provider/alert_data_source.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, SelectOptions{Threshold: 0.50})

		assertResult(t, res, ModeSubset, "^TestAccAlertDataSource(_|$)", 1, []string{"TestAccAlertDataSource"}, []string{})
	})

	t.Run("resource_without_companion_data_source", func(t *testing.T) {
		t.Parallel()
		line := lineContaining(t, files["internal/provider/label_resource.go"], `func (r *labelResource) Create()`)
		res := selectAcceptanceTests(g, []FileDiff{{
			Path:   "internal/provider/label_resource.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, SelectOptions{Threshold: 0.50})

		assertResult(t, res, ModeSubset, "^TestAccLabel(_|$)", 1, []string{"TestAccLabel"}, []string{})
	})
}

func lineContaining(t *testing.T, content, substr string) int {
	t.Helper()
	for i, line := range strings.Split(content, "\n") {
		if strings.Contains(line, substr) {
			return i + 1
		}
	}
	t.Fatalf("substring %q not found in fixture", substr)
	return 0
}

func assertResult(t *testing.T, got *SelectionResult, wantMode SelectionMode, wantRegex string, wantCount int, wantPrefixes, wantClouds []string) {
	t.Helper()
	if got.Mode != wantMode {
		t.Errorf("Mode = %q, want %q (fullReasons=%v, traces=%+v)", got.Mode, wantMode, got.FullReasons, got.Traces)
	}
	if got.Regex != wantRegex {
		t.Errorf("Regex = %q, want %q", got.Regex, wantRegex)
	}
	if got.Count != wantCount {
		t.Errorf("Count = %d, want %d", got.Count, wantCount)
	}
	if wantPrefixes != nil && !slices.Equal(got.AffectedPrefixes, wantPrefixes) {
		t.Errorf("AffectedPrefixes = %v, want %v", got.AffectedPrefixes, wantPrefixes)
	}
	if !slices.Equal(got.OnboardingClouds, wantClouds) {
		t.Errorf("OnboardingClouds = %v, want %v", got.OnboardingClouds, wantClouds)
	}
	if got.OnboardingClouds == nil {
		t.Error("OnboardingClouds must be non-nil slice")
	}
	if got.Mode == ModeFull && len(got.FullReasons) == 0 {
		t.Errorf("ModeFull must record at least one FullReason, got %v", fmt.Sprintf("%+v", got))
	}
}
