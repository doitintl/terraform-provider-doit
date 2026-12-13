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

		// Alert (2) + Budget (1) + Label (1) = 4/9 <= 50% (0.50*9 = 4.5).
		assertResult(t, res, ModeSubset, "^(TestAccAlert|TestAccBudget|TestAccLabel)(_|$)", 4, []string{"TestAccAlert", "TestAccBudget", "TestAccLabel"}, []string{})
	})

	t.Run("12_shared_helper_exceeds_threshold_escalates_full", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		line := lineContaining(t, files["internal/provider/shared_helpers.go"], `return "ok"`)
		// With threshold 0.30, 4/9 (44%) exceeds 30% -> full.
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/shared_helpers.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: line, NewCount: 1}},
		}}, 0.30)

		assertResult(t, res, ModeFull, "^TestAcc", 10, []string{"TestAccAlert", "TestAccBudget", "TestAccLabel"}, []string{})
	})

	t.Run("13_generated_schema_single_and_shared", func(t *testing.T) {
		t.Parallel()
		files := baseFiles()
		resSingle := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/resource_alert/alert_resource_gen.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: 3, NewCount: 1}},
		}}, 0.50)
		assertResult(t, resSingle, ModeSubset, "^TestAccAlert(_|$)", 2, []string{"TestAccAlert"}, []string{})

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
			assertResult(t, res, ModeSubset, "^TestAccAlert(_|$)", 2, []string{"TestAccAlert"}, []string{})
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

		// Modifying StatusSecond in the iota block seeds StatusFirst too -> sharedHelperForThree -> 3 entities.
		assertResult(t, res, ModeSubset, "^(TestAccAlert|TestAccBudget|TestAccLabel)(_|$)", 4, []string{"TestAccAlert", "TestAccBudget", "TestAccLabel"}, []string{})
	})

	t.Run("20_unparseable_or_ambiguous_diff", func(t *testing.T) {
		t.Parallel()
		if _, err := parseUnifiedDiff("diff --git a/foo.go b/foo.go\n@@ malformed @@\n"); err == nil {
			t.Fatal("expected parseUnifiedDiff error for malformed hunk header, got nil")
		}

		// Modified line outside any mapped declaration in a tracked Go file escalates to full.
		files := baseFiles()
		res := runCase(t, files, []FileDiff{{
			Path:   "internal/provider/label_resource.go",
			Status: StatusModified,
			Hunks:  []DiffHunk{{NewStart: 1, NewCount: 1}},
		}}, 0.50)
		assertResult(t, res, ModeFull, "^TestAcc", 10, []string{}, []string{})
	})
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
	wantOut := "mode=subset\nregex=^TestAccAlert(_|$)\ncount=1\ntotal=3\nonboarding_clouds=[]\n"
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
