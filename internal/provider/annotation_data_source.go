package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_annotation"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*annotationDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*annotationDataSource)(nil)

func NewAnnotationDataSource() datasource.DataSource {
	return &annotationDataSource{}
}

type (
	annotationDataSource struct {
		client *models.ClientWithResponses
	}
	annotationDataSourceModel struct {
		datasource_annotation.AnnotationModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

func (d *annotationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_annotation"
}

func (d *annotationDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_annotation.AnnotationDataSourceSchema(ctx)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *annotationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *annotationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data annotationDataSourceModel

	// Read Terraform configuration data into the model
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

	// If ID is unknown (depends on a resource not yet created), set all computed
	// attributes to unknown so consumers don't treat null as a real value during planning.
	if data.Id.IsUnknown() {
		data.Content = types.StringUnknown()
		data.Timestamp = types.StringUnknown()
		data.CreateTime = types.StringUnknown()
		data.UpdateTime = types.StringUnknown()
		data.Reports = types.ListUnknown(types.StringType)
		data.Labels = types.ListUnknown(datasource_annotation.LabelsValue{}.Type(ctx))
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	// Call API to get annotation
	annotationResp, err := d.client.GetAnnotationWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Annotation",
			"Could not read annotation ID "+data.Id.ValueString()+": "+err.Error(),
		)
		return
	}

	if annotationResp.StatusCode() != 200 {
		resp.Diagnostics.AddError(
			"Error Reading Annotation",
			fmt.Sprintf("Could not read annotation ID %s, status: %d, body: %s", data.Id.ValueString(), annotationResp.StatusCode(), string(annotationResp.Body)),
		)
		return
	}

	if annotationResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading Annotation",
			"Received empty response body for annotation ID "+data.Id.ValueString(),
		)
		return
	}

	mapped, diags := mapAnnotationDataSource(ctx, annotationResp.JSON200, timePointerToString)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.AnnotationModel = mapped
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
