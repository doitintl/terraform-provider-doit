package provider

import (
	"math/big"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// Helpers shared by the Cloud Diagrams data sources (doit_cloud_diagrams_*).

// intPtrToInt64Ptr converts *int to *int64.
func intPtrToInt64Ptr(v *int) *int64 {
	if v == nil {
		return nil
	}
	return new(int64(*v))
}

// ssFloat32PtrToBigFloat converts a *float32 to a NumberValue via big.Float.
func ssFloat32PtrToBigFloat(v *float32) basetypes.NumberValue {
	if v == nil {
		return types.NumberNull()
	}
	return types.NumberValue(new(big.Float).SetFloat64(float64(*v)))
}

// The singular data source keeps its configured path IDs. Only set members
// expose the API's _id.
func mapCloudDiagramSnapshot(snapshot *models.CloudDiagramLayerSnapshot, data *cloudDiagramsSnapshotDataSourceModel) {
	data.CreatedAt = timePointerToString(&snapshot.CreatedAt)
	data.Name = types.StringPointerValue(snapshot.Name)
	data.PrevState = types.StringPointerValue(snapshot.PrevState)
}
