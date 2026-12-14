package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_service_quotas"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/float64validator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*serviceQuotasDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*serviceQuotasDataSource)(nil)

func NewServiceQuotasDataSource() datasource.DataSource {
	return &serviceQuotasDataSource{}
}

type serviceQuotasDataSource struct {
	client *models.ClientWithResponses
}

type serviceQuotasDataSourceModel struct {
	datasource_service_quotas.ServiceQuotasModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *serviceQuotasDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service_quotas"
}

func (d *serviceQuotasDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *serviceQuotasDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_service_quotas.ServiceQuotasDataSourceSchema(ctx)

	// The generator does not propagate the OpenAPI minimum/maximum bounds for
	// float64 query parameters (unlike int64, which gets int64validator.Between).
	// Add the bound here so invalid values are rejected at plan time instead of
	// reaching the API as an HTTP 400.
	if minUtilAttr, ok := s.Attributes["min_utilization_percent"].(schema.Float64Attribute); ok {
		minUtilAttr.Validators = append(minUtilAttr.Validators, float64validator.Between(0, 100))
		s.Attributes["min_utilization_percent"] = minUtilAttr
	}

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountTotal, "")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *serviceQuotasDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data serviceQuotasDataSourceModel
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

	// The results are not yet known. page_token is one of them in every mode:
	// a read replaces it with the next page's token, or null. The inputs stay
	// as configured.
	if !req.Config.Raw.IsFullyKnown() {
		data.Items = types.ListUnknown(datasource_service_quotas.ItemsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	// Build query parameters from user-provided filter fields
	params := &models.ListServiceQuotasParams{}
	if !data.CloudProvider.IsNull() {
		params.CloudProvider = new(models.ListServiceQuotasParamsCloudProvider(data.CloudProvider.ValueString()))
	}
	if !data.MinUtilizationPercent.IsNull() {
		params.MinUtilizationPercent = new(data.MinUtilizationPercent.ValueFloat64())
	}

	if !data.MaxResults.IsNull() {
		params.MaxResults = new(int32(data.MaxResults.ValueInt64())) //nolint:gosec // G115: bounded to [1,200] by int64validator.Between in the generated schema
	}

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountTotal,
		func(pageToken *string) ([]models.ServiceQuota, *string, *int64, bool) {
			params.PageToken = pageToken
			apiResp, err := d.client.ListServiceQuotasWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError(
					"Error Reading Service Quotas",
					fmt.Sprintf("Unable to read service quotas: %v", err),
				)
				return nil, nil, nil, false
			}
			if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
				resp.Diagnostics.AddError(
					"Error Reading Service Quotas",
					fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
				)
				return nil, nil, nil, false
			}

			result := apiResp.JSON200
			return result.Items, result.PageToken, &result.RowCount, true
		},
	)
	if !ok {
		return
	}
	allQuotas := res.items
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults

	// Map service quotas to the Terraform model
	resp.Diagnostics.Append(mapServiceQuotasToModel(ctx, allQuotas, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// mapServiceQuotasToModel maps a slice of ServiceQuota to the list model's Items field.
func mapServiceQuotasToModel(ctx context.Context, quotas []models.ServiceQuota, data *serviceQuotasDataSourceModel) (diags diag.Diagnostics) {
	if len(quotas) == 0 {
		emptyList, d := types.ListValueFrom(ctx, datasource_service_quotas.ItemsValue{}.Type(ctx), []datasource_service_quotas.ItemsValue{})
		diags.Append(d...)
		data.Items = emptyList
		return diags
	}

	itemVals := make([]datasource_service_quotas.ItemsValue, 0, len(quotas))
	for _, quota := range quotas {
		val, d := mapServiceQuotaToItemsValue(ctx, quota)
		diags.Append(d...)
		if diags.HasError() {
			return diags
		}
		itemVals = append(itemVals, val)
	}

	itemsList, d := types.ListValueFrom(ctx, datasource_service_quotas.ItemsValue{}.Type(ctx), itemVals)
	diags.Append(d...)
	data.Items = itemsList
	return diags
}

// mapServiceQuotaToItemsValue maps a single ServiceQuota to the generated ItemsValue type.
func mapServiceQuotaToItemsValue(ctx context.Context, quota models.ServiceQuota) (datasource_service_quotas.ItemsValue, diag.Diagnostics) {
	var diags diag.Diagnostics

	resourceVal, d := datasource_service_quotas.NewResourceValue(
		datasource_service_quotas.ResourceValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"id":   types.StringValue(quota.Resource.Id),
			"name": types.StringPointerValue(quota.Resource.Name),
			"type": types.StringValue(string(quota.Resource.Type)),
		},
	)
	diags.Append(d...)

	itemVal, d := datasource_service_quotas.NewItemsValue(
		datasource_service_quotas.ItemsValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"cloud_provider":      types.StringValue(string(quota.CloudProvider)),
			"limit":               float64Decimal(quota.Limit),
			"observed_at":         types.StringValue(quota.ObservedAt.UTC().Format(time.RFC3339Nano)),
			"quota":               types.StringValue(quota.Quota),
			"region":              types.StringPointerValue(quota.Region),
			"resource":            resourceVal,
			"service":             types.StringValue(quota.Service),
			"status":              types.StringValue(string(quota.Status)),
			"usage":               float64Decimal(quota.Usage),
			"utilization_percent": float64Decimal(quota.UtilizationPercent),
		},
	)
	diags.Append(d...)

	return itemVal, diags
}
