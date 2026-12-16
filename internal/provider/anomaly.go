package provider

import (
	"context"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_anomaly"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// anomalyFromDetail adapts the GET endpoint's distinct enum and allocation
// types. Customer feedback belongs only to the detail read.
func anomalyFromDetail(api *models.GetAnomaly200Response, id string) models.AnomalyItem {
	allocations := make([]models.AnomalyItemAllocationsItem, len(api.Allocations))
	for i, a := range api.Allocations {
		allocations[i] = models.AnomalyItemAllocationsItem(a)
	}
	var linked models.LinkedAnomalies
	if api.LinkedAnomalies != nil {
		linked = *api.LinkedAnomalies
	}
	return models.AnomalyItem{
		Acknowledged:         api.Acknowledged,
		AcknowledgedAt:       api.AcknowledgedAt,
		AcknowledgedBy:       api.AcknowledgedBy,
		ActualCost:           api.ActualCost,
		Allocations:          allocations,
		Attribution:          api.Attribution,
		BillingAccount:       api.BillingAccount,
		CostOfAnomaly:        api.CostOfAnomaly,
		DeactivationReason:   pointerToNullable((*models.AnomalyItemDeactivationReason)(nullableToPointer(api.DeactivationReason))),
		EndTime:              api.EndTime,
		EntityLabel:          api.EntityLabel,
		EntityName:           api.EntityName,
		ExpectedMaxCost:      api.ExpectedMaxCost,
		Id:                   &id,
		InitialNotifications: api.InitialNotifications,
		LinkedAnomalies:      linked,
		MonitorLevel:         models.AnomalyItemMonitorLevel(api.MonitorLevel),
		Notifications:        api.Notifications,
		Platform:             api.Platform,
		ProviderDisplayName:  api.ProviderDisplayName,
		ResourceData:         api.ResourceData,
		Scope:                api.Scope,
		ServiceName:          api.ServiceName,
		SeverityLevel:        api.SeverityLevel,
		StartTime:            api.StartTime,
		Status:               pointerToNullable((*models.AnomalyItemStatus)(nullableToPointer(api.Status))),
		TimeFrame:            api.TimeFrame,
		Top3SKUs:             api.Top3SKUs,
	}
}

func anomalyItemTerraformValue(ctx context.Context, api *models.AnomalyItem, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	var model datasource_anomaly.AnomalyModel
	diags := mapAnomalyToModel(ctx, api, &model)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, d := generatedModelTerraformValueWithout(ctx, model, attrTypes, "customer_feedback")
	diags.Append(d...)
	return tv, diags
}

func mapAnomalyToModel(ctx context.Context, anomaly *models.AnomalyItem, data *datasource_anomaly.AnomalyModel) diag.Diagnostics {
	data.Id = types.StringPointerValue(anomaly.Id)
	data.Acknowledged = types.BoolPointerValue(anomaly.Acknowledged)
	data.ActualCost = float64DecimalPointer(nullableToPointer(anomaly.ActualCost))
	data.Attribution = types.StringValue(anomaly.Attribution)
	data.BillingAccount = types.StringValue(anomaly.BillingAccount)
	data.CostOfAnomaly = float64Decimal(anomaly.CostOfAnomaly)
	data.ExpectedMaxCost = float64DecimalPointer(nullableToPointer(anomaly.ExpectedMaxCost))
	data.MonitorLevel = types.StringValue(string(anomaly.MonitorLevel))
	data.Scope = types.StringValue(anomaly.Scope)
	data.EntityLabel = types.StringPointerValue(anomaly.EntityLabel)
	data.EntityName = types.StringPointerValue(anomaly.EntityName)
	data.ProviderDisplayName = types.StringPointerValue(anomaly.ProviderDisplayName)
	data.ServiceName = types.StringValue(anomaly.ServiceName)
	data.StartTime = types.Int64Value(anomaly.StartTime)
	data.Platform = types.StringValue(anomaly.Platform)
	data.SeverityLevel = types.StringValue(anomaly.SeverityLevel)
	data.TimeFrame = types.StringValue(anomaly.TimeFrame)

	data.AcknowledgedAt = nullableTimeToString(anomaly.AcknowledgedAt)
	data.AcknowledgedBy = types.StringPointerValue(nullableToPointer(anomaly.AcknowledgedBy))
	data.EndTime = intPointerToInt64(nullableToPointer(anomaly.EndTime))
	data.Status = mapEnumPointerValue(nullableToPointer(anomaly.Status))
	data.DeactivationReason = mapEnumPointerValue(nullableToPointer(anomaly.DeactivationReason))
	linked, diags := mapStringList(ctx, &anomaly.LinkedAnomalies)
	data.LinkedAnomalies = linked

	resources, d := mapAnomalyResourceData(ctx, anomaly.ResourceData)
	diags.Append(d...)
	data.ResourceData = resources

	sku := datasource_anomaly.Top3skusValue{}
	skus, d := buildObjectList(sku.Type(ctx), sku.AttributeTypes(ctx), len(anomaly.Top3SKUs), func(i int) (map[string]attr.Value, diag.Diagnostics) {
		s := anomaly.Top3SKUs[i]
		return map[string]attr.Value{"cost": float64DecimalPointer(s.Cost), "name": types.StringPointerValue(s.Name)}, nil
	}, datasource_anomaly.NewTop3skusValue)
	diags.Append(d...)
	data.Top3skus = skus

	allocation := datasource_anomaly.AllocationsValue{}
	allocations, d := buildObjectList(allocation.Type(ctx), allocation.AttributeTypes(ctx), len(anomaly.Allocations), func(i int) (map[string]attr.Value, diag.Diagnostics) {
		a := anomaly.Allocations[i]
		return map[string]attr.Value{"id": types.StringValue(a.Id), "name": types.StringValue(a.Name)}, nil
	}, datasource_anomaly.NewAllocationsValue)
	diags.Append(d...)
	data.Allocations = allocations

	notification := datasource_anomaly.NotificationsValue{}
	notifications, d := buildObjectList(notification.Type(ctx), notification.AttributeTypes(ctx), len(anomaly.Notifications),
		anomalyNotificationAttrs(anomaly.Notifications), datasource_anomaly.NewNotificationsValue)
	diags.Append(d...)
	data.Notifications = notifications
	initial := datasource_anomaly.InitialNotificationsValue{}
	initialNotifications, d := buildObjectList(initial.Type(ctx), initial.AttributeTypes(ctx), len(anomaly.InitialNotifications),
		anomalyNotificationAttrs(anomaly.InitialNotifications), datasource_anomaly.NewInitialNotificationsValue)
	diags.Append(d...)
	data.InitialNotifications = initialNotifications
	return diags
}

func anomalyNotificationAttrs(events []models.NotificationEvent) func(int) (map[string]attr.Value, diag.Diagnostics) {
	return func(i int) (map[string]attr.Value, diag.Diagnostics) {
		return map[string]attr.Value{
			"channel":   types.StringValue(string(events[i].Channel)),
			"timestamp": timePointerToString(&events[i].Timestamp),
		}, nil
	}
}

func mapAnomalyResourceData(ctx context.Context, resources *models.AnomalyResourceArray) (types.List, diag.Diagnostics) {
	elem := datasource_anomaly.ResourceDataValue{}
	label := datasource_anomaly.LabelsValue{}
	rows := sliceFromPointer(resources)
	return buildObjectList(elem.Type(ctx), elem.AttributeTypes(ctx), len(rows), func(i int) (map[string]attr.Value, diag.Diagnostics) {
		rd := rows[i]
		labels := sliceFromPointer(rd.Labels)
		list, diags := buildObjectList(label.Type(ctx), label.AttributeTypes(ctx), len(labels), func(j int) (map[string]attr.Value, diag.Diagnostics) {
			l := labels[j]
			return map[string]attr.Value{
				"cost":  float64DecimalPointer(l.Cost),
				"key":   types.StringPointerValue(l.Key),
				"value": types.StringPointerValue(l.Value),
			}, nil
		}, datasource_anomaly.NewLabelsValue)
		return map[string]attr.Value{
			"cost":            float64DecimalPointer(rd.Cost),
			"labels":          list,
			"operation":       types.StringPointerValue(rd.Operation),
			"resource_id":     types.StringPointerValue(rd.ResourceId),
			"sku_description": types.StringPointerValue(rd.SkuDescription),
		}, diags
	}, datasource_anomaly.NewResourceDataValue)
}

func mapAnomalyCustomerFeedback(ctx context.Context, cf models.AnomalyCustomerFeedback, diagnostics *diag.Diagnostics) datasource_anomaly.CustomerFeedbackValue {
	var resolutionNoteVal datasource_anomaly.ResolutionNoteValue
	if cf.ResolutionNote != nil {
		var diags diag.Diagnostics
		resolutionNoteVal, diags = datasource_anomaly.NewResolutionNoteValue(
			datasource_anomaly.ResolutionNoteValue{}.AttributeTypes(ctx),
			map[string]attr.Value{
				"reason": types.StringValue(string(cf.ResolutionNote.Reason)),
			},
		)
		diagnostics.Append(diags...)
	} else {
		resolutionNoteVal = datasource_anomaly.NewResolutionNoteValueNull()
	}

	cfVal, diags := datasource_anomaly.NewCustomerFeedbackValue(
		datasource_anomaly.CustomerFeedbackValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"resolution":      mapEnumPointerValue(cf.Resolution),
			"resolution_note": resolutionNoteVal,
			"review_status":   types.StringValue(string(cf.ReviewStatus)),
			"updated_at":      timePointerToString(cf.UpdatedAt),
			"updated_by":      types.StringPointerValue(cf.UpdatedBy),
		},
	)
	diagnostics.Append(diags...)
	return cfVal
}
