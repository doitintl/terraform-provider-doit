package provider

import (
	"context"
	"fmt"

	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_gcp_requirements"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var _ datasource.DataSource = (*cloudconnectV2GcpRequirementsDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*cloudconnectV2GcpRequirementsDataSource)(nil)

// NewCloudconnectV2GcpRequirementsDataSource creates a new GCP Cloud Connect requirements data source instance.
func NewCloudconnectV2GcpRequirementsDataSource() datasource.DataSource {
	return &cloudconnectV2GcpRequirementsDataSource{}
}

type cloudconnectV2GcpRequirementsDataSource struct {
	client *modelsv2.ClientWithResponses
}

// cloudconnectV2GcpRequirementsDataSourceModel adds the request inputs that the
// generator does not produce from the POST request body.
type cloudconnectV2GcpRequirementsDataSourceModel struct {
	ds.CloudconnectV2GcpRequirementsModel
	FeatureIds     types.Set      `tfsdk:"feature_ids"`
	FeatureInputs  types.Object   `tfsdk:"feature_inputs"`
	IdentityInputs types.Object   `tfsdk:"identity_inputs"`
	Timeouts       timeouts.Value `tfsdk:"timeouts"`
}

type gcpRequirementsFeatureInputsModel struct {
	BigqueryFinops types.Object `tfsdk:"bigquery_finops"`
}

type gcpRequirementsBigqueryFinopsModel struct {
	Location types.String `tfsdk:"location"`
}

type gcpRequirementsIdentityInputsModel struct {
	ProjectId        types.String `tfsdk:"project_id"`
	ServiceAccountId types.String `tfsdk:"service_account_id"`
	RoleId           types.String `tfsdk:"role_id"`
}

func (d *cloudconnectV2GcpRequirementsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloudconnect_v2_gcp_requirements"
}

func (d *cloudconnectV2GcpRequirementsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v2
}

func (d *cloudconnectV2GcpRequirementsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	// Start from the generated schema (the response attributes) and add the
	// request inputs the generator cannot produce from the POST request body.
	// The response echoes the scope inputs, so they replace the generated
	// Computed attributes of the same names.
	s := ds.CloudconnectV2GcpRequirementsDataSourceSchema(ctx)

	s.Attributes["scope_kind"] = schema.StringAttribute{
		Required:            true,
		Description:         "Google Cloud resource to connect: `gcp_organization`, `gcp_project` or `gcp_dataset`.",
		MarkdownDescription: "Google Cloud resource to connect: `gcp_organization`, `gcp_project` or `gcp_dataset`.",
	}
	s.Attributes["organization_id"] = cloudconnectV2RequirementsEchoedInput(
		"Numeric Google Cloud organization ID, when `scope_kind` is `gcp_organization`. Omit it to discover the catalog.")
	s.Attributes["project_id"] = cloudconnectV2RequirementsEchoedInput(
		"Google Cloud project ID, when `scope_kind` is `gcp_project` or `gcp_dataset`. Omit it to discover the catalog.")
	s.Attributes["dataset_id"] = cloudconnectV2RequirementsEchoedInput(
		"BigQuery dataset ID, when `scope_kind` is `gcp_dataset`. Omit it to discover the catalog.")
	s.Attributes["policy_version"] = cloudconnectV2RequirementsEchoedInput(
		"Policy snapshot version (`YYYY-MM-DD`) to resolve the permissions against. " +
			"When omitted, the latest snapshot is used and this attribute shows its version. " +
			"Pin it in configurations that build IAM resources from this data source, so that a new snapshot does not change the permissions. " +
			"An unknown version fails with the list of supported versions.")
	s.Attributes["feature_ids"] = schema.SetAttribute{
		ElementType:         types.StringType,
		Optional:            true,
		Description:         "Features to evaluate. Omit it to list every feature available for the scope.",
		MarkdownDescription: "Features to evaluate. Omit it to list every feature available for the scope.",
	}
	s.Attributes["feature_inputs"] = schema.SingleNestedAttribute{
		Optional:            true,
		Description:         "Inputs of features that need them.",
		MarkdownDescription: "Inputs of features that need them.",
		Attributes: map[string]schema.Attribute{
			"bigquery_finops": schema.SingleNestedAttribute{
				Optional:            true,
				Description:         "Inputs of the `bigquery-finops` feature.",
				MarkdownDescription: "Inputs of the `bigquery-finops` feature.",
				Attributes: map[string]schema.Attribute{
					"location": schema.StringAttribute{
						Optional:            true,
						Description:         "BigQuery location of the FinOps log-sink dataset. The API defaults it to `US`.",
						MarkdownDescription: "BigQuery location of the FinOps log-sink dataset. The API defaults it to `US`.",
					},
				},
			},
		},
	}
	s.Attributes["identity_inputs"] = schema.SingleNestedAttribute{
		Optional:            true,
		Description:         "Where to place the service account DoiT impersonates.",
		MarkdownDescription: "Where to place the service account DoiT impersonates.",
		Attributes: map[string]schema.Attribute{
			"project_id": schema.StringAttribute{
				Optional:            true,
				Description:         "Project that hosts the service account. Required when `scope_kind` is `gcp_organization`.",
				MarkdownDescription: "Project that hosts the service account. Required when `scope_kind` is `gcp_organization`.",
			},
			"service_account_id": schema.StringAttribute{
				Optional:            true,
				Description:         "Account ID of the service account (the part of the email before `@`). Required when `scope_kind` is `gcp_dataset`.",
				MarkdownDescription: "Account ID of the service account (the part of the email before `@`). Required when `scope_kind` is `gcp_dataset`.",
			},
			"role_id": schema.StringAttribute{
				Optional:            true,
				Description:         "ID of the custom IAM role to create.",
				MarkdownDescription: "ID of the custom IAM role to create.",
			},
		},
	}

	// The spec describes customer_binding for Azure and leaves the Google
	// Cloud identity fields without a description.
	identity := s.Attributes["identity"].(schema.SingleNestedAttribute) //nolint:forcetypeassert // The generated schema defines it.
	for name, description := range map[string]string{
		"customer_binding": "Marker (`doit-cloud-connect-owner:<sha256>`) that ties the service account to your DoiT account. It is not a credential and does not change between reads. " +
			"Put it on its own line in the description of the service account (it can be the whole description): DoiT refuses the registration without it. " +
			"Null unless the artifacts' `requirements_satisfied` is true, for example when no `feature_ids` are selected or a selected feature is not in your plan.",
		"service_account_project_id": "Project that hosts the service account DoiT impersonates.",
		"service_account_id":         "Account ID of the service account (the part of the email before `@`).",
		"impersonation_principal":    "DoiT principal to grant `impersonation_role` on the service account, as an IAM member (`serviceAccount:<email>`).",
		"impersonation_role":         "Role to grant `impersonation_principal` on the service account, so that DoiT can impersonate it.",
	} {
		a := identity.Attributes[name].(schema.StringAttribute) //nolint:forcetypeassert // The generated schema defines it.
		a.Description, a.MarkdownDescription = description, description
		identity.Attributes[name] = a
	}

	// The spec lists the keys of the gcp-gcloud-setup artifact's parameters in
	// the operation description only; the schema keeps them free-form.
	artifacts := s.Attributes["artifacts"].(schema.ListNestedAttribute) //nolint:forcetypeassert // The generated schema defines it.
	setDataSourceAttributeDescriptions(artifacts.NestedObject.Attributes, map[string]string{
		"parameters": "Values to set up, as a JSON object string; decode it with `jsondecode`. " +
			"For the `gcp-gcloud-setup` artifact the keys are `schemaVersion` (currently `2`), `scopeKind`, `projectId` (the project that hosts the service account), " +
			"`serviceAccountId`, `customerBinding` (the same marker as `identity.customer_binding`), " +
			"`roleId` and `permissions` (the custom role granted on the organization, project or dataset), " +
			"`impersonationMember` (the DoiT principal to grant `roles/iam.serviceAccountTokenCreator` on the service account) and `descriptorFile`; " +
			"`organizationId` for an organization, `datasetId` for a dataset, " +
			"`enableServices` (APIs to enable in the service account's project) for an organization or project, " +
			"and `prerequisiteRoleId` and `prerequisitePermissions` (a second custom role, granted on the project) for a dataset when a selected feature needs project permissions. " +
			"Null unless `requirements_satisfied` is true.",
	})
	s.Attributes["artifacts"] = artifacts

	setDataSourceAttributeDescriptions(s.Attributes, map[string]string{
		"catalog_version": "Version of the Cloud Connect feature catalog the requirements were resolved against.",
		"features": "Evaluation of each selected feature, or of every feature available for the scope when `feature_ids` is omitted: " +
			"its `status`, the inputs it needs and the IAM permissions it uses.",
		"artifacts": "Reference setup artifacts for the resolved requirements: a gcloud script (`kind = \"shell\"`) that creates the service account, the custom role and the IAM bindings. " +
			"`requirements_satisfied` is false while no features are selected or the service account cannot be placed.",
		"follow_ups": "Steps DoiT or the customer runs after the connection is registered, such as the log sink of `bigquery-finops`.",
	})

	s.Description = "Resolves what to set up in Google Cloud before registering a doit_cloudconnect_v2_gcp_connection: " +
		"the service account DoiT impersonates, the IAM permissions of each feature, setup artifacts and the current feature catalog version. " +
		"The read changes nothing."
	s.MarkdownDescription = "Resolves what to set up in Google Cloud before registering a `doit_cloudconnect_v2_gcp_connection`: " +
		"the service account DoiT impersonates, the IAM permissions of each feature, setup artifacts and the current feature catalog version. " +
		"The read changes nothing.\n\n" +
		"~> Pin `policy_version` in configurations that build IAM resources from this data source. " +
		"Without it the latest policy snapshot is used, and a new snapshot that adds permissions changes the custom role on the next plan."

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	rejectNullDataSourceCollectionElements(s.Attributes)
	resp.Schema = s
}

func (d *cloudconnectV2GcpRequirementsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data cloudconnectV2GcpRequirementsDataSourceModel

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

	// A configuration that is not fully known (a feature_ids element or a
	// project ID from another resource) cannot be sent yet.
	if !req.Config.Raw.IsFullyKnown() {
		setCloudconnectV2GcpRequirementsUnknown(ctx, &data)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	body, diags := data.toRequest(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := d.client.ResolveGcpCloudConnectRequirementsWithResponse(ctx, &modelsv2.ResolveGcpCloudConnectRequirementsParams{}, body)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading GCP Cloud Connect Requirements",
			apiErrorDetail("Could not resolve GCP Cloud Connect requirements", err),
		)
		return
	}

	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading GCP Cloud Connect Requirements",
			fmt.Sprintf("Unable to resolve GCP Cloud Connect requirements, status: %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)),
		)
		return
	}

	resp.Diagnostics.Append(mapCloudconnectV2GcpRequirementsToModel(ctx, apiResp.JSON200, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// toRequest builds the requirements request from a fully known configuration.
func (data *cloudconnectV2GcpRequirementsDataSourceModel) toRequest(ctx context.Context) (modelsv2.ResolveGcpCloudConnectRequirementsJSONRequestBody, diag.Diagnostics) {
	var diags diag.Diagnostics

	body := modelsv2.ResolveGcpCloudConnectRequirementsJSONRequestBody{
		ScopeKind:      modelsv2.GcpRequirementsRequestScopeKind(data.ScopeKind.ValueString()),
		OrganizationId: data.OrganizationId.ValueStringPointer(),
		ProjectId:      data.ProjectId.ValueStringPointer(),
		DatasetId:      data.DatasetId.ValueStringPointer(),
	}
	if !data.PolicyVersion.IsUnknown() && !data.PolicyVersion.IsNull() {
		body.PolicyVersion = data.PolicyVersion.ValueStringPointer()
	}

	if !data.FeatureIds.IsNull() {
		var featureIDs []string
		diags.Append(data.FeatureIds.ElementsAs(ctx, &featureIDs, false)...)
		body.FeatureIds = &featureIDs
	}

	if !data.FeatureInputs.IsNull() {
		var featureInputs gcpRequirementsFeatureInputsModel
		diags.Append(data.FeatureInputs.As(ctx, &featureInputs, basetypes.ObjectAsOptions{})...)
		var inputs modelsv2.GcpFeatureInputs
		if !featureInputs.BigqueryFinops.IsNull() {
			var finops gcpRequirementsBigqueryFinopsModel
			diags.Append(featureInputs.BigqueryFinops.As(ctx, &finops, basetypes.ObjectAsOptions{})...)
			inputs.BigqueryFinops.Set(modelsv2.GcpBigQueryFinOpsInputs{
				Location: pointerToNullable(finops.Location.ValueStringPointer()),
			})
		}
		body.FeatureInputs = &inputs
	}

	if !data.IdentityInputs.IsNull() {
		var identityInputs gcpRequirementsIdentityInputsModel
		diags.Append(data.IdentityInputs.As(ctx, &identityInputs, basetypes.ObjectAsOptions{})...)
		body.IdentityInputs = &modelsv2.GcpRequirementsRequestIdentityInputs{
			ProjectId:        identityInputs.ProjectId.ValueStringPointer(),
			ServiceAccountId: identityInputs.ServiceAccountId.ValueStringPointer(),
			RoleId:           identityInputs.RoleId.ValueStringPointer(),
		}
	}

	return body, diags
}
