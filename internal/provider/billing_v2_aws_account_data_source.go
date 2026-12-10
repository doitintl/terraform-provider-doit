package provider

import (
	"context"
	"fmt"
	"maps"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_aws_account"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var (
	_ datasource.DataSource              = (*billingV2AwsAccountDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*billingV2AwsAccountDataSource)(nil)
)

// NewBillingV2AwsAccountDataSource creates the AWS billing account data
// source.
func NewBillingV2AwsAccountDataSource() datasource.DataSource {
	return &billingV2AwsAccountDataSource{}
}

type (
	billingV2AwsAccountDataSource struct {
		client *modelsv2.ClientWithResponses
	}
	billingV2AwsAccountDataSourceModel struct {
		datasource_billing_v2_aws_account.BillingV2AwsAccountModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

// billingV2AwsAccountDataSourceDescriptions replace the spec's text for the
// attributes of an account where it names API fields or operations instead of
// Terraform attributes. doit_billing_v2_aws_accounts uses them for its items.
var billingV2AwsAccountDataSourceDescriptions = map[string]string{
	"ready_to_activate": "`true` when the account was onboarded without the CloudFormation stack, as `doit_billing_v2_aws_account` " +
		"(the resource) onboards it; `stack.state` is then `skipped`. `false` for an account onboarded with the stack, " +
		"for example in the DoiT console.",
	"export_name": "The export billing is active with once billing is active; before that, the export to activate once DoiT " +
		"discovered it. Unset when neither.",
	"export_version": "The version of `export_name`: `2.0` for a Data Export, `1.0` for a legacy Cost and Usage Report. Unset with `export_name`.",
	"s3bucket": "The S3 bucket of the account's Data Export or Cost and Usage Report. Unset only for an account onboarded " +
		"in the DoiT console that has not recorded one yet.",
	"stack": "The CloudFormation stack of the stack onboarding, and its state. For an account onboarded without the stack " +
		"(`ready_to_activate`), no stack is deployed: `state` is `skipped`, `update_time` is set, `quick_create_url` is unset, " +
		"and `template_url`, `stack_name`, `region`, `role_name` and `parameters` are empty.",
	"next": "The next onboarding step, unset once billing is active. `deploy_stack`, `fix_export` and `fix_account` are fixed in AWS; " +
		"`delete` starts again with another account. DoiT takes `discover` and `activate` on its own when `export_name` is set; " +
		"without `export_name`, the onboarding is completed in the DoiT console.",
}

// billingV2AwsAccountDataSourceStackDescriptions do the same for the
// attributes of stack.
var billingV2AwsAccountDataSourceStackDescriptions = map[string]string{
	"state": "`pending` until DoiT can reach the stack's role, `connected` once it can, `failed` when it can't, " +
		"`timed_out` when a pending stack has waited 10 minutes, and `skipped` when the account was onboarded without the stack, " +
		"its role created with the documents of `doit_billing_v2_aws_requirements`.",
}

// setBillingV2AwsAccountDataSourceDescriptions sets the descriptions of an
// account's attributes, in the singular data source and in the list's items.
func setBillingV2AwsAccountDataSourceDescriptions(attributes map[string]schema.Attribute, descriptions map[string]string) {
	setDataSourceAttributeDescriptions(attributes, descriptions)
	if stack, ok := attributes["stack"].(schema.SingleNestedAttribute); ok {
		setDataSourceAttributeDescriptions(stack.Attributes, billingV2AwsAccountDataSourceStackDescriptions)
		attributes["stack"] = stack
	}
}

func (d *billingV2AwsAccountDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_billing_v2_aws_account"
}

func (d *billingV2AwsAccountDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v2
}

func (d *billingV2AwsAccountDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_billing_v2_aws_account.BillingV2AwsAccountDataSourceSchema(ctx)

	s.Description = "Reads the AWS billing onboarding (onboarding API v2) of an AWS management (payer) account by its account ID: " +
		"where the onboarding is, the exports DoiT found and the errors of its steps. It reads accounts onboarded with " +
		"doit_billing_v2_aws_account as well as with the CloudFormation stack or in the DoiT console."
	s.MarkdownDescription = "Reads the AWS billing onboarding (onboarding API v2) of an AWS management (payer) account by its account ID: " +
		"where the onboarding is, the exports DoiT found and the errors of its steps.\n\n" +
		"It reads accounts onboarded with `doit_billing_v2_aws_account` as well as with the CloudFormation stack or in the DoiT console. " +
		"An account ID without a billing onboarding fails with a not-found error; to read all accounts, use `doit_billing_v2_aws_accounts`."

	descriptions := map[string]string{
		"id": "The 12-digit AWS management (payer) account ID, the `id` of `doit_billing_v2_aws_account`.",
	}
	maps.Copy(descriptions, billingV2AwsAccountDataSourceDescriptions)
	setBillingV2AwsAccountDataSourceDescriptions(s.Attributes, descriptions)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *billingV2AwsAccountDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data billingV2AwsAccountDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	readTimeout, diags := data.Timeouts.Read(ctx, DefaultReadTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	// Everything the read takes from the API is not yet known; id stays as
	// configured.
	if !req.Config.Raw.IsFullyKnown() {
		setBillingV2AwsAccountDataSourceUnknown(ctx, &data.BillingV2AwsAccountModel)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	id := data.Id.ValueString()
	getResp, err := d.client.GetAwsBillingAccountWithResponse(ctx, id, &modelsv2.GetAwsBillingAccountParams{})
	if err != nil {
		resp.Diagnostics.AddError("Error Reading AWS Billing Account",
			apiErrorDetail("Could not read the AWS billing account "+id, err)+billingV2AwsCustomerTypeHint(err))
		return
	}
	// The API answers 404 not_found for an account ID without a billing
	// onboarding, and for an ID that is not 12 digits (checked 2026-12-10).
	if getResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("AWS Billing Account Not Found",
			fmt.Sprintf("No AWS billing onboarding exists for account %q, status: %d, body: %s\n"+
				"To list the onboarded accounts, use doit_billing_v2_aws_accounts.",
				id, getResp.StatusCode(), string(getResp.Body)))
		return
	}
	if getResp.StatusCode() != 200 || getResp.JSON200 == nil {
		resp.Diagnostics.AddError("Error Reading AWS Billing Account",
			fmt.Sprintf("Could not read the AWS billing account %s, status: %d, body: %s", id, getResp.StatusCode(), string(getResp.Body)))
		return
	}

	resp.Diagnostics.Append(mapBillingV2AwsAccountToDataSourceModel(ctx, getResp.JSON200, &data.BillingV2AwsAccountModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// mapBillingV2AwsAccountToDataSourceModel maps an account with the resource's
// mapper and converts the result into the data source's types.
func mapBillingV2AwsAccountToDataSourceModel(ctx context.Context, apiResp *modelsv2.AwsBillingAccount, data *datasource_billing_v2_aws_account.BillingV2AwsAccountModel) diag.Diagnostics {
	tv, diags := billingV2AwsAccountTerraformValue(ctx, apiResp)
	if diags.HasError() {
		return diags
	}
	obj, d := convertGeneratedValue[basetypes.ObjectValue](ctx, tv, billingV2AwsAccountDataSourceObjectType(ctx))
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}
	diags.Append(obj.As(ctx, data, basetypes.ObjectAsOptions{})...)
	return diags
}

// billingV2AwsAccountDataSourceObjectType is the object type of the data
// source's generated schema (without timeouts).
func billingV2AwsAccountDataSourceObjectType(ctx context.Context) basetypes.ObjectType {
	s := datasource_billing_v2_aws_account.BillingV2AwsAccountDataSourceSchema(ctx)
	attrTypes := make(map[string]attr.Type, len(s.Attributes))
	for name, a := range s.Attributes {
		attrTypes[name] = a.GetType()
	}
	return basetypes.ObjectType{AttrTypes: attrTypes}
}

// setBillingV2AwsAccountDataSourceUnknown marks every attribute that a read
// takes from the API unknown. id, the input, is left as configured.
func setBillingV2AwsAccountDataSourceUnknown(ctx context.Context, data *datasource_billing_v2_aws_account.BillingV2AwsAccountModel) {
	data.AccountId = types.StringUnknown()
	data.ActivateTime = types.StringUnknown()
	data.Errors = types.ListUnknown(datasource_billing_v2_aws_account.ErrorsValue{}.Type(ctx))
	data.Etag = types.StringUnknown()
	data.ExportName = types.StringUnknown()
	data.ExportVersion = types.StringUnknown()
	data.Exports = datasource_billing_v2_aws_account.NewExportsValueUnknown()
	data.Next = types.StringUnknown()
	data.ReadyToActivate = types.BoolUnknown()
	data.S3bucket = types.StringUnknown()
	data.Stack = datasource_billing_v2_aws_account.NewStackValueUnknown()
	data.State = types.StringUnknown()
}
