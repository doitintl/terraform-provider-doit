package provider

import (
	"context"
	"fmt"
	"net/url"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_datahub_warehouse_integration"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = (*datahubWarehouseIntegrationResource)(nil)
	_ resource.ResourceWithConfigure   = (*datahubWarehouseIntegrationResource)(nil)
	_ resource.ResourceWithImportState = (*datahubWarehouseIntegrationResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*datahubWarehouseIntegrationResource)(nil)
)

type datahubWarehouseIntegrationResource struct{ client *modelsv2.ClientWithResponses }

func NewDatahubWarehouseIntegrationResource() resource.Resource {
	return &datahubWarehouseIntegrationResource{}
}

func (r *datahubWarehouseIntegrationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	clients, diags := resourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients != nil {
		r.client = clients.v2
	}
}

func (r *datahubWarehouseIntegrationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_datahub_warehouse_integration"
}

func (r *datahubWarehouseIntegrationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *datahubWarehouseIntegrationResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := resource_datahub_warehouse_integration.DatahubWarehouseIntegrationResourceSchema(ctx)
	if a, ok := s.Attributes["id"].(schema.StringAttribute); ok {
		a.PlanModifiers = append(a.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["id"] = a
	}
	if a, ok := s.Attributes["create_time"].(schema.StringAttribute); ok {
		a.PlanModifiers = append(a.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["create_time"] = a
	}
	if a, ok := s.Attributes["created_by"].(schema.StringAttribute); ok {
		a.PlanModifiers = append(a.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["created_by"] = a
	}
	for _, name := range []string{"warehouse_type", "dataset"} {
		if a, ok := s.Attributes[name].(schema.StringAttribute); ok {
			a.PlanModifiers = append(a.PlanModifiers, stringplanmodifier.RequiresReplace())
			s.Attributes[name] = a
		}
	}

	// Only a configured change to an API-defaulted source name replaces the integration.
	if b, ok := s.Attributes["bigquery"].(schema.SingleNestedAttribute); ok {
		validateWarehouseSourceStrings(b.Attributes)
		if project, ok := b.Attributes["project_id"].(schema.StringAttribute); ok {
			project.PlanModifiers = append(project.PlanModifiers, stringplanmodifier.RequiresReplace())
			b.Attributes["project_id"] = project
		}
		for _, name := range []string{"dataset", "view"} {
			if a, ok := b.Attributes[name].(schema.StringAttribute); ok {
				a.PlanModifiers = append(a.PlanModifiers, stringplanmodifier.RequiresReplaceIfConfigured())
				b.Attributes[name] = a
			}
		}
		for _, name := range []string{"billing_project_id", "connection_id", "location"} {
			if a, ok := b.Attributes[name].(schema.StringAttribute); ok {
				a.PlanModifiers = append(a.PlanModifiers, useNullForUnknownStringWhenConfigNull())
				b.Attributes[name] = a
			}
		}
		if a, ok := b.Attributes["max_bytes_billed"].(schema.Int64Attribute); ok {
			a.PlanModifiers = append(a.PlanModifiers, useNullForUnknownInt64WhenConfigNull())
			b.Attributes["max_bytes_billed"] = a
		}
		setAttributeDescriptions(b.Attributes, map[string]string{
			"project_id":         "GCP project ID containing the view. Changing it replaces the integration.",
			"billing_project_id": "Project billed for queries. Omit to bill `project_id`.",
			"connection_id":      "Cloud Connect connection ID. Omit to let DoiT select the unique healthy connection for `project_id` and `dataset`.",
		})
		s.Attributes["bigquery"] = b
	}
	if sf, ok := s.Attributes["snowflake"].(schema.SingleNestedAttribute); ok {
		validateWarehouseSourceStrings(sf.Attributes)
		for _, name := range []string{"org_id", "account_id"} {
			if a, ok := sf.Attributes[name].(schema.StringAttribute); ok {
				a.PlanModifiers = append(a.PlanModifiers, stringplanmodifier.RequiresReplace())
				sf.Attributes[name] = a
			}
		}
		for _, name := range []string{"database", "schema", "view"} {
			if a, ok := sf.Attributes[name].(schema.StringAttribute); ok {
				a.PlanModifiers = append(a.PlanModifiers, stringplanmodifier.RequiresReplaceIfConfigured())
				sf.Attributes[name] = a
			}
		}
		setAttributeDescriptions(sf.Attributes, map[string]string{
			"org_id":     "Snowflake organization identifier of an existing connection.",
			"account_id": "Snowflake account identifier of an existing connection.",
			"warehouse":  "Virtual warehouse for queries. Omission keeps the current value on update. Set `DOIT_WAREHOUSE` explicitly to restore the create default.",
		})
		s.Attributes["snowflake"] = sf
	}

	acknowledgeNotClearable(s, "bigquery.dataset", "bigquery.view", "snowflake.database", "snowflake.schema", "snowflake.view", "snowflake.warehouse")
	s.Description = "Manages scheduled ingestion from a BigQuery or Snowflake view into a DataHub dataset using the beta v2 API.\n\n" +
		"String values in `bigquery` and `snowflake` must have no leading or trailing whitespace.\n\n" +
		"Choose one source matching `warehouse_type`. BigQuery requires a healthy Cloud Connect connection for the source project and dataset with the `datahub-bigquery` feature. Snowflake requires a connected organization and account. Changing the source identity or target dataset replaces the integration. Omitted source names use the API defaults on creation and keep their stored values on update.\n\n" +
		"Creation starts the first run asynchronously. Check `last_run_status` and `last_error` after refresh to see whether ingestion succeeded. Destroying the integration leaves previously ingested events in DataHub.\n\n" +
		"If the source and target are already connected, use the `doit_datahub_warehouse_integrations` data source with the `dataset` filter to find the integration ID for import."
	s.MarkdownDescription = s.Description
	setAttributeDescriptions(s.Attributes, map[string]string{
		"warehouse_type":    "Source engine, either `bigquery` or `snowflake`. Changing it replaces the integration.",
		"dataset":           "Target DataHub dataset name. Changing it replaces the integration. Cloud provider and system dataset names are reserved.",
		"bigquery":          "Required for `warehouse_type = \"bigquery\"`. Changing the project, dataset or view replaces the integration. Removing any other setting clears that override.",
		"snowflake":         "Required for `warehouse_type = \"snowflake\"`. Only `warehouse` can change in place.",
		"status":            "Current integration status (`active`, `paused` or `disabled`). Pausing and resuming are managed outside Terraform.",
		"lookback_days":     "Maximum UTC days before today scanned on each run. Defaults to 3. Must satisfy `lookback_days * 24 > run_cadence_hours`.",
		"run_cadence_hours": "Minimum hours between scheduled runs. Defaults to 8.",
	})
	s.Attributes["timeouts"] = timeouts.Attributes(ctx, timeouts.Opts{Create: true, Read: true, Update: true, Delete: true})
	rejectNullCollectionElements(s.Attributes)
	resp.Schema = s
}

// The API trims every source string on write, which would cause drift on refresh.
func validateWarehouseSourceStrings(attrs map[string]schema.Attribute) {
	for name, attr := range attrs {
		if a, ok := attr.(schema.StringAttribute); ok {
			a.Validators = append(a.Validators, trimmedStringValidator{})
			attrs[name] = a
		}
	}
}

func (r *datahubWarehouseIntegrationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	requiresReplaceWhenCleared[resource_datahub_warehouse_integration.BigqueryValue](ctx, req, resp, path.Root("bigquery"))
	requiresReplaceWhenCleared[resource_datahub_warehouse_integration.SnowflakeValue](ctx, req, resp, path.Root("snowflake"))
	if resp.Diagnostics.HasError() {
		return
	}
	planVolatileAttributesUnknownOnUpdate(ctx, req, resp,
		path.Root("etag"),
		path.Root("update_time"),
		path.Root("status"),
		path.Root("last_dispatch_time"),
		path.Root("last_run_time"),
		path.Root("last_success_time"),
		path.Root("latest_data_time"),
		path.Root("last_run_status"),
		path.Root("last_error"),
		path.Root("last_error_code"),
		path.Root("last_rows_ingested"),
		path.Root("last_rows_skipped"),
		path.Root("last_rows_duplicate"),
		path.Root("last_batch_id"),
	)
}

func (r *datahubWarehouseIntegrationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan datahubWarehouseIntegrationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	timeout, diags := plan.Timeouts.Create(ctx, DefaultCreateTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	const summary = "Error Creating DataHub Warehouse Integration"
	result, err := r.client.CreateDatahubWarehouseIntegrationWithResponse(ctx,
		&modelsv2.CreateDatahubWarehouseIntegrationParams{IdempotencyKey: newIdempotencyKey()}, plan.toCreateRequest())
	if err != nil {
		detail := apiErrorDetail("Could not create DataHub warehouse integration", err)
		if problem, ok := problemFromError(err); ok && problem.Code == "datahub.duplicate_integration" {
			detail += fmt.Sprintf("\n\nFind the existing integration with the doit_datahub_warehouse_integrations data source using filter = %q, then run terraform import <resource address> <integration ID>.", "dataset:"+url.PathEscape(plan.Dataset.ValueString()))
		}
		resp.Diagnostics.AddError(summary, detail)
		return
	}
	if result.StatusCode() != 201 {
		resp.Diagnostics.AddError(summary, fmt.Sprintf("Could not create DataHub warehouse integration, status: %d, body: %s", result.StatusCode(), result.Body))
		return
	}
	if result.JSON201 == nil {
		resp.Diagnostics.AddError(summary, "Received an empty response for the created integration.")
		return
	}
	resp.Diagnostics.Append(overlayDatahubWarehouseIntegrationComputedFields(ctx, result.JSON201, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *datahubWarehouseIntegrationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state datahubWarehouseIntegrationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	timeout, diags := state.Timeouts.Read(ctx, DefaultReadTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	resp.Diagnostics.Append(r.populateState(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.Id.IsNull() {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *datahubWarehouseIntegrationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan datahubWarehouseIntegrationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	timeout, diags := plan.Timeouts.Update(ctx, DefaultUpdateTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var state datahubWarehouseIntegrationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	const summary = "Error Updating DataHub Warehouse Integration"
	id := state.Id.ValueString()
	patch := plan.toUpdateRequest(&state)
	var updated *modelsv2.WarehouseIntegration
	if patch == (modelsv2.WarehouseIntegrationUpdate{}) {
		// A timeout-only change still needs current telemetry and a concurrency check.
		current, found, d := r.get(ctx, id, summary)
		resp.Diagnostics.Append(d...)
		if d.HasError() {
			return
		}
		if !found {
			resp.Diagnostics.AddError(summary, "The integration no longer exists. Run terraform plan again.")
			return
		}
		if !types.StringPointerValue(current.Etag).Equal(state.Etag) {
			resp.Diagnostics.AddError(summary, warehouseIntegrationConflict)
			return
		}
		updated = current
	} else {
		result, err := r.client.UpdateDatahubWarehouseIntegrationWithApplicationMergePatchPlusJSONBodyWithResponse(ctx, id,
			&modelsv2.UpdateDatahubWarehouseIntegrationParams{
				IfMatch:        state.Etag.ValueString(),
				IdempotencyKey: newIdempotencyKey(),
			}, patch)
		if err != nil {
			resp.Diagnostics.AddError(summary, apiErrorDetail("Could not update DataHub warehouse integration "+id, err))
			return
		}
		if result.StatusCode() == 412 {
			resp.Diagnostics.AddError(summary, warehouseIntegrationConflict)
			return
		}
		if result.StatusCode() != 200 {
			resp.Diagnostics.AddError(summary, fmt.Sprintf("Could not update DataHub warehouse integration %s, status: %d, body: %s", id, result.StatusCode(), result.Body))
			return
		}
		if result.JSON200 == nil {
			resp.Diagnostics.AddError(summary, "Received an empty response for the updated integration.")
			return
		}
		updated = result.JSON200
	}
	resp.Diagnostics.Append(overlayDatahubWarehouseIntegrationComputedFields(ctx, updated, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

const warehouseIntegrationConflict = "The integration changed outside Terraform since the last refresh. Run terraform plan again to review the current configuration."

func (r *datahubWarehouseIntegrationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state datahubWarehouseIntegrationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	timeout, diags := state.Timeouts.Delete(ctx, DefaultDeleteTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	id := state.Id.ValueString()
	const summary = "Error Deleting DataHub Warehouse Integration"
	resp.Diagnostics.Append(deleteWithETagRetry(ctx, id, state.Etag.ValueString(), etagDelete{
		summary: summary,
		detail:  "Could not delete DataHub warehouse integration " + id,
		currentEtag: func(ctx context.Context, id string) (string, bool, diag.Diagnostics) {
			current, found, d := r.get(ctx, id, summary)
			if !found || d.HasError() {
				return "", false, d
			}
			if current.Etag == nil || *current.Etag == "" {
				d.AddError(summary, "Received no ETag for integration "+id)
				return "", false, d
			}
			return *current.Etag, true, d
		},
		deleteWith: func(ifMatch string) (etagDeleteResponse, error) {
			result, err := r.client.DeleteDatahubWarehouseIntegrationWithResponse(ctx, id,
				&modelsv2.DeleteDatahubWarehouseIntegrationParams{IfMatch: ifMatch, IdempotencyKey: newIdempotencyKey()})
			if err != nil {
				return etagDeleteResponse{}, err
			}
			return etagDeleteResponse{status: result.StatusCode(), body: result.Body}, nil
		},
	})...)
}
