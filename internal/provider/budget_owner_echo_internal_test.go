package provider

import (
	"maps"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_budget"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// TestOmitUnchangedBudgetUpdateParts covers which permission-checked parts an
// update sends. The API authorizes collaborators and public per caller, so an
// unchanged part is left out; a changed one is sent as planned.
func TestOmitUnchangedBudgetUpdateParts(t *testing.T) {
	ctx := t.Context()
	elementType := resource_budget.CollaboratorsValue{}.Type(ctx)
	collab := func(email, role string) attr.Value {
		return budgetCollaboratorValue(ctx, types.StringValue(email), types.StringValue(role))
	}
	list := func(values ...attr.Value) types.List { return types.ListValueMust(elementType, values) }

	ownerEditor := list(collab("o@example.com", "owner"), collab("e@example.com", "editor"))
	editorOwner := list(collab("e@example.com", "editor"), collab("o@example.com", "owner"))
	ownerViewer := list(collab("o@example.com", "owner"), collab("e@example.com", "viewer"))
	twoOwners := list(collab("o@example.com", "owner"), collab("e@example.com", "owner"))

	tests := []struct {
		name                       string
		planCollabs, stateCollabs  types.List
		planPublic, statePublic    types.String
		wantCollaborators, wantPub bool
	}{
		{"both unchanged", ownerEditor, ownerEditor, types.StringValue("editor"), types.StringValue("editor"), false, false},
		{"collaborators reordered", editorOwner, ownerEditor, types.StringValue("editor"), types.StringValue("editor"), true, false},
		{"collaborator role changed", ownerViewer, ownerEditor, types.StringValue("editor"), types.StringValue("editor"), true, false},
		{"collaborator removed", list(collab("o@example.com", "owner")), ownerEditor, types.StringValue("editor"), types.StringValue("editor"), true, false},
		{"legacy two owners unchanged", twoOwners, twoOwners, types.StringValue("owner"), types.StringValue("owner"), false, false},
		{"public changed", ownerEditor, ownerEditor, types.StringValue("viewer"), types.StringValue("editor"), false, true},
		{"public set on a budget without one", ownerEditor, ownerEditor, types.StringValue("viewer"), types.StringNull(), false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sentCollabs := []models.Collaborator{{Email: new("x@example.com"), Role: new(models.CollaboratorRole("owner"))}}
			req := models.BudgetUpdateRequest{
				Collaborators: &sentCollabs,
				Public:        new(models.BudgetUpdateRequestPublic("editor")),
			}
			plan := &budgetResourceModel{Collaborators: tt.planCollabs, Public: tt.planPublic}
			state := &budgetResourceModel{Collaborators: tt.stateCollabs, Public: tt.statePublic}

			omitUnchangedBudgetUpdateParts(&req, plan, state)

			if got := req.Collaborators != nil; got != tt.wantCollaborators {
				t.Errorf("collaborators sent = %v, want %v", got, tt.wantCollaborators)
			}
			if got := req.Public != nil; got != tt.wantPub {
				t.Errorf("public sent = %v, want %v", got, tt.wantPub)
			}
		})
	}

	// An unknown plan value is already left out by toUpdateRequest; the helper
	// must not bring it back.
	t.Run("unknown plan values stay out", func(t *testing.T) {
		req := models.BudgetUpdateRequest{}
		plan := &budgetResourceModel{Collaborators: types.ListUnknown(elementType), Public: types.StringUnknown()}
		state := &budgetResourceModel{Collaborators: ownerEditor, Public: types.StringValue("editor")}
		omitUnchangedBudgetUpdateParts(&req, plan, state)
		if req.Collaborators != nil || req.Public != nil {
			t.Errorf("unknown plan values must not be sent: collaborators=%v public=%v", req.Collaborators, req.Public)
		}
	})
}

var (
	errLegacyPublic   = wantBudgetDiag{path.Root("public"), "Invalid Budget Public Access"}
	errTooManyOwners  = wantBudgetDiag{path.Root("collaborators"), "Exactly One Owner Required"}
	ownerEchoBaseline = map[string]attr.Value{
		"name":              types.StringValue("budget"),
		"type":              types.StringValue("recurring"),
		"start_period":      types.Int64Value(1759276800000),
		"time_interval":     types.StringValue("month"),
		"amount":            types.Float64Value(100),
		"allow_growth":      types.BoolValue(false),
		"growth_per_period": types.Float64Value(0),
		"use_prev_spend":    types.BoolValue(false),
	}
)

// runBudgetOwnerEchoModifyPlan runs ModifyPlan with framework-shaped inputs:
// the plan is the baseline plus plan, the configuration is the plan with
// config overriding it (an omitted Optional+Computed value is null in the
// configuration), and the state is the baseline plus stored (null on create).
func runBudgetOwnerEchoModifyPlan(t *testing.T, create bool, config, plan, stored map[string]attr.Value) *resource.ModifyPlanResponse {
	t.Helper()
	ctx := t.Context()

	planValues := maps.Clone(ownerEchoBaseline)
	maps.Copy(planValues, plan)
	planned := buildBudgetValidatorConfig(ctx, t, planValues)

	configValues := maps.Clone(planValues)
	maps.Copy(configValues, config)
	cfg := buildBudgetValidatorConfig(ctx, t, configValues)

	storedValues := maps.Clone(ownerEchoBaseline)
	maps.Copy(storedValues, stored)
	stateRaw := buildBudgetValidatorConfig(ctx, t, storedValues).Raw
	if create {
		stateRaw = tftypes.NewValue(cfg.Raw.Type(), nil)
	}

	resp := &resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: cfg.Schema, Raw: planned.Raw.Copy()}}
	(&budgetResource{}).ModifyPlan(ctx, resource.ModifyPlanRequest{
		Config: cfg,
		State:  tfsdk.State{Schema: cfg.Schema, Raw: stateRaw},
		Plan:   tfsdk.Plan{Schema: cfg.Schema, Raw: planned.Raw},
	}, resp)
	return resp
}

// TestBudgetModifyPlanLegacyPublic covers public = "owner": the API accepts it
// only as an exact echo of a stored legacy value (omni#75520).
func TestBudgetModifyPlanLegacyPublic(t *testing.T) {
	str := types.StringValue

	tests := []struct {
		name   string
		create bool
		config map[string]attr.Value // configuration values that differ from the plan
		plan   map[string]attr.Value
		stored map[string]attr.Value
		want   []wantBudgetDiag
	}{
		{"create with owner", true, nil, map[string]attr.Value{"public": str("owner")}, nil, []wantBudgetDiag{errLegacyPublic}},
		{"create with editor", true, nil, map[string]attr.Value{"public": str("editor")}, nil, nil},
		{"create with unknown", true, nil, map[string]attr.Value{"public": types.StringUnknown()}, nil, nil},

		{"stored owner kept", false, nil, map[string]attr.Value{"public": str("owner")}, map[string]attr.Value{"public": str("owner")}, nil},
		{"stored owner, omitted, nothing else changes", false, map[string]attr.Value{"public": types.StringNull()},
			map[string]attr.Value{"public": str("owner")}, map[string]attr.Value{"public": str("owner")}, nil},
		{"stored owner, omitted, another change", false, map[string]attr.Value{"public": types.StringNull()},
			map[string]attr.Value{"public": types.StringUnknown(), "name": str("renamed")}, map[string]attr.Value{"public": str("owner")}, nil},
		{"stored owner replaced by viewer", false, nil, map[string]attr.Value{"public": str("viewer")}, map[string]attr.Value{"public": str("owner")}, nil},
		{"stored editor changed to owner", false, nil, map[string]attr.Value{"public": str("owner")}, map[string]attr.Value{"public": str("editor")}, []wantBudgetDiag{errLegacyPublic}},
		{"stored empty (read as null) changed to owner", false, nil, map[string]attr.Value{"public": str("owner")}, map[string]attr.Value{"public": types.StringNull()}, []wantBudgetDiag{errLegacyPublic}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := runBudgetOwnerEchoModifyPlan(t, tt.create, tt.config, tt.plan, tt.stored)
			assertBudgetDiagnostics(t, resp.Diagnostics, tt.want)
		})
	}
}

// TestBudgetModifyPlanCollaboratorOwners covers collaborators lists with more
// than one owner: the API rejects them (omni#75520) except as an exact echo of
// a stored legacy list, in order.
func TestBudgetModifyPlanCollaboratorOwners(t *testing.T) {
	ctx := t.Context()
	elementType := resource_budget.CollaboratorsValue{}.Type(ctx)
	collab := func(email string, role attr.Value) attr.Value {
		return budgetCollaboratorValue(ctx, types.StringValue(email), role)
	}
	owner1 := collab("a@example.com", types.StringValue("owner"))
	owner2 := collab("b@example.com", types.StringValue("owner"))
	editor2 := collab("b@example.com", types.StringValue("editor"))
	viewer3 := collab("c@example.com", types.StringValue("viewer"))
	unknownRole := collab("c@example.com", types.StringUnknown())
	unknownEmailOwner := budgetCollaboratorValue(ctx, types.StringUnknown(), types.StringValue("owner"))
	list := func(values ...attr.Value) types.List { return types.ListValueMust(elementType, values) }
	collabs := func(l types.List) map[string]attr.Value { return map[string]attr.Value{"collaborators": l} }

	tests := []struct {
		name   string
		create bool
		config map[string]attr.Value
		plan   map[string]attr.Value
		stored map[string]attr.Value
		want   []wantBudgetDiag
	}{
		{"create with two owners", true, nil, collabs(list(owner1, owner2)), nil, []wantBudgetDiag{errTooManyOwners}},
		{"create with one owner and an unknown role", true, nil, collabs(list(owner1, unknownRole)), nil, nil},
		{"create with one owner", true, nil, collabs(list(owner1, editor2)), nil, nil},

		{"stored two owners kept", false, nil, collabs(list(owner1, owner2)), collabs(list(owner1, owner2)), nil},
		{"stored two owners, omitted, nothing else changes", false, collabs(types.ListNull(elementType)),
			collabs(list(owner1, owner2)), collabs(list(owner1, owner2)), nil},
		{"stored two owners, omitted, another change", false, collabs(types.ListNull(elementType)),
			map[string]attr.Value{"collaborators": types.ListUnknown(elementType), "name": types.StringValue("renamed")},
			collabs(list(owner1, owner2)), nil},
		{"stored two owners reordered", false, nil, collabs(list(owner2, owner1)), collabs(list(owner1, owner2)), []wantBudgetDiag{errTooManyOwners}},
		{"stored two owners plus a viewer", false, nil, collabs(list(owner1, owner2, viewer3)), collabs(list(owner1, owner2)), []wantBudgetDiag{errTooManyOwners}},
		{"stored two owners plus an unknown role", false, nil, collabs(list(owner1, owner2, unknownRole)), collabs(list(owner1, owner2)), []wantBudgetDiag{errTooManyOwners}},
		{"stored two owners, second email unknown", false, nil, collabs(list(owner1, unknownEmailOwner)), collabs(list(owner1, owner2)), nil},
		{"stored two owners and a viewer, viewer element unknown", false, nil, collabs(list(owner1, owner2, resource_budget.NewCollaboratorsValueUnknown())), collabs(list(owner1, owner2, viewer3)), nil},
		{"stored two owners, unknown email in a changed list", false, nil, collabs(list(owner2, unknownEmailOwner)), collabs(list(owner1, owner2)), []wantBudgetDiag{errTooManyOwners}},
		{"stored two owners, unknown email and a third entry", false, nil, collabs(list(owner1, unknownEmailOwner, viewer3)), collabs(list(owner1, owner2)), []wantBudgetDiag{errTooManyOwners}},
		{"stored two owners reduced to one", false, nil, collabs(list(owner1, editor2)), collabs(list(owner1, owner2)), nil},
		{"stored one owner, second owner added", false, nil, collabs(list(owner1, owner2)), collabs(list(owner1, editor2)), []wantBudgetDiag{errTooManyOwners}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := runBudgetOwnerEchoModifyPlan(t, tt.create, tt.config, tt.plan, tt.stored)
			assertBudgetDiagnostics(t, resp.Diagnostics, tt.want)
		})
	}
}

func TestInsertBeforePossibleValues(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Access.\nPossible values: `editor`, `viewer`", "Access. Note.\nPossible values: `editor`, `viewer`"},
		{"Access.", "Access. Note."},
	}
	for _, tt := range tests {
		if got := insertBeforePossibleValues(tt.in, " Note."); got != tt.want {
			t.Errorf("insertBeforePossibleValues(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
