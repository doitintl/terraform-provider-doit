package provider

import (
	"context"
	"fmt"
	"maps"
	"time"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_billing_v2_aws_account"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Problem codes and details of the AWS billing API that the resource acts on,
// next to problemCodeBillingAccountBusy in billing_v2.go, which the billing
// APIs share. Checked on the onboarding test tenant on 2026-12-10.
const (
	// problemCodeBillingActivationFailed answers a readyToActivate create that
	// did not activate billing because of what DoiT found in AWS. The API
	// keeps the account with the error recorded, and replays the 422 for the
	// same Idempotency-Key; a create with a new key discovers again.
	problemCodeBillingActivationFailed = "onboarding.billing_activation_failed"

	// billingV2AwsExportVersionLegacy is the export_version of a legacy Cost
	// and Usage Report (CUR 1.0); 2.0 is a Data Export.
	billingV2AwsExportVersionLegacy = "1.0"
	// problemCodeBillingAccountAlreadyConnected refuses a create for an
	// account connected to another DoiT customer.
	problemCodeBillingAccountAlreadyConnected = "onboarding.billing_account_already_connected"
	// problemCodeBillingCustomerTypeUnsupported refuses every AWS billing
	// operation for resellers, their customers and shared payers.
	problemCodeBillingCustomerTypeUnsupported = "onboarding.billing_customer_type_unsupported"
	// problemCodeConflict with issue billingActive refuses a create that
	// differs from an account whose billing is active (another bucket, export
	// or readyToActivate value); with issue deleteRequired, one with another
	// readyToActivate value for an account still onboarding.
	problemCodeConflict           = "conflict"
	problemIssueBillingActive     = "billing_active"
	problemIssueDeleteRequired    = "delete_required"
	problemCodeDeleteBlockedByDep = "delete_blocked_by_dependencies"
)

// billingV2AwsAssetDiscoveryFailed is activation.assetDiscovery of a create
// that activated billing but could not start the discovery of the member
// accounts as DoiT assets. It does not undo the activation; the next
// scheduled discovery finds them.
const billingV2AwsAssetDiscoveryFailed = "failed"

// populateState fetches the account and maps it into state. On 404 it sets
// state.Id to null, so Read removes the resource.
func (r *billingV2AwsAccountResource) populateState(ctx context.Context, state *billingV2AwsAccountResourceModel) diag.Diagnostics {
	apiResp, found, diags := r.getAccount(ctx, state.Id.ValueString(), "Error Reading AWS Billing Account")
	if diags.HasError() {
		return diags
	}
	if !found {
		state.Id = types.StringNull()
		return diags
	}
	diags.Append(mapBillingV2AwsAccountToModel(ctx, apiResp, state)...)
	return diags
}

// getAccount fetches the account. found is false on 404.
func (r *billingV2AwsAccountResource) getAccount(ctx context.Context, id, summary string) (*modelsv2.AwsBillingAccount, bool, diag.Diagnostics) {
	var diags diag.Diagnostics

	getResp, err := r.client.GetAwsBillingAccountWithResponse(ctx, id, &modelsv2.GetAwsBillingAccountParams{})
	if err != nil {
		diags.AddError(summary, apiErrorDetail("Could not read the AWS billing account "+id, err))
		return nil, false, diags
	}
	if getResp.StatusCode() == 404 {
		return nil, false, diags
	}
	if getResp.StatusCode() != 200 {
		diags.AddError(summary, fmt.Sprintf("Could not read the AWS billing account %s, status: %d, body: %s",
			id, getResp.StatusCode(), string(getResp.Body)))
		return nil, false, diags
	}
	if getResp.JSON200 == nil {
		diags.AddError(summary, "Received an empty response body for the AWS billing account "+id)
		return nil, false, diags
	}
	return getResp.JSON200, true, diags
}

// mapBillingV2AwsAccountToModel maps the API response into the model. Used
// by populateState (Read, import) and as phase 1 of the overlay.
//
// activation is only in the response of a create, so it is mapped only when
// the response has it: Read keeps the value from create, and an import leaves
// it null.
func mapBillingV2AwsAccountToModel(ctx context.Context, apiResp *modelsv2.AwsBillingAccount, state *billingV2AwsAccountResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	state.Id = types.StringPointerValue(apiResp.Id)
	state.Etag = types.StringPointerValue(apiResp.Etag)
	state.AccountId = types.StringValue(apiResp.AccountId)
	state.S3bucket = types.StringPointerValue(nullableToPointer(apiResp.S3Bucket))
	state.ExportName = types.StringPointerValue(nullableToPointer(apiResp.ExportName))
	state.ExportVersion = types.StringPointerValue(nullableToPointer(apiResp.ExportVersion))
	state.ReadyToActivate = types.BoolValue(apiResp.ReadyToActivate)
	state.ActivateTime = timePointerToString(apiResp.ActivateTime)

	state.State = types.StringNull()
	if apiResp.State != nil {
		state.State = types.StringValue(string(*apiResp.State))
	}
	// next is null once billing is active. Its generated enum has a "<nil>"
	// member for the null of the spec's enum, so it is read through the
	// nullable, never compared with the enum.
	state.Next = types.StringNull()
	if next := nullableToPointer(apiResp.Next); next != nil {
		state.Next = types.StringValue(string(*next))
	}

	stack, d := mapBillingV2AwsStack(ctx, apiResp.Stack)
	diags.Append(d...)
	state.Stack = stack

	exports, d := mapBillingV2AwsExports(ctx, apiResp.Exports)
	diags.Append(d...)
	state.Exports = exports

	errs, d := mapBillingV2AwsErrors(ctx, apiResp.Errors)
	diags.Append(d...)
	state.Errors = errs

	if apiResp.Activation != nil {
		activation, d := resource_billing_v2_aws_account.NewActivationValue(
			resource_billing_v2_aws_account.ActivationValue{}.AttributeTypes(ctx),
			map[string]attr.Value{"asset_discovery": types.StringValue(apiResp.Activation.AssetDiscovery)},
		)
		diags.Append(d...)
		state.Activation = activation
	} else if state.Activation.IsUnknown() {
		state.Activation = resource_billing_v2_aws_account.NewActivationValueNull()
	}

	return diags
}

func mapBillingV2AwsStack(ctx context.Context, apiStack *modelsv2.AwsBillingStack) (resource_billing_v2_aws_account.StackValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	if apiStack == nil {
		return resource_billing_v2_aws_account.NewStackValueNull(), diags
	}
	stackParameters := apiStack.Parameters
	if stackParameters == nil {
		stackParameters = map[string]string{}
	}
	parameters, d := types.MapValueFrom(ctx, types.StringType, stackParameters)
	diags.Append(d...)
	if d.HasError() {
		return resource_billing_v2_aws_account.NewStackValueNull(), diags
	}
	v, d := resource_billing_v2_aws_account.NewStackValue(
		resource_billing_v2_aws_account.StackValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"parameters":       parameters,
			"quick_create_url": types.StringPointerValue(apiStack.QuickCreateUrl),
			"region":           types.StringValue(apiStack.Region),
			"role_name":        types.StringValue(apiStack.RoleName),
			"stack_name":       types.StringValue(apiStack.StackName),
			"state":            types.StringValue(string(apiStack.State)),
			"template_url":     types.StringValue(apiStack.TemplateUrl),
			"update_time":      timePointerToString(apiStack.UpdateTime),
		},
	)
	diags.Append(d...)
	return v, diags
}

// billingV2AwsExportsDescriptions replace the spec's text for the attributes
// of exports, which names the API fields, in the resource and the data
// sources.
var billingV2AwsExportsDescriptions = map[string]string{
	"invalid_items": "Exports in the bucket that failed validation in a discovery that also found valid ones, each with its " +
		"`validation_errors`. An export is in `items` or `invalid_items`, never both. A discovery that finds no valid export " +
		"records its validation failures in `errors` instead. Empty once billing is active.",
}

// mapBillingV2AwsExports maps exports, which is absent before the first
// discovery. items holds the valid exports and invalid_items the ones that
// failed validation; an absent list is empty.
func mapBillingV2AwsExports(ctx context.Context, apiExports *modelsv2.AwsBillingExports) (resource_billing_v2_aws_account.ExportsValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	if apiExports == nil {
		return resource_billing_v2_aws_account.NewExportsValueNull(), diags
	}

	itemList, d := mapBillingV2AwsExportList(ctx, apiExports.Items,
		resource_billing_v2_aws_account.ItemsType{AttrTypes: resource_billing_v2_aws_account.ItemsValue{}.AttributeTypes(ctx)},
		func(attrs map[string]attr.Value) (attr.Value, diag.Diagnostics) {
			return resource_billing_v2_aws_account.NewItemsValue(resource_billing_v2_aws_account.ItemsValue{}.AttributeTypes(ctx), attrs)
		})
	diags.Append(d...)
	invalidItemList, d := mapBillingV2AwsExportList(ctx, apiExports.InvalidItems,
		resource_billing_v2_aws_account.InvalidItemsType{AttrTypes: resource_billing_v2_aws_account.InvalidItemsValue{}.AttributeTypes(ctx)},
		func(attrs map[string]attr.Value) (attr.Value, diag.Diagnostics) {
			return resource_billing_v2_aws_account.NewInvalidItemsValue(resource_billing_v2_aws_account.InvalidItemsValue{}.AttributeTypes(ctx), attrs)
		})
	diags.Append(d...)
	if diags.HasError() {
		return resource_billing_v2_aws_account.NewExportsValueNull(), diags
	}

	v, d := resource_billing_v2_aws_account.NewExportsValue(
		resource_billing_v2_aws_account.ExportsValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"items":         itemList,
			"invalid_items": invalidItemList,
			"state":         types.StringValue(string(apiExports.State)),
		},
	)
	diags.Append(d...)
	return v, diags
}

// mapBillingV2AwsExportList maps a list of exports to a list of elemType,
// whose values newValue builds from an export's attributes. items and
// invalid_items have the same attributes but different generated types.
func mapBillingV2AwsExportList(
	ctx context.Context,
	exports []modelsv2.AwsBillingExport,
	elemType attr.Type,
	newValue func(map[string]attr.Value) (attr.Value, diag.Diagnostics),
) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	values := make([]attr.Value, 0, len(exports))
	for _, e := range exports {
		attrs, d := billingV2AwsExportAttributes(ctx, e)
		diags.Append(d...)
		if d.HasError() {
			return types.ListNull(elemType), diags
		}
		v, d := newValue(attrs)
		diags.Append(d...)
		if d.HasError() {
			return types.ListNull(elemType), diags
		}
		values = append(values, v)
	}
	list, d := types.ListValue(elemType, values)
	diags.Append(d...)
	return list, diags
}

// billingV2AwsExportAttributes returns the attributes of one export; absent
// validation errors are an empty list.
func billingV2AwsExportAttributes(ctx context.Context, e modelsv2.AwsBillingExport) (map[string]attr.Value, diag.Diagnostics) {
	validationErrors := e.ValidationErrors
	if validationErrors == nil {
		validationErrors = []string{}
	}
	errList, diags := types.ListValueFrom(ctx, types.StringType, validationErrors)
	return map[string]attr.Value{
		"bucket":            types.StringValue(e.Bucket),
		"format":            types.StringPointerValue(e.Format),
		"granularity":       types.StringPointerValue(e.Granularity),
		"id":                types.StringValue(e.Id),
		"name":              types.StringValue(e.Name),
		"path_prefix":       types.StringValue(e.PathPrefix),
		"selected":          types.BoolValue(e.Selected),
		"validation_errors": errList,
		"version":           types.StringValue(e.Version),
	}, diags
}

// mapBillingV2AwsErrors maps errors; an absent list is empty.
func mapBillingV2AwsErrors(ctx context.Context, apiErrors *[]modelsv2.AwsBillingStepError) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics

	errorType := resource_billing_v2_aws_account.ErrorsType{
		AttrTypes: resource_billing_v2_aws_account.ErrorsValue{}.AttributeTypes(ctx),
	}
	values := make([]attr.Value, 0)
	if apiErrors != nil {
		for _, e := range *apiErrors {
			v, d := resource_billing_v2_aws_account.NewErrorsValue(
				resource_billing_v2_aws_account.ErrorsValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"message":     types.StringValue(e.Message),
					"step":        types.StringValue(e.Step),
					"type":        types.StringValue(e.Type),
					"update_time": types.StringValue(e.UpdateTime.UTC().Format(time.RFC3339Nano)),
				},
			)
			diags.Append(d...)
			if d.HasError() {
				return types.ListNull(errorType), diags
			}
			values = append(values, v)
		}
	}
	list, d := types.ListValue(errorType, values)
	diags.Append(d...)
	return list, diags
}

// overlayBillingV2AwsAccountComputedFields reconciles the plan with the API
// response after Create and Update (plan-first overlay).
//
//   - account_id, s3bucket: Required → never touched.
//   - ready_to_activate: Optional+Computed with a Default → never touched.
//   - id, activation, etag, state, next, stack, exports, errors,
//     activate_time: Computed-only → always from the API (activation only when
//     the response has it, see mapBillingV2AwsAccountToModel).
//   - export_name, export_version: Optional+Computed → from the API when
//     unknown (export_version defaults to 2.0).
func overlayBillingV2AwsAccountComputedFields(ctx context.Context, apiResp *modelsv2.AwsBillingAccount, plan *billingV2AwsAccountResourceModel) diag.Diagnostics {
	// Phase 1: the fully resolved state.
	resolved := *plan
	diags := mapBillingV2AwsAccountToModel(ctx, apiResp, &resolved)
	if diags.HasError() {
		return diags
	}

	// Phase 2: Computed-only, always from the API. etag, state, next, stack,
	// exports, errors and activate_time have no plan modifier, so a plan that
	// writes (a create, or an update of timeouts) always plans them unknown.
	plan.Id = resolved.Id
	plan.Activation = resolved.Activation
	plan.Etag = resolved.Etag
	plan.State = resolved.State
	plan.Next = resolved.Next
	plan.Stack = resolved.Stack
	plan.Exports = resolved.Exports
	plan.Errors = resolved.Errors
	plan.ActivateTime = resolved.ActivateTime

	// Optional+Computed.
	if plan.ExportName.IsUnknown() {
		plan.ExportName = resolved.ExportName
	}
	if plan.ExportVersion.IsUnknown() {
		plan.ExportVersion = resolved.ExportVersion
	}

	return diags
}

// toCreateRequest builds the create body from the plan.
func (plan *billingV2AwsAccountResourceModel) toCreateRequest() modelsv2.AwsBillingAccountCreate {
	req := modelsv2.AwsBillingAccountCreate{
		AccountId:       plan.AccountId.ValueString(),
		S3Bucket:        plan.S3bucket.ValueString(),
		ReadyToActivate: plan.ReadyToActivate.ValueBoolPointer(),
	}
	if !plan.ExportName.IsUnknown() {
		req.ExportName = plan.ExportName.ValueStringPointer()
	}
	if !plan.ExportVersion.IsUnknown() {
		req.ExportVersion = plan.ExportVersion.ValueStringPointer()
	}
	return req
}

// billingV2AwsCreateHint returns what the user can do about a refused create,
// or "". exportVersion is the export_version of the request, nil when the
// configuration leaves it to the API, which then uses 2.0.
func billingV2AwsCreateHint(err error, accountID string, exportVersion *string) string {
	problem, ok := problemFromError(err)
	if !ok {
		return ""
	}
	issues := map[string]bool{}
	for _, d := range problem.Details {
		issues[d.Issue] = true
	}
	switch {
	case problem.Code == problemCodeBillingActivationFailed:
		hint := "\n\nDoiT kept the account with the error recorded in its errors; nothing was saved in Terraform state. " +
			"Fix the cause in AWS and apply again: the next apply discovers the exports again and activates billing."
		if issues["role_not_assumable"] || issues["insufficient_permissions"] {
			hint += " An IAM role or policy created in the same apply can take a while to propagate. " +
				"DoiT retries a role it cannot assume once, after 30 seconds."
		}
		// export_not_found: the named export is not among the valid exports
		// discovery found. Since doiteng/omni#75639, an export that is in the
		// bucket but fails validation while other exports there are valid
		// is kept in exports.invalidItems, and the problem's detail gives its
		// validation errors (apiErrorDetail prints it above the hint). When
		// no export in the bucket is valid, discovery fails with general at
		// export_refresh instead. The requirements are those of
		// validateSingleExport (CUR 2.0) and validateSingleCUR (legacy CUR
		// 1.0) in server/shared/billingonboarding/aws/aws_api.go.
		if issues["export_not_found"] {
			hint += " DoiT reports the export as not found when it is not in s3bucket, and when it is there but fails validation " +
				"while other exports there are valid: the error above then gives its validation errors, and exports.invalid_items " +
				"of the data source doit_billing_v2_aws_account lists it. "
			if exportVersion != nil && *exportVersion == billingV2AwsExportVersionLegacy {
				hint += "The Cost and Usage Report must write to s3bucket with time_unit HOURLY, format and compression " +
					"textORcsv with GZIP or Parquet with Parquet, and RESOURCES in additional_schema_elements."
			} else {
				hint += "The Data Export must write to s3bucket with a prefix, use a format and compression pair of " +
					"export.data_export.supported_formats of doit_billing_v2_aws_requirements, " +
					"and select every column of export.data_export.required_columns; " +
					"select export.data_export.recommended_columns, which includes them."
			}
		}
		return hint
	case problem.Code == problemCodeConflict && (issues[problemIssueBillingActive] || issues[problemIssueDeleteRequired]):
		return "\n\nThe account is onboarded already, with other settings. Nothing was saved in Terraform state; import it first:\n\n" +
			"  terraform import <resource address> " + accountID + "\n\n" +
			"The next plan then shows how the account differs from the configuration. To keep it as it is, make the configuration match it. " +
			"A different s3bucket, export or ready_to_activate replaces it: Terraform deletes the account's onboarding in DoiT, " +
			"which removes the DoiT assets of the payer and its member accounts and its billing connection, and onboards it again."
	case problem.Code == problemCodeBillingAccountAlreadyConnected:
		return "\n\nThe AWS account is connected to another DoiT customer. It has to be disconnected there first."
	}
	return billingV2AwsCustomerTypeHint(err)
}

// billingV2AwsCustomerTypeHint returns the hint for a customer that cannot
// use the AWS billing API at all, or "". Every AWS billing operation answers
// such a customer with 403 onboarding.billing_customer_type_unsupported.
func billingV2AwsCustomerTypeHint(err error) string {
	if problem, ok := problemFromError(err); ok && problem.Code == problemCodeBillingCustomerTypeUnsupported {
		return "\n\nResellers, their customers and shared payers onboard AWS billing in the DoiT console."
	}
	return ""
}

// billingV2AwsAccountAttrTypes returns the attribute types of the resource's
// generated schema (without timeouts, which Schema adds), the source shape of
// billingV2AwsAccountTerraformValue.
func billingV2AwsAccountAttrTypes(ctx context.Context) map[string]attr.Type {
	return schemaAttrTypes(resource_billing_v2_aws_account.BillingV2AwsAccountResourceSchema(ctx).Attributes)
}

// billingV2AwsAccountTerraformValue maps an account with the resource's
// mapper and returns its Terraform value without activation, the shape of the
// data sources' account: activation is only in the response of a create, so
// the data sources do not have it (see OpenAPI/v2/datasources.yml).
func billingV2AwsAccountTerraformValue(ctx context.Context, apiResp *modelsv2.AwsBillingAccount, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	var model billingV2AwsAccountResourceModel
	diags := mapBillingV2AwsAccountToModel(ctx, apiResp, &model)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}

	obj, d := types.ObjectValueFrom(ctx, attrTypes, model.BillingV2AwsAccountModel)
	diags.Append(d...)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}

	// Both maps are copies: attrTypes is shared by the items of a list.
	attrs := obj.Attributes()
	delete(attrs, "activation")
	withoutActivationTypes := maps.Clone(attrTypes)
	delete(withoutActivationTypes, "activation")
	withoutActivation, d := types.ObjectValue(withoutActivationTypes, attrs)
	diags.Append(d...)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, err := withoutActivation.ToTerraformValue(ctx)
	if err != nil {
		diags.AddError("Error Converting Value", fmt.Sprintf("Could not convert the AWS billing account to a Terraform value: %v", err))
	}
	return tv, diags
}
