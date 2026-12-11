package provider

import (
	"context"
	"fmt"
	"maps"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_gcp_connection"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var (
	_ datasource.DataSource              = (*cloudconnectV2GcpConnectionDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*cloudconnectV2GcpConnectionDataSource)(nil)
)

// NewCloudconnectV2GcpConnectionDataSource creates the Cloud Connect v2 Google
// Cloud connection data source.
func NewCloudconnectV2GcpConnectionDataSource() datasource.DataSource {
	return &cloudconnectV2GcpConnectionDataSource{}
}

type (
	cloudconnectV2GcpConnectionDataSource struct {
		client *modelsv2.ClientWithResponses
	}
	cloudconnectV2GcpConnectionDataSourceModel struct {
		datasource_cloudconnect_v2_gcp_connection.CloudconnectV2GcpConnectionModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

// cloudconnectV2GcpConnectionDataSourceDescriptions replace the spec's text for
// the attributes of a connection where it describes the API rather than what
// the attribute holds. doit_cloudconnect_v2_gcp_connections uses them for its
// items.
var cloudconnectV2GcpConnectionDataSourceDescriptions = map[string]string{
	"etag": "Current ETag of the connection. It changes with every change to the connection's configuration; " +
		"background health checks and verification runs do not change it.",
	"revision":          "Configuration revision of the connection.",
	"registered_via":    "How the connection was registered: `api`, `console` or `cloudformation_callback`. Unset for connections registered before the v2 API.",
	"client_user_agent": "User-Agent of the client that last changed the connection.",
	"binding_id": "Key of the connection's binding. " +
		"Entries of `follow_ups` and `feature_verification.checks` refer to the binding by this key.",
	"scope_kind":      "Google Cloud resource the connection grants access to: `gcp_organization`, `gcp_project` or `gcp_dataset`.",
	"organization_id": "Numeric Google Cloud organization ID when `scope_kind` is `gcp_organization`, otherwise null.",
	"project_id":      "Google Cloud project ID when `scope_kind` is `gcp_project` or `gcp_dataset`, otherwise null.",
	"dataset_id":      "BigQuery dataset ID when `scope_kind` is `gcp_dataset`, otherwise null.",
	"role_id":         "ID of the custom IAM role of the connection, when DoiT recorded one.",
	"service_account": "The customer's Google Cloud service account that DoiT impersonates. One service account holds only one connection.",
	"feature_inputs":  "Inputs of features that need them, or null when none are stored. Only `bigquery-finops` (organization scope) has inputs.",
	"baseline_checks": "Result of the checks the API ran when the connection was registered. " +
		"It describes the registration, not the connection's current health; see `health` and `feature_verification` for that.",
	"catalog_version": "Version of the Cloud Connect feature catalog that the API recorded when the connection was last created " +
		"or changed. Unset for connections not changed since before the v2 API.",
	"follow_ups": "Follow-up steps that changes to the connection started, including those of earlier changes.",
	"health": "Last health check DoiT recorded for the connection, or null when there is none yet. " +
		"DoiT updates it in the background, so it can change between reads.",
}

// setCloudconnectV2GcpConnectionDataSourceDescriptions sets the descriptions of
// a connection's attributes, those of the singular data source or of the
// list's items, including the attributes below feature_inputs and health.
func setCloudconnectV2GcpConnectionDataSourceDescriptions(attributes map[string]schema.Attribute, descriptions map[string]string) {
	setDataSourceAttributeDescriptions(attributes, descriptions)
	if inputs, ok := attributes["feature_inputs"].(schema.SingleNestedAttribute); ok {
		setDataSourceAttributeDescriptions(inputs.Attributes, map[string]string{
			"bigquery_finops": "Inputs of the `bigquery-finops` feature, or null when no location is stored.",
		})
		if finops, ok := inputs.Attributes["bigquery_finops"].(schema.SingleNestedAttribute); ok {
			setDataSourceAttributeDescriptions(finops.Attributes, map[string]string{
				"location": "BigQuery location of the dataset that receives the FinOps log sink.",
			})
			inputs.Attributes["bigquery_finops"] = finops
		}
		attributes["feature_inputs"] = inputs
	}
	health, ok := attributes["health"].(schema.SingleNestedAttribute)
	if !ok {
		return
	}
	setDataSourceAttributeDescriptions(health.Attributes, map[string]string{
		"status":                       "Last known overall health of the connection.",
		"features":                     "Last known health of each feature.",
		"workload_identity_federation": "Last known health of the workload identity federation DoiT uses to access the service account.",
		"vpc_service_controls":         "Last known access of DoiT to BigQuery through VPC Service Controls.",
	})
	if features, ok := health.Attributes["features"].(schema.ListNestedAttribute); ok {
		setDataSourceAttributeDescriptions(features.NestedObject.Attributes, map[string]string{
			"status": "Last known health of the feature.",
		})
		health.Attributes["features"] = features
	}
	attributes["health"] = health
}

func (d *cloudconnectV2GcpConnectionDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloudconnect_v2_gcp_connection"
}

func (d *cloudconnectV2GcpConnectionDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v2
}

func (d *cloudconnectV2GcpConnectionDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_cloudconnect_v2_gcp_connection.CloudconnectV2GcpConnectionDataSourceSchema(ctx)

	s.Description = "Reads a Google Cloud connection of DoiT Cloud Connect (onboarding API v2) by its id, " +
		"google-cloud-<unique_id> with the unique ID of the connection's service account. " +
		"To find the connection of an organization, project or dataset, use doit_cloudconnect_v2_gcp_connections " +
		"with filter = \"scopeKind:gcp_project|projectId:<project_id>\" (or organizationId, datasetId)."
	s.MarkdownDescription = "Reads a Google Cloud connection of DoiT Cloud Connect (onboarding API v2) by its `id`, " +
		"`google-cloud-<unique_id>` with the unique ID of the connection's service account.\n\n" +
		"To find the connection of an organization, project or dataset, use `doit_cloudconnect_v2_gcp_connections` " +
		"with `filter = \"scopeKind:gcp_project|projectId:<project_id>\"` (or `organizationId`, `datasetId`)."

	descriptions := map[string]string{
		"id": "ID of the connection, `google-cloud-<unique_id>` with the unique ID of its service account, as returned by " +
			"`doit_cloudconnect_v2_gcp_connection` (the resource) or `doit_cloudconnect_v2_gcp_connections`.",
	}
	maps.Copy(descriptions, cloudconnectV2GcpConnectionDataSourceDescriptions)
	setCloudconnectV2GcpConnectionDataSourceDescriptions(s.Attributes, descriptions)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *cloudconnectV2GcpConnectionDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data cloudconnectV2GcpConnectionDataSourceModel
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
		setCloudconnectV2GcpConnectionDataSourceUnknown(ctx, &data.CloudconnectV2GcpConnectionModel)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	id := data.Id.ValueString()
	getResp, err := d.client.GetGcpCloudConnectConnectionWithResponse(ctx, id, &modelsv2.GetGcpCloudConnectConnectionParams{})
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Cloud Connect GCP Connection",
			apiErrorDetail("Could not read Google Cloud connection "+id, err))
		return
	}
	if getResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("Cloud Connect GCP Connection Not Found",
			fmt.Sprintf("No Google Cloud connection with id %q exists for this customer, status: %d, body: %s\n"+
				"The id is google-cloud-<unique_id> with the unique ID of the connection's service account. "+
				"To find the connection of a project, use doit_cloudconnect_v2_gcp_connections "+
				"with filter = \"scopeKind:gcp_project|projectId:<project_id>\".",
				id, getResp.StatusCode(), string(getResp.Body)))
		return
	}
	if getResp.StatusCode() != 200 || getResp.JSON200 == nil {
		resp.Diagnostics.AddError("Error Reading Cloud Connect GCP Connection",
			fmt.Sprintf("Could not read Google Cloud connection %s, status: %d, body: %s", id, getResp.StatusCode(), string(getResp.Body)))
		return
	}

	resp.Diagnostics.Append(mapCloudconnectV2GcpConnectionToDataSourceModel(ctx, getResp.JSON200, &data.CloudconnectV2GcpConnectionModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// mapCloudconnectV2GcpConnectionToDataSourceModel maps a connection with the
// resource's mapper and converts the result into the data source's types.
func mapCloudconnectV2GcpConnectionToDataSourceModel(ctx context.Context, apiResp *modelsv2.GcpCloudConnectConnection, data *datasource_cloudconnect_v2_gcp_connection.CloudconnectV2GcpConnectionModel) diag.Diagnostics {
	tv, diags := cloudconnectV2GcpConnectionTerraformValue(ctx, apiResp, cloudconnectV2GcpConnectionAttrTypes(ctx))
	if diags.HasError() {
		return diags
	}
	diags.Append(convertGeneratedModel(ctx, tv, cloudconnectV2GcpConnectionDataSourceObjectType(ctx).AttrTypes, data)...)
	return diags
}

// cloudconnectV2GcpConnectionDataSourceObjectType is the object type of the
// data source's generated schema (without timeouts).
func cloudconnectV2GcpConnectionDataSourceObjectType(ctx context.Context) basetypes.ObjectType {
	return basetypes.ObjectType{AttrTypes: schemaAttrTypes(datasource_cloudconnect_v2_gcp_connection.CloudconnectV2GcpConnectionDataSourceSchema(ctx).Attributes)}
}

// setCloudconnectV2GcpConnectionDataSourceUnknown marks every attribute that a
// read takes from the API unknown. id, the input, is left as configured.
func setCloudconnectV2GcpConnectionDataSourceUnknown(ctx context.Context, data *datasource_cloudconnect_v2_gcp_connection.CloudconnectV2GcpConnectionModel) {
	data.BaselineChecks = datasource_cloudconnect_v2_gcp_connection.NewBaselineChecksValueUnknown()
	data.BindingId = types.StringUnknown()
	data.CatalogVersion = types.StringUnknown()
	data.ClientUserAgent = types.StringUnknown()
	data.DatasetId = types.StringUnknown()
	data.Etag = types.StringUnknown()
	data.FeatureIds = types.SetUnknown(types.StringType)
	data.FeatureInputs = datasource_cloudconnect_v2_gcp_connection.NewFeatureInputsValueUnknown()
	data.FeatureVerification = datasource_cloudconnect_v2_gcp_connection.NewFeatureVerificationValueUnknown()
	data.FollowUps = types.ListUnknown(datasource_cloudconnect_v2_gcp_connection.FollowUpsValue{}.Type(ctx))
	data.Health = datasource_cloudconnect_v2_gcp_connection.NewHealthValueUnknown()
	data.OrganizationId = types.StringUnknown()
	data.ProjectId = types.StringUnknown()
	data.RegisteredVia = types.StringUnknown()
	data.Registration = datasource_cloudconnect_v2_gcp_connection.NewRegistrationValueUnknown()
	data.Revision = types.StringUnknown()
	data.RoleId = types.StringUnknown()
	data.ScopeKind = types.StringUnknown()
	data.ServiceAccount = datasource_cloudconnect_v2_gcp_connection.NewServiceAccountValueUnknown()
}
