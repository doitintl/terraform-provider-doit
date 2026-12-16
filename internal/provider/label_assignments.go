package provider

import (
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The resource uses a set and the data source preserves API order in a list.
func labelAssignmentAttrs(a models.LabelAssignmentObject) map[string]attr.Value {
	return map[string]attr.Value{
		"object_id":   types.StringValue(a.ObjectId),
		"object_type": types.StringValue(string(a.ObjectType)),
	}
}
