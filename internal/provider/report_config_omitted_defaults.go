package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/defaults"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_report"
)

// A report declared without a config block keeps its stored config: config is
// Optional+Computed and preserved on omission. Its leaves with a schema Default are
// the exception. The framework applies a Default wherever the configuration is null,
// below an omitted config block too, so a stored value that differs from the default
// (one set in the console) makes the plan differ from the state. The framework then
// plans config as unknown, the update request carries no config, the API keeps the
// stored value, and every later plan shows the same change again.
//
// planReportConfigDefaultsWhenConfigOmitted and reportConfigOmittedUpdateConfig make
// that change visible and apply it: the plan holds the stored config with the
// defaulted leaves reset, and the update sends only the keys that change. Which
// leaves have a default is read from the schema, so a new defaulted attribute needs
// no code here.

// planReportConfigDefaultsWhenConfigOmitted plans the stored config with every leaf
// that has a schema Default set to that default. It acts only when the configuration
// omits config, the framework planned config as unknown, and a stored defaulted leaf
// differs from its default. Every other plan is left to the framework.
//
// The planned metrics are empty, as the overlay plans them for an omitted config
// block (see overlayReportComputedFields): metrics are not configured, and the
// mirrored list in state would make every later plan differ.
func planReportConfigDefaultsWhenConfigOmitted(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	configPath := path.Root("config")

	var configured resource_report.ConfigValue
	diags := req.Config.GetAttribute(ctx, configPath, &configured)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if !configured.IsNull() {
		return
	}

	var planned resource_report.ConfigValue
	diags = resp.Plan.GetAttribute(ctx, configPath, &planned)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if !planned.IsUnknown() {
		return
	}

	configAttr, ok := req.Plan.Schema.GetAttributes()["config"].(schema.SingleNestedAttribute)
	if !ok {
		resp.Diagnostics.AddError("Internal Error", "The report schema has no config object. Please report this issue to the provider developers.")
		return
	}
	stored, _, err := tftypes.WalkAttributePath(req.State.Raw, tftypes.NewAttributePath().WithAttributeName("config"))
	if err != nil {
		resp.Diagnostics.AddError("Internal Error", fmt.Sprintf("Could not read the stored report config: %s", err))
		return
	}
	storedConfig, ok := stored.(tftypes.Value)
	if !ok || !isKnownNonNull(storedConfig) {
		return
	}

	reset, changed, err := resetToSchemaDefaults(ctx, configAttr.Attributes, storedConfig)
	if err != nil {
		resp.Diagnostics.AddError("Internal Error", fmt.Sprintf("Could not plan the report config defaults: %s", err))
		return
	}
	if !changed {
		return
	}
	reset, err = withEmptyList(reset, "metrics")
	if err != nil {
		resp.Diagnostics.AddError("Internal Error", fmt.Sprintf("Could not plan the report config metrics: %s", err))
		return
	}

	value, err := configAttr.GetType().ValueFromTerraform(ctx, reset)
	if err != nil {
		resp.Diagnostics.AddError("Internal Error", fmt.Sprintf("Could not convert the planned report config: %s", err))
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, configPath, value)...)
}

// resetToSchemaDefaults returns value with every known leaf that has a schema Default
// set to that default, walking single nested objects and the elements of nested
// lists. A null or unknown leaf, object or list is left as it is: the framework only
// applies defaults to values that exist. changed reports whether a leaf differed.
func resetToSchemaDefaults(ctx context.Context, attrs map[string]schema.Attribute, value tftypes.Value) (tftypes.Value, bool, error) {
	if !isKnownNonNull(value) {
		return value, false, nil
	}
	var fields map[string]tftypes.Value
	if err := asCopy(value, &fields); err != nil {
		return value, false, err
	}

	changed := false
	for name, attribute := range attrs {
		field, ok := fields[name]
		if !ok || !isKnownNonNull(field) {
			continue
		}

		var next tftypes.Value
		var fieldChanged bool
		var err error
		switch a := attribute.(type) {
		case schema.SingleNestedAttribute:
			next, fieldChanged, err = resetToSchemaDefaults(ctx, a.Attributes, field)
		case schema.ListNestedAttribute:
			next, fieldChanged, err = resetListElementsToSchemaDefaults(ctx, a.NestedObject.Attributes, field)
		case schema.SetNestedAttribute, schema.MapNestedAttribute:
			// The report config has no set or map of objects; their elements are
			// left as stored rather than guessed at.
			continue
		default:
			var defaultValue tftypes.Value
			var hasDefault bool
			defaultValue, hasDefault, err = schemaDefaultValue(ctx, attribute, field.Type())
			if err == nil && hasDefault && !field.Equal(defaultValue) {
				next, fieldChanged = defaultValue, true
			}
		}
		if err != nil {
			return value, false, fmt.Errorf("%s: %w", name, err)
		}
		if fieldChanged {
			fields[name] = next
			changed = true
		}
	}
	if !changed {
		return value, false, nil
	}
	return tftypes.NewValue(value.Type(), fields), true, nil
}

func resetListElementsToSchemaDefaults(ctx context.Context, attrs map[string]schema.Attribute, list tftypes.Value) (tftypes.Value, bool, error) {
	var elements []tftypes.Value
	if err := asCopy(list, &elements); err != nil {
		return list, false, err
	}
	changed := false
	for i, element := range elements {
		next, elementChanged, err := resetToSchemaDefaults(ctx, attrs, element)
		if err != nil {
			return list, false, fmt.Errorf("[%d]: %w", i, err)
		}
		if elementChanged {
			elements[i] = next
			changed = true
		}
	}
	if !changed {
		return list, false, nil
	}
	return tftypes.NewValue(list.Type(), elements), true, nil
}

// schemaDefaultValue returns the static default of a primitive attribute. The
// report schema only has static defaults, which ignore the request path.
func schemaDefaultValue(ctx context.Context, attribute schema.Attribute, typ tftypes.Type) (tftypes.Value, bool, error) {
	var value interface {
		ToTerraformValue(context.Context) (tftypes.Value, error)
	}
	var diags diag.Diagnostics
	switch a := attribute.(type) {
	case schema.BoolAttribute:
		if a.Default == nil {
			return tftypes.Value{}, false, nil
		}
		var resp defaults.BoolResponse
		a.Default.DefaultBool(ctx, defaults.BoolRequest{}, &resp)
		value, diags = resp.PlanValue, resp.Diagnostics
	case schema.StringAttribute:
		if a.Default == nil {
			return tftypes.Value{}, false, nil
		}
		var resp defaults.StringResponse
		a.Default.DefaultString(ctx, defaults.StringRequest{}, &resp)
		value, diags = resp.PlanValue, resp.Diagnostics
	case schema.Int64Attribute:
		if a.Default == nil {
			return tftypes.Value{}, false, nil
		}
		var resp defaults.Int64Response
		a.Default.DefaultInt64(ctx, defaults.Int64Request{}, &resp)
		value, diags = resp.PlanValue, resp.Diagnostics
	case schema.Float64Attribute:
		if a.Default == nil {
			return tftypes.Value{}, false, nil
		}
		var resp defaults.Float64Response
		a.Default.DefaultFloat64(ctx, defaults.Float64Request{}, &resp)
		value, diags = resp.PlanValue, resp.Diagnostics
	default:
		// Only bool, string, int64 and float64 attributes of the report config have
		// a default. Nested kinds are walked by resetToSchemaDefaults, and the other
		// primitive and collection kinds have none there, so they are skipped.
		return tftypes.Value{}, false, nil
	}
	if diags.HasError() {
		return tftypes.Value{}, false, fmt.Errorf("default: %v", diags)
	}
	tfValue, err := value.ToTerraformValue(ctx)
	if err != nil {
		return tftypes.Value{}, false, err
	}
	if !tfValue.Type().Equal(typ) {
		return tftypes.Value{}, false, fmt.Errorf("default has type %s, want %s", tfValue.Type(), typ)
	}
	return tfValue, true, nil
}

// withEmptyList returns object with the list attribute name set to an empty list.
func withEmptyList(object tftypes.Value, name string) (tftypes.Value, error) {
	var fields map[string]tftypes.Value
	if err := asCopy(object, &fields); err != nil {
		return object, err
	}
	field, ok := fields[name]
	if !ok {
		return object, fmt.Errorf("no attribute %q", name)
	}
	fields[name] = tftypes.NewValue(field.Type(), []tftypes.Value{})
	return tftypes.NewValue(object.Type(), fields), nil
}

// reportConfigOmittedUpdateConfig returns the config of an update request for a
// report declared without a config block, or nil to send none. The plan holds a
// known config there only when planReportConfigDefaultsWhenConfigOmitted (or a plan
// modifier) planned one, as the stored config with some values changed. Sending all
// of it would rewrite attributes the configuration never mentions, so only the
// top-level keys whose planned value differs from the stored one are sent. Keys the
// planned config leaves out (an empty metrics list) are not sent, and the PATCH keeps
// them.
//
// The stored dataSource is sent with every such request: the API resets the data
// source of a config PATCH without dataSource to the tenant default (see
// withStoredDataSource).
//
// ok is false when the configuration sets config: the request built from the plan
// is used as it is.
func reportConfigOmittedUpdateConfig(ctx context.Context, req resource.UpdateRequest, plan, state reportResourceModel) (config *models.ExternalConfigWrite, ok bool, diags diag.Diagnostics) {
	var configured resource_report.ConfigValue
	diags.Append(req.Config.GetAttribute(ctx, path.Root("config"), &configured)...)
	if diags.HasError() {
		return nil, false, diags
	}
	if !configured.IsNull() {
		return nil, false, diags
	}
	if plan.Config.IsNull() || plan.Config.IsUnknown() || state.Config.IsNull() || state.Config.IsUnknown() {
		return nil, true, diags
	}

	plannedFields, d := reportConfigWriteFields(ctx, plan.Config)
	diags.Append(d...)
	storedFields, d := reportConfigWriteFields(ctx, state.Config)
	diags.Append(d...)
	if diags.HasError() {
		return nil, true, diags
	}

	changed := map[string]json.RawMessage{}
	for key, planned := range plannedFields {
		if stored, ok := storedFields[key]; !ok || !bytes.Equal(planned, stored) {
			changed[key] = planned
		}
	}
	if len(changed) == 0 {
		return nil, true, diags
	}
	if dataSource, ok := storedFields["dataSource"]; ok {
		changed["dataSource"] = dataSource
	}

	raw, err := json.Marshal(changed)
	if err != nil {
		diags.AddError("Error building report config", fmt.Sprintf("Could not build the report config update: %s", err))
		return nil, true, diags
	}
	var write models.ExternalConfigWrite
	if err := json.Unmarshal(raw, &write); err != nil {
		diags.AddError("Error building report config", fmt.Sprintf("Could not build the report config update: %s", err))
		return nil, true, diags
	}
	return &write, true, diags
}

// reportConfigWriteFields returns the top-level keys of the write request for a
// config, each as its JSON encoding.
func reportConfigWriteFields(ctx context.Context, config resource_report.ConfigValue) (map[string]json.RawMessage, diag.Diagnostics) {
	write, diags := toExternalConfigWrite(ctx, config)
	if diags.HasError() || write == nil {
		return nil, diags
	}
	raw, err := json.Marshal(write)
	if err != nil {
		diags.AddError("Error building report config", fmt.Sprintf("Could not encode the report config: %s", err))
		return nil, diags
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		diags.AddError("Error building report config", fmt.Sprintf("Could not encode the report config: %s", err))
		return nil, diags
	}
	return fields, diags
}
