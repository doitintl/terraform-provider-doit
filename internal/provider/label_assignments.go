package provider

import (
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The resource uses a set and the data source preserves API order in a list.
func labelAssignmentAttrs(a models.LabelAssignmentObject) map[string]attr.Value {
	return map[string]attr.Value{
		"object_id":   types.StringValue(a.ObjectId),
		"object_type": types.StringValue(string(a.ObjectType)),
	}
}

// assignmentAttrTypes returns the attribute types for the assignment object.
func assignmentAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"object_id":   types.StringType,
		"object_type": types.StringType,
	}
}

// extractAssignments converts the Terraform set to a slice of assignmentObject.
func (r *labelAssignmentsResource) extractAssignments(set types.Set, diags *diag.Diagnostics) []assignmentObject {
	if set.IsNull() || set.IsUnknown() {
		return nil
	}

	var result []assignmentObject
	elements := set.Elements()
	for _, elem := range elements {
		obj, ok := elem.(types.Object)
		if !ok {
			diags.AddError("Invalid Assignment Element", fmt.Sprintf("Expected types.Object, got %T", elem))
			return nil
		}
		attrs := obj.Attributes()

		objID, ok := attrs["object_id"].(types.String)
		if !ok {
			diags.AddError("Invalid Assignment Element", fmt.Sprintf("Expected types.String for object_id, got %T", attrs["object_id"]))
			return nil
		}
		objType, ok := attrs["object_type"].(types.String)
		if !ok {
			diags.AddError("Invalid Assignment Element", fmt.Sprintf("Expected types.String for object_type, got %T", attrs["object_type"]))
			return nil
		}

		result = append(result, assignmentObject{
			ObjectId:   objID.ValueString(),
			ObjectType: objType.ValueString(),
		})
	}
	return result
}

// apiAssignmentsToSet maps API assignments to a Terraform set value.
func (r *labelAssignmentsResource) apiAssignmentsToSet(assignments *[]models.LabelAssignmentObject, diags *diag.Diagnostics) types.Set {
	elemType := types.ObjectType{AttrTypes: assignmentAttrTypes()}

	if assignments == nil || len(*assignments) == 0 {
		emptySet, d := types.SetValue(elemType, []attr.Value{})
		diags.Append(d...)
		return emptySet
	}

	vals := make([]attr.Value, 0, len(*assignments))
	for _, a := range *assignments {
		objVal, d := types.ObjectValue(assignmentAttrTypes(), labelAssignmentAttrs(a))
		diags.Append(d...)
		if diags.HasError() {
			return types.SetNull(elemType)
		}
		vals = append(vals, objVal)
	}

	setVal, d := types.SetValue(elemType, vals)
	diags.Append(d...)
	return setVal
}

// toAPIAssignments converts internal assignment objects to API types.
func toAPIAssignments(assignments []assignmentObject) []models.LabelAssignmentObject {
	result := make([]models.LabelAssignmentObject, len(assignments))
	for i, a := range assignments {
		result[i] = models.LabelAssignmentObject{
			ObjectId:   a.ObjectId,
			ObjectType: models.LabelAssignmentObjectObjectType(a.ObjectType),
		}
	}
	return result
}

// diffAssignments computes which assignments to add and remove.
func diffAssignments(old, updated []assignmentObject) (toAdd, toRemove []assignmentObject) {
	oldMap := make(map[assignmentObject]bool, len(old))
	for _, a := range old {
		oldMap[a] = true
	}

	updatedMap := make(map[assignmentObject]bool, len(updated))
	for _, a := range updated {
		updatedMap[a] = true
	}

	for _, a := range updated {
		if !oldMap[a] {
			toAdd = append(toAdd, a)
		}
	}

	for _, a := range old {
		if !updatedMap[a] {
			toRemove = append(toRemove, a)
		}
	}

	return toAdd, toRemove
}
