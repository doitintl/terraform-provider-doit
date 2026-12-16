package provider

import (
	"context"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_ps4c_commitment_policies"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_ps4c_commitment_policy"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// mapCommitmentPolicyDetailToModel maps a GetCommitmentPolicy API response onto
// the ps4c_commitment_policy data source model.
func mapCommitmentPolicyDetailToModel(ctx context.Context, apiResp *models.CommitmentPolicyDetail, data *ps4cCommitmentPolicyDataSourceModel) diag.Diagnostics {
	mapCommitmentPolicySummary(&models.CommitmentPolicy{
		BootstrapPercent:  apiResp.BootstrapPercent,
		Id:                apiResp.Id,
		IsBuiltIn:         apiResp.IsBuiltIn,
		LadderStepPercent: apiResp.LadderStepPercent,
		LookbackDays:      apiResp.LookbackDays,
		Name:              apiResp.Name,
		TargetCoverage:    apiResp.TargetCoverage,
	}, &data.Ps4cCommitmentPolicyModel)
	data.PolicyId = data.Id
	data.CreatedTime = nullableTimeToString(apiResp.CreatedTime)
	data.UpdatedTime = nullableTimeToString(apiResp.UpdatedTime)
	assignments, diags := mapCommitmentPolicyAssignmentsToList(ctx, apiResp.Assignments)
	data.Assignments = assignments
	return diags
}

// mapCommitmentPolicyAssignmentsToList converts a slice of CommitmentPolicyAssignment
// into a types.List of AssignmentsValue objects. Empty slices return an empty list, not null.
func mapCommitmentPolicyAssignmentsToList(ctx context.Context, assignments []models.CommitmentPolicyAssignment) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	elemType := datasource_ps4c_commitment_policy.AssignmentsValue{}.Type(ctx)
	attrTypes := datasource_ps4c_commitment_policy.AssignmentsValue{}.AttributeTypes(ctx)

	if len(assignments) == 0 {
		return types.ListValueMust(elemType, []attr.Value{}), diags
	}

	vals := make([]attr.Value, 0, len(assignments))
	for _, a := range assignments {
		var regionVal types.String
		if r := nullableToPointer(a.Region); r != nil {
			regionVal = types.StringValue(*r)
		} else {
			regionVal = types.StringNull()
		}

		attrs := map[string]attr.Value{
			"account_id": types.StringValue(a.AccountId),
			"cloud":      types.StringValue(string(a.Cloud)),
			"region":     regionVal,
			"service":    types.StringValue(string(a.Service)),
		}
		val, d := datasource_ps4c_commitment_policy.NewAssignmentsValue(attrTypes, attrs)
		diags.Append(d...)
		vals = append(vals, val)
	}

	list, d := types.ListValue(elemType, vals)
	diags.Append(d...)
	return list, diags
}

func mapCommitmentPolicySummary(item *models.CommitmentPolicy, data *datasource_ps4c_commitment_policy.Ps4cCommitmentPolicyModel) {
	data.Id = types.StringValue(item.Id)
	data.Name = types.StringValue(item.Name)
	data.IsBuiltIn = types.BoolValue(item.IsBuiltIn)
	data.TargetCoverage = float64Decimal(item.TargetCoverage)
	data.LookbackDays = types.Int64Value(int64(item.LookbackDays))
	data.LadderStepPercent = float64Decimal(item.LadderStepPercent)
	data.BootstrapPercent = float64Decimal(item.BootstrapPercent)
}

func mapCommitmentPoliciesToItemsList(ctx context.Context, items []models.CommitmentPolicy) (types.List, diag.Diagnostics) {
	return convertGeneratedList(ctx, items, datasource_ps4c_commitment_policies.ItemsValue{}.Type(ctx),
		schemaAttrTypes(datasource_ps4c_commitment_policy.Ps4cCommitmentPolicyDataSourceSchema(ctx).Attributes),
		func(ctx context.Context, item *models.CommitmentPolicy, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
			var data datasource_ps4c_commitment_policy.Ps4cCommitmentPolicyModel
			mapCommitmentPolicySummary(item, &data)
			data.Assignments = types.ListNull(datasource_ps4c_commitment_policy.AssignmentsValue{}.Type(ctx))
			return generatedModelTerraformValueWithout(ctx, data, attrTypes, "assignments", "created_time", "policy_id", "updated_time")
		})
}
