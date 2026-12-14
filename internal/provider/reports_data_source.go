package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_reports"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*reportsDataSource)(nil)

func NewReportsDataSource() datasource.DataSource {
	return &reportsDataSource{}
}

type reportsDataSource struct {
	client *models.ClientWithResponses
}

type reportsDataSourceModel struct {
	datasource_reports.ReportsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *reportsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_reports"
}

func (d *reportsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_reports.ReportsDataSourceSchema(ctx)

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountPage, "")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *reportsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *reportsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data reportsDataSourceModel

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
		data.Reports = types.ListUnknown(datasource_reports.ReportsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}
	// Build query parameters
	params := &models.ListReportsParams{}
	if !data.Filter.IsNull() {
		params.Filter = new(data.Filter.ValueString())
	}
	if !data.NameContains.IsNull() {
		params.NameContains = new(data.NameContains.ValueString())
	}
	if !data.MinCreationTime.IsNull() {
		params.MinCreationTime = new(data.MinCreationTime.ValueString())
	}
	if !data.MaxCreationTime.IsNull() {
		params.MaxCreationTime = new(data.MaxCreationTime.ValueString())
	}

	if !data.MaxResults.IsNull() {
		params.MaxResults = new(data.MaxResults.ValueInt64())
	}

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountPage,
		func(pageToken *string) ([]models.Report, *string, *int64, bool) {
			params.PageToken = pageToken
			apiResp, err := d.client.ListReportsWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError(
					"Error Reading Reports",
					fmt.Sprintf("Unable to read reports: %v", err),
				)
				return nil, nil, nil, false
			}

			if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
				resp.Diagnostics.AddError(
					"Error Reading Reports",
					fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
				)
				return nil, nil, nil, false
			}

			result := apiResp.JSON200
			var items []models.Report
			if result.Reports != nil {
				items = *result.Reports
			}
			return items, result.PageToken, result.RowCount, true
		},
	)
	if !ok {
		return
	}
	allReports := res.items
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults

	// Map reports list
	if len(allReports) > 0 {
		reportVals := make([]datasource_reports.ReportsValue, 0, len(allReports))
		for _, report := range allReports {
			// Handle optional Type enum
			var typeVal types.String
			if report.Type != nil {
				typeVal = types.StringValue(string(*report.Type))
			} else {
				typeVal = types.StringNull()
			}

			reportVal, diags := datasource_reports.NewReportsValue(
				datasource_reports.ReportsValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"id":          types.StringPointerValue(report.Id),
					"report_name": types.StringPointerValue(report.ReportName),
					"owner":       types.StringPointerValue(report.Owner),
					"type":        typeVal,
					"create_time": types.Int64PointerValue(report.CreateTime),
					"update_time": types.Int64PointerValue(report.UpdateTime),
					"url_ui":      types.StringPointerValue(report.UrlUI),
					"labels":      mapReportLabels(ctx, report.Labels, &resp.Diagnostics),
				},
			)
			resp.Diagnostics.Append(diags...)
			reportVals = append(reportVals, reportVal)
		}

		reportList, diags := types.ListValueFrom(ctx, datasource_reports.ReportsValue{}.Type(ctx), reportVals)
		resp.Diagnostics.Append(diags...)
		data.Reports = reportList
	} else {
		emptyList, diags := types.ListValueFrom(ctx, datasource_reports.ReportsValue{}.Type(ctx), []datasource_reports.ReportsValue{})
		resp.Diagnostics.Append(diags...)
		data.Reports = emptyList
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// mapReportLabels converts a *[]LabelInfo from the API into a types.List of
// datasource_reports.LabelsValue. Returns an empty list when labels is nil.
func mapReportLabels(ctx context.Context, labels *[]models.LabelInfo, diags *diag.Diagnostics) types.List {
	elemType := datasource_reports.LabelsValue{}.Type(ctx)

	if labels != nil && len(*labels) > 0 {
		labelVals := make([]attr.Value, len(*labels))
		for i, l := range *labels {
			lVal, d := datasource_reports.NewLabelsValue(
				datasource_reports.LabelsValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"id":   types.StringValue(l.Id),
					"name": types.StringValue(l.Name),
				},
			)
			diags.Append(d...)
			labelVals[i] = lVal
		}
		labelList, d := types.ListValue(elemType, labelVals)
		diags.Append(d...)
		return labelList
	}

	emptyList, d := types.ListValueFrom(ctx, elemType, []datasource_reports.LabelsValue{})
	diags.Append(d...)
	return emptyList
}
