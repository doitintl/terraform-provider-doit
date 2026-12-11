package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_datahub_dataset"
)

// datahubModel wraps the generated model the way the resource embeds it.
func datahubModel(m resource_datahub_dataset.DatahubDatasetModel) datahubDatasetResourceModel {
	return datahubDatasetResourceModel{DatahubDatasetModel: m}
}

// TestMapDatahubDatasetToModel_AnomalyDetection maps every argument to a distinct
// value so that swapped positional arguments fail, and covers the three states of
// anomalyDetection.
func TestMapDatahubDatasetToModel_AnomalyDetection(t *testing.T) {
	records := int64(42)
	tests := []struct {
		name string
		in   *bool
		want types.Bool
	}{
		{"absent", nil, types.BoolNull()},
		{"true", new(true), types.BoolValue(true)},
		{"false", new(false), types.BoolValue(false)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var state datahubDatasetResourceModel
			name, description, displayName, logoName := "n", "d", "dn", "ln"
			updatedBy, lastUpdated := "ub", "lu"
			diags := mapDatahubDatasetToModel(t.Context(), datahubDatasetFields{
				Name: &name, Description: &description, DisplayName: &displayName, LogoName: &logoName,
				AnomalyDetection: tt.in, Records: &records, UpdatedBy: &updatedBy, LastUpdated: &lastUpdated,
			}, &state)
			if diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}

			if !state.AnomalyDetection.Equal(tt.want) {
				t.Errorf("AnomalyDetection = %v, want %v", state.AnomalyDetection, tt.want)
			}
			if state.Name.ValueString() != "n" || state.Description.ValueString() != "d" ||
				state.DisplayName.ValueString() != "dn" || state.LogoName.ValueString() != "ln" ||
				state.Records.ValueInt64() != 42 || state.UpdatedBy.ValueString() != "ub" ||
				state.LastUpdated.ValueString() != "lu" {
				t.Errorf("other attributes were mapped from the wrong arguments: %+v", state)
			}
		})
	}
}

func TestOverlayDatahubDatasetComputedFields_AnomalyDetection(t *testing.T) {
	tests := []struct {
		name string
		plan types.Bool
		api  *bool
		want types.Bool
	}{
		{"unknown resolves to the API value (create, attribute omitted)", types.BoolUnknown(), new(false), types.BoolValue(false)},
		{"known true plan is kept", types.BoolValue(true), new(false), types.BoolValue(true)},
		{"known false plan is kept", types.BoolValue(false), new(true), types.BoolValue(false)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := datahubModel(resource_datahub_dataset.DatahubDatasetModel{
				Name:             types.StringValue("n"),
				AnomalyDetection: tt.plan,
			})
			name := "n"
			if diags := overlayDatahubDatasetComputedFields(t.Context(), datahubDatasetFields{Name: &name, AnomalyDetection: tt.api}, &plan); diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			if !plan.AnomalyDetection.Equal(tt.want) {
				t.Errorf("AnomalyDetection = %v, want %v", plan.AnomalyDetection, tt.want)
			}
		})
	}
}

func TestDatahubDatasetToCreateRequest_AnomalyDetection(t *testing.T) {
	tests := []struct {
		name string
		plan types.Bool
		want *bool
	}{
		{"null is not sent", types.BoolNull(), nil},
		{"unknown is not sent", types.BoolUnknown(), nil},
		{"true is sent", types.BoolValue(true), new(true)},
		{"false is sent", types.BoolValue(false), new(false)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := datahubModel(resource_datahub_dataset.DatahubDatasetModel{
				Name:             types.StringValue("n"),
				AnomalyDetection: tt.plan,
			})
			assertOptionalBool(t, plan.toCreateRequest().AnomalyDetection, tt.want)
		})
	}
}

// TestDatahubDatasetToUpdateRequest_AnomalyDetection is the plan × state matrix:
// the field is sent only when a known plan differs from the stored value.
func TestDatahubDatasetToUpdateRequest_AnomalyDetection(t *testing.T) {
	plans := map[string]types.Bool{
		"null":    types.BoolNull(),
		"unknown": types.BoolUnknown(),
		"true":    types.BoolValue(true),
		"false":   types.BoolValue(false),
	}
	states := map[string]types.Bool{
		"null":  types.BoolNull(),
		"true":  types.BoolValue(true),
		"false": types.BoolValue(false),
	}
	want := map[[2]string]*bool{
		{"null", "null"}: nil, {"null", "true"}: nil, {"null", "false"}: nil,
		{"unknown", "null"}: nil, {"unknown", "true"}: nil, {"unknown", "false"}: nil,
		{"true", "null"}: new(true), {"true", "true"}: nil, {"true", "false"}: new(true),
		{"false", "null"}: new(false), {"false", "true"}: new(false), {"false", "false"}: nil,
	}
	for pn, pv := range plans {
		for sn, sv := range states {
			t.Run("plan_"+pn+"_state_"+sn, func(t *testing.T) {
				plan := datahubModel(resource_datahub_dataset.DatahubDatasetModel{AnomalyDetection: pv})
				state := datahubModel(resource_datahub_dataset.DatahubDatasetModel{AnomalyDetection: sv})
				assertOptionalBool(t, plan.toUpdateRequest(&state).AnomalyDetection, want[[2]string{pn, sn}])
			})
		}
	}
}

// TestDatahubDatasetToUpdateRequest_OtherFieldsUnaffected pins that a plan which
// does not change anomaly_detection still sends the other changed fields.
func TestDatahubDatasetToUpdateRequest_OtherFieldsUnaffected(t *testing.T) {
	plan := datahubModel(resource_datahub_dataset.DatahubDatasetModel{
		Description:      types.StringValue("new"),
		DisplayName:      types.StringValue("dn"),
		LogoName:         types.StringValue("aws"),
		AnomalyDetection: types.BoolValue(true),
	})
	state := datahubModel(resource_datahub_dataset.DatahubDatasetModel{AnomalyDetection: types.BoolValue(true)})

	got := plan.toUpdateRequest(&state)
	logo := models.UpdateDatahubDatasetRequestBodyLogoName("aws")
	want := models.UpdateDatahubDatasetRequestBody{
		Description: new("new"),
		DisplayName: new("dn"),
		LogoName:    &logo,
	}
	if got.AnomalyDetection != nil {
		t.Errorf("AnomalyDetection = %v, want nil", *got.AnomalyDetection)
	}
	if *got.Description != *want.Description || *got.DisplayName != *want.DisplayName || *got.LogoName != *want.LogoName {
		t.Errorf("request = %+v, want %+v", got, want)
	}
}

func assertOptionalBool(t *testing.T, got, want *bool) {
	t.Helper()
	switch {
	case got == nil && want == nil:
	case got == nil || want == nil:
		t.Errorf("got %v, want %v", derefBool(got), derefBool(want))
	case *got != *want:
		t.Errorf("got %v, want %v", *got, *want)
	}
}
