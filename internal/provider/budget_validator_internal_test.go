package provider

import (
	"context"
	"testing"
	"time"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_budget"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestValidateBudgetStartPeriod(t *testing.T) {
	tests := []struct {
		name          string
		budgetType    string
		timeInterval  string
		startPeriod   time.Time
		expectedError bool
	}{
		{
			name:          "Fixed budget",
			budgetType:    "fixed",
			timeInterval:  "",
			startPeriod:   time.Now(),
			expectedError: false,
		},
		{
			name:          "Recurring Year Valid",
			budgetType:    "recurring",
			timeInterval:  "year",
			startPeriod:   time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			expectedError: false,
		},
		{
			name:          "Recurring Year Invalid",
			budgetType:    "recurring",
			timeInterval:  "year",
			startPeriod:   time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC),
			expectedError: true,
		},
		{
			name:          "Recurring Month Valid",
			budgetType:    "recurring",
			timeInterval:  "month",
			startPeriod:   time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC),
			expectedError: false,
		},
		{
			name:          "Recurring Month Invalid",
			budgetType:    "recurring",
			timeInterval:  "month",
			startPeriod:   time.Date(2025, 2, 1, 1, 0, 0, 0, time.UTC),
			expectedError: true,
		},
		{
			name:          "Recurring Quarter Valid",
			budgetType:    "recurring",
			timeInterval:  "quarter",
			startPeriod:   time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC), // Apr 1st is start of Q2
			expectedError: false,
		},
		{
			name:          "Recurring Quarter Invalid",
			budgetType:    "recurring",
			timeInterval:  "quarter",
			startPeriod:   time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC), // Feb 1st is not start of a quarter
			expectedError: true,
		},
		{
			name:          "Recurring Week Valid (Monday)",
			budgetType:    "recurring",
			timeInterval:  "week",
			startPeriod:   time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC), // Dec 1 2025 is Monday
			expectedError: false,
		},
		{
			name:          "Recurring Week Invalid (Tuesday)",
			budgetType:    "recurring",
			timeInterval:  "week",
			startPeriod:   time.Date(2025, 12, 2, 0, 0, 0, 0, time.UTC), // Dec 2 2025 is Tuesday
			expectedError: true,
		},
		{
			name:          "Recurring Day Valid",
			budgetType:    "recurring",
			timeInterval:  "day",
			startPeriod:   time.Date(2025, 12, 3, 0, 0, 0, 0, time.UTC),
			expectedError: false,
		},
		{
			name:          "Recurring Day Invalid",
			budgetType:    "recurring",
			timeInterval:  "day",
			startPeriod:   time.Date(2025, 12, 3, 0, 0, 1, 0, time.UTC),
			expectedError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateBudgetStartPeriod(tt.budgetType, tt.timeInterval, tt.startPeriod.UnixMilli())
			if (err != nil) != tt.expectedError {
				t.Errorf("validateBudgetStartPeriod() error = %v, expectedError %v", err, tt.expectedError)
			}
		})
	}
}

func TestValidateBudgetTimeInterval(t *testing.T) {
	tests := []struct {
		name          string
		timeInterval  string
		expectedError bool
	}{
		{
			name:          "Valid day",
			timeInterval:  "day",
			expectedError: false,
		},
		{
			name:          "Valid week",
			timeInterval:  "week",
			expectedError: false,
		},
		{
			name:          "Valid month",
			timeInterval:  "month",
			expectedError: false,
		},
		{
			name:          "Valid quarter",
			timeInterval:  "quarter",
			expectedError: false,
		},
		{
			name:          "Valid year",
			timeInterval:  "year",
			expectedError: false,
		},
		{
			name:          "Invalid interval",
			timeInterval:  "decade",
			expectedError: true,
		},
		{
			name:          "Empty interval",
			timeInterval:  "",
			expectedError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateBudgetTimeInterval(tt.timeInterval)
			if (err != nil) != tt.expectedError {
				t.Errorf("validateBudgetTimeInterval() error = %v, expectedError %v", err, tt.expectedError)
			}
		})
	}
}

func TestValidateBudgetEndPeriod(t *testing.T) {
	tests := []struct {
		name          string
		endPeriod     int64
		expectedError bool
	}{
		{
			name:          "Valid End Period",
			endPeriod:     1600000000000,
			expectedError: false,
		},
		{
			name:          "Invalid Magic Value",
			endPeriod:     2678400000,
			expectedError: true,
		},
	}

	v := budgetEndPeriodValidator{}
	ctx := t.Context()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := validator.Int64Request{
				ConfigValue: types.Int64Value(tt.endPeriod),
			}
			resp := &validator.Int64Response{}

			v.ValidateInt64(ctx, req, resp)

			if resp.Diagnostics.HasError() != tt.expectedError {
				t.Errorf("ValidateInt64() error = %v, expectedError %v", resp.Diagnostics.HasError(), tt.expectedError)
			}
		})
	}
}

func buildBudgetValidatorConfig(ctx context.Context, t *testing.T, values map[string]attr.Value) tfsdk.Config {
	t.Helper()

	budgetSchema := resource_budget.BudgetResourceSchema(ctx)
	schemaType := budgetSchema.Type().TerraformType(ctx)
	objectType, ok := schemaType.(tftypes.Object)
	if !ok {
		t.Fatalf("expected schema to be tftypes.Object, got %T", schemaType)
	}

	terraformValues := make(map[string]tftypes.Value, len(objectType.AttributeTypes))
	for name, attributeType := range objectType.AttributeTypes {
		terraformValues[name] = tftypes.NewValue(attributeType, nil)
	}
	for name, value := range values {
		terraformValue, err := value.ToTerraformValue(ctx)
		if err != nil {
			t.Fatalf("convert %s to Terraform value: %v", name, err)
		}
		terraformValues[name] = terraformValue
	}

	return tfsdk.Config{
		Schema: budgetSchema,
		Raw:    tftypes.NewValue(schemaType, terraformValues),
	}
}

func TestBudgetTypeEndPeriodValidator(t *testing.T) {
	tests := []struct {
		name        string
		budgetType  types.String
		endPeriod   types.Int64
		wantError   bool
		wantSummary string
	}{
		{name: "fixed with unknown end period is deferred", budgetType: types.StringValue("fixed"), endPeriod: types.Int64Unknown()},
		{name: "fixed with null end period fails", budgetType: types.StringValue("fixed"), endPeriod: types.Int64Null(), wantError: true, wantSummary: "Missing Required Attribute"},
		{name: "fixed with known end period passes", budgetType: types.StringValue("fixed"), endPeriod: types.Int64Value(1_800_000_000_000)},
		{name: "recurring with unknown end period is deferred", budgetType: types.StringValue("recurring"), endPeriod: types.Int64Unknown()},
		{name: "recurring with null end period passes", budgetType: types.StringValue("recurring"), endPeriod: types.Int64Null()},
		{name: "recurring with known end period fails", budgetType: types.StringValue("recurring"), endPeriod: types.Int64Value(1_800_000_000_000), wantError: true, wantSummary: "Invalid Attribute Combination"},
		{name: "unknown budget type is deferred", budgetType: types.StringUnknown(), endPeriod: types.Int64Null()},
		{name: "unknown budget type with known period is deferred", budgetType: types.StringUnknown(), endPeriod: types.Int64Value(1_800_000_000_000)},
		{name: "null budget type with null period is deferred", budgetType: types.StringNull(), endPeriod: types.Int64Null()},
		{name: "null budget type with known period is deferred", budgetType: types.StringNull(), endPeriod: types.Int64Value(1_800_000_000_000)},
	}

	ctx := t.Context()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := buildBudgetValidatorConfig(ctx, t, map[string]attr.Value{
				"type":       tt.budgetType,
				"end_period": tt.endPeriod,
			})
			resp := &resource.ValidateConfigResponse{}
			budgetTypeEndPeriodValidator{}.ValidateResource(ctx, resource.ValidateConfigRequest{Config: config}, resp)

			if got := resp.Diagnostics.HasError(); got != tt.wantError {
				t.Fatalf("HasError() = %v, want %v (diagnostics: %v)", got, tt.wantError, resp.Diagnostics)
			}
			assertBudgetValidatorDiagnostics(t, resp.Diagnostics, tt.wantError, tt.wantSummary, path.Root("end_period"))
		})
	}
}

func assertBudgetValidatorDiagnostics(t *testing.T, diagnostics diag.Diagnostics, wantError bool, wantSummary string, wantPath path.Path) {
	t.Helper()
	wantCount := 0
	if wantError {
		wantCount = 1
	}
	if len(diagnostics) != wantCount {
		t.Fatalf("diagnostic count = %d, want %d: %v", len(diagnostics), wantCount, diagnostics)
	}
	if !wantError {
		return
	}
	diagnostic := diagnostics[0]
	if diagnostic.Severity() != diag.SeverityError {
		t.Errorf("severity = %s, want error", diagnostic.Severity())
	}
	if diagnostic.Summary() != wantSummary {
		t.Errorf("summary = %q, want %q", diagnostic.Summary(), wantSummary)
	}
	withPath, ok := diagnostic.(diag.DiagnosticWithPath)
	if !ok {
		t.Fatalf("diagnostic %T has no path", diagnostic)
	}
	if got := withPath.Path(); !got.Equal(wantPath) {
		t.Errorf("path = %s, want %s", got, wantPath)
	}
}

func newTestBudgetCollaborator(ctx context.Context, role attr.Value) resource_budget.CollaboratorsValue {
	return resource_budget.NewCollaboratorsValueMust(
		resource_budget.CollaboratorsValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"email": types.StringValue("collaborator@example.com"),
			"role":  role,
		},
	)
}

func TestBudgetCollaboratorsOwnerValidator(t *testing.T) {
	ctx := t.Context()
	elementType := resource_budget.CollaboratorsValue{}.Type(ctx)
	owner := newTestBudgetCollaborator(ctx, types.StringValue("owner"))
	viewer := newTestBudgetCollaborator(ctx, types.StringValue("viewer"))
	unknownRole := newTestBudgetCollaborator(ctx, types.StringUnknown())
	nullRole := newTestBudgetCollaborator(ctx, types.StringNull())
	unknownElement := resource_budget.NewCollaboratorsValueUnknown()
	nullElement := resource_budget.NewCollaboratorsValueNull()

	list := func(values ...attr.Value) types.List {
		return types.ListValueMust(elementType, values)
	}

	tests := []struct {
		name          string
		collaborators types.List
		wantError     bool
	}{
		{name: "unknown list is deferred", collaborators: types.ListUnknown(elementType)},
		{name: "unknown element without known owner is deferred", collaborators: list(unknownElement)},
		{name: "unknown role without known owner is deferred", collaborators: list(unknownRole)},
		{name: "unknown element with one known owner passes", collaborators: list(unknownElement, owner)},
		{name: "one known owner plus unknown role passes", collaborators: list(owner, unknownRole)},
		{name: "known viewers only fail", collaborators: list(viewer), wantError: true},
		{name: "null element with no owner fails", collaborators: list(nullElement), wantError: true},
		{name: "null role with no owner fails", collaborators: list(nullRole), wantError: true},
		{name: "empty list fails", collaborators: list(), wantError: true},
		// More than one owner is checked in ModifyPlan, against the stored list
		// (TestBudgetModifyPlanCollaboratorOwners).
		{name: "two known owners pass here", collaborators: list(owner, owner)},
		{name: "two known owners plus unknown role pass here", collaborators: list(owner, owner, unknownRole)},
		{name: "exactly one known owner passes", collaborators: list(owner)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := buildBudgetValidatorConfig(ctx, t, map[string]attr.Value{
				"collaborators": tt.collaborators,
			})
			resp := &resource.ValidateConfigResponse{}
			budgetCollaboratorsOwnerValidator{}.ValidateResource(ctx, resource.ValidateConfigRequest{Config: config}, resp)

			if got := resp.Diagnostics.HasError(); got != tt.wantError {
				t.Fatalf("HasError() = %v, want %v (diagnostics: %v)", got, tt.wantError, resp.Diagnostics)
			}
			assertBudgetValidatorDiagnostics(t, resp.Diagnostics, tt.wantError, "Exactly One Owner Required", path.Root("collaborators"))
		})
	}
}

// The API rejects a collaborator without a role ("invalid role"), although the
// schema marks role Optional+Computed. Omitting it must fail at plan time, and a
// role that is not known yet must be deferred.
func TestBudgetCollaboratorsRoleValidator(t *testing.T) {
	ctx := t.Context()
	elementType := resource_budget.CollaboratorsValue{}.Type(ctx)
	owner := newTestBudgetCollaborator(ctx, types.StringValue("owner"))
	viewer := newTestBudgetCollaborator(ctx, types.StringValue("viewer"))
	unknownRole := newTestBudgetCollaborator(ctx, types.StringUnknown())
	nullRole := newTestBudgetCollaborator(ctx, types.StringNull())

	list := func(values ...attr.Value) types.List {
		return types.ListValueMust(elementType, values)
	}

	tests := []struct {
		name          string
		collaborators types.List
		wantError     bool
	}{
		{name: "null list is skipped", collaborators: types.ListNull(elementType)},
		{name: "unknown list is deferred", collaborators: types.ListUnknown(elementType)},
		{name: "unknown element is deferred", collaborators: list(resource_budget.NewCollaboratorsValueUnknown())},
		{name: "unknown role is deferred", collaborators: list(owner, unknownRole)},
		{name: "all roles set passes", collaborators: list(owner, viewer)},
		{name: "null role fails", collaborators: list(owner, nullRole), wantError: true},
		{name: "null role listed first fails", collaborators: list(nullRole, owner), wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := buildBudgetValidatorConfig(ctx, t, map[string]attr.Value{
				"collaborators": tt.collaborators,
			})
			resp := &resource.ValidateConfigResponse{}
			budgetCollaboratorsRoleValidator{}.ValidateResource(ctx, resource.ValidateConfigRequest{Config: config}, resp)

			if got := resp.Diagnostics.HasError(); got != tt.wantError {
				t.Fatalf("HasError() = %v, want %v (diagnostics: %v)", got, tt.wantError, resp.Diagnostics)
			}
			wantPath := path.Root("collaborators").AtListIndex(1)
			if tt.name == "null role listed first fails" {
				wantPath = path.Root("collaborators").AtListIndex(0)
			}
			assertBudgetValidatorDiagnostics(t, resp.Diagnostics, tt.wantError, "Collaborator Role Required", wantPath.AtName("role"))
		})
	}
}

// ---------------------------------------------------------------------------
// TestBudgetScopeNAValidator — unknown element handling
// ---------------------------------------------------------------------------

// TestBudgetScopeNAValidator_UnknownElement reproduces the "Value Conversion
// Error" crash when a budget scope's values list contains an unknown element
// from a cross-resource reference (e.g. values = [doit_allocation.xxx.id]).
func TestBudgetScopeNAValidator_UnknownElement(t *testing.T) {
	ctx := t.Context()

	scopeVal, sDiags := resource_budget.NewScopesValue(
		resource_budget.ScopesValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"case_insensitive": types.BoolValue(false),
			"id":               types.StringValue("allocation_rule"),
			"include_null":     types.BoolValue(false),
			"inverse":          types.BoolNull(),
			"mode":             types.StringValue("is"),
			"type":             types.StringValue("allocation_rule"),
			"values": types.ListValueMust(types.StringType, []attr.Value{
				types.StringUnknown(), // simulates doit_allocation.xxx.id during plan
			}),
		},
	)
	if sDiags.HasError() {
		t.Fatalf("NewScopesValue: %v", sDiags)
	}

	valueLists := []types.List{scopeVal.Values}
	var diags diag.Diagnostics
	warnNASentinels(ctx, path.Root("scopes"), valueLists, &diags)

	if diags.HasError() {
		t.Fatalf("warnNASentinels crashed with budget scope unknown element: %v", diags)
	}
}

func TestBudgetAlertsLengthValidator(t *testing.T) {
	ctx := t.Context()
	schema := resource_budget.BudgetResourceSchema(ctx)
	schemaType := schema.Type().TerraformType(ctx)
	objType, ok := schemaType.(tftypes.Object)
	if !ok {
		t.Fatalf("expected schema to be tftypes.Object, got %T", schemaType)
	}
	alertsType := objType.AttributeTypes["alerts"]
	elemType := alertsType.(tftypes.List).ElementType

	alert := func() tftypes.Value {
		attrs := map[string]tftypes.Value{}
		for name, attrType := range elemType.(tftypes.Object).AttributeTypes {
			attrs[name] = tftypes.NewValue(attrType, nil)
		}
		return tftypes.NewValue(elemType, attrs)
	}
	alertsOf := func(n int) tftypes.Value {
		elems := make([]tftypes.Value, n)
		for i := range elems {
			elems[i] = alert()
		}
		return tftypes.NewValue(alertsType, elems)
	}

	tests := []struct {
		name          string
		alerts        tftypes.Value
		expectedError bool
	}{
		{"Null passes", tftypes.NewValue(alertsType, nil), false},
		{"Unknown passes", tftypes.NewValue(alertsType, tftypes.UnknownValue), false},
		{"Empty list passes", alertsOf(0), false},
		{"One alert passes", alertsOf(1), false},
		{"Three alerts pass", alertsOf(3), false},
		{"Four alerts fail", alertsOf(4), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attrValues := make(map[string]tftypes.Value, len(objType.AttributeTypes))
			for name, attrType := range objType.AttributeTypes {
				attrValues[name] = tftypes.NewValue(attrType, nil)
			}
			attrValues["alerts"] = tt.alerts

			req := resource.ValidateConfigRequest{Config: tfsdk.Config{
				Schema: schema,
				Raw:    tftypes.NewValue(schemaType, attrValues),
			}}
			resp := &resource.ValidateConfigResponse{}
			budgetAlertsLengthValidator{}.ValidateResource(ctx, req, resp)

			if resp.Diagnostics.HasError() != tt.expectedError {
				t.Errorf("expected error=%v, got diagnostics: %v", tt.expectedError, resp.Diagnostics)
			}
		})
	}
}

type testSlackChannelConfig struct {
	id         attr.Value
	customerID attr.Value
	workspace  attr.Value
	shared     attr.Value
}

func buildBudgetSlackConfig(ctx context.Context, t *testing.T, channels []testSlackChannelConfig) tfsdk.Config {
	t.Helper()
	schema := resource_budget.BudgetResourceSchema(ctx)

	var slackList types.List
	if channels == nil {
		slackList = types.ListNull(resource_budget.RecipientsSlackChannelsValue{}.Type(ctx))
	} else {
		elems := make([]attr.Value, len(channels))
		for i, ch := range channels {
			id := ch.id
			if id == nil {
				id = types.StringValue("channel-123")
			}
			customerID := ch.customerID
			if customerID == nil {
				customerID = types.StringNull()
			}
			workspace := ch.workspace
			if workspace == nil {
				workspace = types.StringNull()
			}
			shared := ch.shared
			if shared == nil {
				shared = types.BoolNull()
			}

			val, diags := resource_budget.NewRecipientsSlackChannelsValue(
				resource_budget.RecipientsSlackChannelsValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"id":          id,
					"customer_id": customerID,
					"workspace":   workspace,
					"shared":      shared,
					"name":        types.StringNull(),
					"type":        types.StringNull(),
				},
			)
			if diags.HasError() {
				t.Fatalf("NewRecipientsSlackChannelsValue: %v", diags)
			}
			elems[i] = val
		}

		var listDiags diag.Diagnostics
		slackList, listDiags = types.ListValueFrom(
			ctx,
			resource_budget.RecipientsSlackChannelsValue{}.Type(ctx),
			elems,
		)
		if listDiags.HasError() {
			t.Fatalf("ListValueFrom: %v", listDiags)
		}
	}

	schemaType := schema.Type().TerraformType(ctx)
	objType, ok := schemaType.(tftypes.Object)
	if !ok {
		t.Fatalf("expected schema to be tftypes.Object, got %T", schemaType)
	}

	attrValues := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	for name, attrType := range objType.AttributeTypes {
		attrValues[name] = tftypes.NewValue(attrType, nil)
	}

	slackTFValue, err := slackList.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("ToTerraformValue: %v", err)
	}
	attrValues["recipients_slack_channels"] = slackTFValue

	rawValue := tftypes.NewValue(schemaType, attrValues)
	return tfsdk.Config{
		Schema: schema,
		Raw:    rawValue,
	}
}

func TestBudgetSlackChannelsValidator(t *testing.T) {
	ctx := t.Context()

	tests := []struct {
		name          string
		channels      []testSlackChannelConfig
		expectedError bool
		errorCount    int
	}{
		{
			name:          "Null list passes",
			channels:      nil,
			expectedError: false,
		},
		{
			name:          "Empty list passes",
			channels:      []testSlackChannelConfig{},
			expectedError: false,
		},
		{
			name: "Shared is true without customer_id and workspace passes",
			channels: []testSlackChannelConfig{
				{
					id:         types.StringValue("C12345"),
					customerID: types.StringNull(),
					workspace:  types.StringNull(),
					shared:     types.BoolValue(true),
				},
			},
			expectedError: false,
		},
		{
			name: "Shared is true with customer_id and workspace passes",
			channels: []testSlackChannelConfig{
				{
					id:         types.StringValue("C12345"),
					customerID: types.StringValue("cust-1"),
					workspace:  types.StringValue("ws-1"),
					shared:     types.BoolValue(true),
				},
			},
			expectedError: false,
		},
		{
			name: "Shared is false with customer_id and workspace passes",
			channels: []testSlackChannelConfig{
				{
					id:         types.StringValue("C12345"),
					customerID: types.StringValue("cust-1"),
					workspace:  types.StringValue("ws-1"),
					shared:     types.BoolValue(false),
				},
			},
			expectedError: false,
		},
		{
			name: "Shared is false missing customer_id fails",
			channels: []testSlackChannelConfig{
				{
					id:         types.StringValue("C12345"),
					customerID: types.StringNull(),
					workspace:  types.StringValue("ws-1"),
					shared:     types.BoolValue(false),
				},
			},
			expectedError: true,
			errorCount:    1,
		},
		{
			name: "Shared is false missing workspace fails",
			channels: []testSlackChannelConfig{
				{
					id:         types.StringValue("C12345"),
					customerID: types.StringValue("cust-1"),
					workspace:  types.StringNull(),
					shared:     types.BoolValue(false),
				},
			},
			expectedError: true,
			errorCount:    1,
		},
		{
			name: "Shared is false missing both customer_id and workspace fails",
			channels: []testSlackChannelConfig{
				{
					id:         types.StringValue("C12345"),
					customerID: types.StringNull(),
					workspace:  types.StringNull(),
					shared:     types.BoolValue(false),
				},
			},
			expectedError: true,
			errorCount:    2,
		},
		{
			name: "Shared is false with empty strings fails",
			channels: []testSlackChannelConfig{
				{
					id:         types.StringValue("C12345"),
					customerID: types.StringValue(""),
					workspace:  types.StringValue(""),
					shared:     types.BoolValue(false),
				},
			},
			expectedError: true,
			errorCount:    2,
		},
		{
			name: "Shared is null (omitted) missing customer_id and workspace fails",
			channels: []testSlackChannelConfig{
				{
					id:         types.StringValue("C12345"),
					customerID: types.StringNull(),
					workspace:  types.StringNull(),
					shared:     types.BoolNull(),
				},
			},
			expectedError: true,
			errorCount:    2,
		},
		{
			name: "Shared is null (omitted) with customer_id and workspace passes",
			channels: []testSlackChannelConfig{
				{
					id:         types.StringValue("C12345"),
					customerID: types.StringValue("cust-1"),
					workspace:  types.StringValue("ws-1"),
					shared:     types.BoolNull(),
				},
			},
			expectedError: false,
		},
		{
			name: "Shared is unknown with null customer_id and workspace passes (deferred)",
			channels: []testSlackChannelConfig{
				{
					id:         types.StringValue("C12345"),
					customerID: types.StringNull(),
					workspace:  types.StringNull(),
					shared:     types.BoolUnknown(),
				},
			},
			expectedError: false,
		},
		{
			name: "Customer_id and workspace unknown pass (deferred)",
			channels: []testSlackChannelConfig{
				{
					id:         types.StringValue("C12345"),
					customerID: types.StringUnknown(),
					workspace:  types.StringUnknown(),
					shared:     types.BoolValue(false),
				},
			},
			expectedError: false,
		},
	}

	v := budgetSlackChannelsValidator{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := buildBudgetSlackConfig(ctx, t, tt.channels)
			req := resource.ValidateConfigRequest{Config: config}
			resp := &resource.ValidateConfigResponse{}

			v.ValidateResource(ctx, req, resp)

			if resp.Diagnostics.HasError() != tt.expectedError {
				t.Errorf("ValidateResource() hasError = %v, expectedError %v (diagnostics: %v)",
					resp.Diagnostics.HasError(), tt.expectedError, resp.Diagnostics)
			}
			if tt.errorCount > 0 && resp.Diagnostics.ErrorsCount() != tt.errorCount {
				t.Errorf("ValidateResource() errorCount = %d, expected %d (diagnostics: %v)",
					resp.Diagnostics.ErrorsCount(), tt.errorCount, resp.Diagnostics)
			}
		})
	}
}

func TestBudgetRecipientsMinLengthValidator(t *testing.T) {
	for _, tc := range []struct {
		name    string
		value   types.List
		invalid bool
	}{
		{"omitted", types.ListNull(types.StringType), false},
		{"unknown", types.ListUnknown(types.StringType), false},
		{"empty", testStrings(t), true},
		{"unknown recipient", stringList(t, types.StringUnknown()), false},
		{"configured", testStrings(t, "test@example.com"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := buildBudgetValidatorConfig(t.Context(), t, map[string]attr.Value{"recipients": tc.value})
			var resp resource.ValidateConfigResponse
			budgetRecipientsMinLengthValidator{}.ValidateResource(t.Context(), resource.ValidateConfigRequest{Config: cfg}, &resp)
			assertBudgetValidatorDiagnostics(t, resp.Diagnostics, tc.invalid, "Invalid Recipients Configuration", path.Root("recipients"))
		})
	}
}
