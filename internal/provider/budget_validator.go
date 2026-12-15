package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_budget"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ validator.Int64 = budgetStartPeriodValidator{}

const budgetMinStartPeriodMs int64 = 1514764800000 // 2018-01-01 00:00 UTC

type budgetStartPeriodValidator struct{}

func (v budgetStartPeriodValidator) Description(_ context.Context) string {
	return "Ensures that start_period is no earlier than 2018-01-01 UTC and is aligned for recurring budgets."
}

func (v budgetStartPeriodValidator) MarkdownDescription(_ context.Context) string {
	return "Ensures that start_period is no earlier than 2018-01-01 UTC and is aligned for recurring budgets."
}

func (v budgetStartPeriodValidator) ValidateInt64(ctx context.Context, req validator.Int64Request, resp *validator.Int64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	startPeriodMs := req.ConfigValue.ValueInt64()
	if err := validateBudgetStartPeriodMinimum(startPeriodMs); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Budget Start Period", err.Error())
		return
	}

	var budgetType types.String
	diags := req.Config.GetAttribute(ctx, req.Path.ParentPath().AtName("type"), &budgetType)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if budgetType.IsNull() || budgetType.IsUnknown() {
		return
	}

	if budgetType.ValueString() != "recurring" {
		return
	}

	var timeInterval types.String
	diags = req.Config.GetAttribute(ctx, req.Path.ParentPath().AtName("time_interval"), &timeInterval)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if timeInterval.IsNull() || timeInterval.IsUnknown() {
		return
	}

	if err := validateBudgetStartPeriod(budgetType.ValueString(), timeInterval.ValueString(), startPeriodMs); err != nil {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Budget Start Period",
			err.Error(),
		)
	}
}

func validateBudgetStartPeriod(budgetType, timeInterval string, startPeriodMs int64) error {
	if err := validateBudgetStartPeriodMinimum(startPeriodMs); err != nil {
		return err
	}
	if budgetType != "recurring" {
		return nil
	}

	startPeriodTime := time.UnixMilli(startPeriodMs).UTC()

	var expectedStart time.Time
	switch timeInterval {
	case "year":
		expectedStart = time.Date(startPeriodTime.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	case "quarter":
		month := startPeriodTime.Month()
		quarterStartMonth := time.Month(((int(month)-1)/3)*3 + 1)
		expectedStart = time.Date(startPeriodTime.Year(), quarterStartMonth, 1, 0, 0, 0, 0, time.UTC)
	case "month":
		expectedStart = time.Date(startPeriodTime.Year(), startPeriodTime.Month(), 1, 0, 0, 0, 0, time.UTC)
	case "week":
		// ISO week starts on Monday
		// Calculate days to subtract to get to the previous Monday
		weekday := startPeriodTime.Weekday()
		if weekday == time.Sunday {
			weekday = 7
		}
		daysToSubtract := int(weekday) - 1
		expectedStart = time.Date(startPeriodTime.Year(), startPeriodTime.Month(), startPeriodTime.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -daysToSubtract)
	case "day":
		expectedStart = time.Date(startPeriodTime.Year(), startPeriodTime.Month(), startPeriodTime.Day(), 0, 0, 0, 0, time.UTC)
	default:
		// ValidateBudgetTimeInterval should have handled this but we will return an error anyway if we arrive here
		return fmt.Errorf("time_interval must be one of: day, week, month, quarter, year. Provided: %s", timeInterval)
	}

	expectedStartMs := expectedStart.UnixMilli()

	if startPeriodMs != expectedStartMs {
		return fmt.Errorf("start_period %d (%s) must be at the beginning of the period %d (%s) for recurring budget with interval %q",
			startPeriodMs, startPeriodTime.Format(time.RFC3339),
			expectedStartMs, expectedStart.Format(time.RFC3339),
			timeInterval)
	}
	return nil
}

func validateBudgetStartPeriodMinimum(startPeriodMs int64) error {
	if startPeriodMs < budgetMinStartPeriodMs {
		return fmt.Errorf("start_period must be on or after 2018-01-01 00:00 UTC (%d). Provided: %d", budgetMinStartPeriodMs, startPeriodMs)
	}
	return nil
}

var _ validator.String = budgetTimeIntervalValidator{}

type budgetTimeIntervalValidator struct{}

func (v budgetTimeIntervalValidator) Description(_ context.Context) string {
	return "Ensures that the time_interval is one of: day, week, month, quarter, year."
}

func (v budgetTimeIntervalValidator) MarkdownDescription(_ context.Context) string {
	return "Ensures that the time_interval is one of: day, week, month, quarter, year."
}

func (v budgetTimeIntervalValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	timeInterval := req.ConfigValue.ValueString()
	if err := validateBudgetTimeInterval(timeInterval); err != nil {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Budget Time Interval",
			err.Error(),
		)
	}
}

func validateBudgetTimeInterval(timeInterval string) error {
	switch timeInterval {
	case "day", "week", "month", "quarter", "year":
		return nil
	default:
		return fmt.Errorf("time_interval must be one of: day, week, month, quarter, year. Provided: %s", timeInterval)
	}
}

// budgetTypeEndPeriodValidator validates that:
// - end_period is not set when type is "recurring"
// - end_period is required when type is "fixed".
type budgetTypeEndPeriodValidator struct{}

func (v budgetTypeEndPeriodValidator) Description(_ context.Context) string {
	return "Validates that end_period is not set for recurring budgets and is required for fixed budgets"
}

func (v budgetTypeEndPeriodValidator) MarkdownDescription(_ context.Context) string {
	return "Validates that `end_period` is not set for recurring budgets and is required for fixed budgets"
}

func (v budgetTypeEndPeriodValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var budgetType types.String
	var endPeriod types.Int64

	// Get the type attribute
	diags := req.Config.GetAttribute(ctx, path.Root("type"), &budgetType)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Get the end_period attribute
	diags = req.Config.GetAttribute(ctx, path.Root("end_period"), &endPeriod)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Validity depends on both values. Defer until Terraform has resolved them.
	if budgetType.IsNull() || budgetType.IsUnknown() || endPeriod.IsUnknown() {
		return
	}

	// If type is "recurring" and end_period is set, that's an error
	if budgetType.ValueString() == "recurring" {
		if !endPeriod.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("end_period"),
				"Invalid Attribute Combination",
				"Attribute end_period cannot be set when type is \"recurring\". "+
					"For recurring budgets, the budget continues indefinitely without an end date. "+
					"Only fixed budgets require an end_period.",
			)
		}
	}

	// If type is "fixed" and end_period is not set, that's an error
	if budgetType.ValueString() == "fixed" {
		if endPeriod.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("end_period"),
				"Missing Required Attribute",
				"Attribute end_period is required when type is \"fixed\". "+
					"Fixed budgets must have a defined end date.",
			)
		}
	}
}

// budgetAlertsLengthValidator validates that alerts list has at most 3 items when specified.
// An empty list is valid: the API stores it as "no alerts", and a budget created without
// alerts reads back as [], which -generate-config-out writes into the configuration.
type budgetAlertsLengthValidator struct{}

func (v budgetAlertsLengthValidator) Description(_ context.Context) string {
	return "Validates that alerts list has at most 3 items when specified"
}

func (v budgetAlertsLengthValidator) MarkdownDescription(_ context.Context) string {
	return "Validates that `alerts` list has at most 3 items when specified"
}

func (v budgetAlertsLengthValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var alerts types.List

	// Get the alerts attribute
	diags := req.Config.GetAttribute(ctx, path.Root("alerts"), &alerts)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if alerts.IsNull() || alerts.IsUnknown() {
		return
	}

	if len(alerts.Elements()) > 3 {
		resp.Diagnostics.AddAttributeError(
			path.Root("alerts"),
			"Invalid Alerts Configuration",
			fmt.Sprintf("Budget can have up to 3 alerts. Found %d alerts.", len(alerts.Elements())),
		)
	}
}

// budgetRecipientsMinLengthValidator validates that recipients list is not empty when specified.
// The API requires at least one recipient and will add a default if none provided,
// causing a plan/state mismatch. This validator gives early feedback.
type budgetRecipientsMinLengthValidator struct{}

func (v budgetRecipientsMinLengthValidator) Description(_ context.Context) string {
	return "Validates that recipients list has at least 1 item when specified"
}

func (v budgetRecipientsMinLengthValidator) MarkdownDescription(_ context.Context) string {
	return "Validates that `recipients` list has at least 1 item when specified"
}

func (v budgetRecipientsMinLengthValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var recipients types.List

	diags := req.Config.GetAttribute(ctx, path.Root("recipients"), &recipients)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Only validate if explicitly set (not null/unknown)
	if recipients.IsNull() || recipients.IsUnknown() {
		return
	}

	if len(recipients.Elements()) == 0 {
		resp.Diagnostics.AddAttributeError(
			path.Root("recipients"),
			"Invalid Recipients Configuration",
			"Budget recipients cannot be empty. Specify at least one recipient or omit the attribute to use the default.",
		)
	}
}

// budgetEndPeriodValidator validates that end_period is not set to the magic number 2678400000.
type budgetEndPeriodValidator struct{}

func (v budgetEndPeriodValidator) Description(_ context.Context) string {
	return "Ensures that end_period is not set to the internal magic value 2678400000."
}

func (v budgetEndPeriodValidator) MarkdownDescription(_ context.Context) string {
	return "Ensures that `end_period` is not set to the internal magic value 2678400000."
}

func (v budgetEndPeriodValidator) ValidateInt64(_ context.Context, req validator.Int64Request, resp *validator.Int64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	if req.ConfigValue.ValueInt64() == 2678400000 {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Budget End Period",
			"The value 2678400000 is reserved and cannot be used as an end_period.",
		)
	}
}

// budgetCollaboratorsRoleValidator rejects a configured collaborator that has no
// role. The schema marks role Optional+Computed, but the API answers a request
// without one with "invalid role" and assigns no default, so an omitted role
// can only fail at apply.
type budgetCollaboratorsRoleValidator struct{}

func (v budgetCollaboratorsRoleValidator) Description(_ context.Context) string {
	return "Validates that every collaborator has a role"
}

func (v budgetCollaboratorsRoleValidator) MarkdownDescription(_ context.Context) string {
	return "Validates that every `collaborators` entry has a `role`"
}

func (v budgetCollaboratorsRoleValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var collaborators types.List
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("collaborators"), &collaborators)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if collaborators.IsNull() || collaborators.IsUnknown() {
		return
	}

	for i, elem := range collaborators.Elements() {
		if elem.IsNull() || elem.IsUnknown() {
			continue
		}
		collabVal, ok := elem.(resource_budget.CollaboratorsValue)
		if !ok {
			continue
		}
		if collabVal.Role.IsUnknown() {
			continue
		}
		if collabVal.Role.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("collaborators").AtListIndex(i).AtName("role"),
				"Collaborator Role Required",
				"Every collaborator needs a role (owner, editor or viewer). The DoiT API rejects a collaborator without one.",
			)
		}
	}
}

// budgetCollaboratorsOwnerValidator validates that a configured collaborators
// list is not empty and has an owner.
//
// The API does not take a list without an owner as given. When the request has
// no owner (an empty list, or only editors/viewers) it appends the creator or
// the current owner, so the stored list differs from the configured one and
// Terraform would report an inconsistent result or a permanent diff. A list
// with no owner is therefore rejected here, and omitting the attribute is the
// way to get the default owner.
//
// A list with more than one owner is checked in ModifyPlan
// (validateBudgetCollaboratorOwners), because a legacy budget can store one and
// the API accepts it unchanged; that needs the stored list.
type budgetCollaboratorsOwnerValidator struct{}

func (v budgetCollaboratorsOwnerValidator) Description(_ context.Context) string {
	return "Validates that a configured collaborators list has an owner"
}

func (v budgetCollaboratorsOwnerValidator) MarkdownDescription(_ context.Context) string {
	return "Validates that a configured `collaborators` list has an owner"
}

func (v budgetCollaboratorsOwnerValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var collaborators types.List

	// Get the collaborators attribute
	diags := req.Config.GetAttribute(ctx, path.Root("collaborators"), &collaborators)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// If null/unknown, skip validation - let API compute default (creator as owner)
	if collaborators.IsNull() || collaborators.IsUnknown() {
		return
	}

	// An empty list would make the API append the creator as owner, which then
	// no longer matches the configured []. Omitting the attribute is the supported
	// way to get that default.
	if len(collaborators.Elements()) == 0 {
		resp.Diagnostics.AddAttributeError(
			path.Root("collaborators"),
			"Exactly One Owner Required",
			"The 'collaborators' attribute cannot be empty. "+
				"When setting collaborators explicitly, exactly one collaborator with role 'owner' is required, "+
				"because the API adds the creator as owner to any list that has none, which would not match your configuration. "+
				"If you want the default (creator as owner), omit the collaborators attribute entirely.",
		)
		return
	}

	ownerCount, unknownCount := countBudgetCollaboratorOwners(collaborators)
	if ownerCount == 0 && unknownCount == 0 {
		resp.Diagnostics.AddAttributeError(
			path.Root("collaborators"),
			"Exactly One Owner Required",
			"The 'collaborators' list must contain exactly one collaborator with role 'owner'. "+
				"Found 0 owners. Add a collaborator with role = \"owner\", or omit the collaborators attribute "+
				"to let the API make the creator the owner.",
		)
	}
}

// countBudgetCollaboratorOwners counts the entries with role owner, and the
// entries whose role is not known yet.
func countBudgetCollaboratorOwners(collaborators types.List) (owners, unknown int) {
	if collaborators.IsNull() || collaborators.IsUnknown() {
		return 0, 0
	}
	for _, elem := range collaborators.Elements() {
		collabVal, ok := elem.(resource_budget.CollaboratorsValue)
		if !ok {
			continue
		}
		if collabVal.IsUnknown() || collabVal.Role.IsUnknown() {
			unknown++
			continue
		}
		if collabVal.IsNull() || collabVal.Role.IsNull() {
			continue
		}
		if collabVal.Role.ValueString() == "owner" {
			owners++
		}
	}
	return owners, unknown
}

// validateBudgetCollaboratorOwners rejects a planned collaborators list with
// more than one owner. The API returns 400 for one (omni#75520), except for an
// exact echo of the stored list: budgets saved before that check can store two
// owners, and Read writes them into state and generated configuration. Such a
// list is accepted on update while it equals the stored list, in order, as the
// API compares it; Update does not send it then (omitUnchangedBudgetUpdateParts).
//
// The plan decides: an omitted list plans the stored one when nothing else
// changes and unknown otherwise, and is not sent either way. A list with
// unknown values (a reference not resolved yet) is deferred while it can still
// resolve to the stored list; the apply-time plan is checked again.
func validateBudgetCollaboratorOwners(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse, isCreate bool) {
	var planned types.List
	diags := req.Plan.GetAttribute(ctx, path.Root("collaborators"), &planned)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if planned.IsNull() || planned.IsUnknown() {
		return
	}
	ownerCount, _ := countBudgetCollaboratorOwners(planned)
	if ownerCount <= 1 {
		return
	}

	if !isCreate {
		var stored types.List
		diags = req.State.GetAttribute(ctx, path.Root("collaborators"), &stored)
		resp.Diagnostics.Append(diags...)
		if diags.HasError() {
			return
		}
		if budgetCollaboratorsMayEqual(planned, stored) {
			return
		}
	}

	resp.Diagnostics.AddAttributeError(
		path.Root("collaborators"),
		"Exactly One Owner Required",
		fmt.Sprintf("The 'collaborators' list must contain exactly one collaborator with role 'owner'. "+
			"Found %d owners. Only one owner is allowed. A budget saved with more than one owner keeps "+
			"its list only while it is unchanged.", ownerCount),
	)
}

// budgetCollaboratorsMayEqual reports whether planned equals stored, or can
// still equal it once its unknown values are known: same length, and at each
// position every known value matches the stored one.
func budgetCollaboratorsMayEqual(planned, stored types.List) bool {
	if planned.IsNull() || planned.IsUnknown() || stored.IsNull() || stored.IsUnknown() {
		return planned.Equal(stored)
	}
	plannedElems, storedElems := planned.Elements(), stored.Elements()
	if len(plannedElems) != len(storedElems) {
		return false
	}
	for i, elem := range plannedElems {
		p, okP := elem.(resource_budget.CollaboratorsValue)
		s, okS := storedElems[i].(resource_budget.CollaboratorsValue)
		if !okP || !okS {
			if !elem.Equal(storedElems[i]) {
				return false
			}
			continue
		}
		if p.IsUnknown() {
			continue
		}
		if p.IsNull() || s.IsNull() || s.IsUnknown() {
			if !p.Equal(s) {
				return false
			}
			continue
		}
		if !p.Email.IsUnknown() && !p.Email.Equal(s.Email) {
			return false
		}
		if !p.Role.IsUnknown() && !p.Role.Equal(s.Role) {
			return false
		}
	}
	return true
}

// validateBudgetLegacyPublic rejects public = "owner" on create and as a
// change. The API accepts only editor and viewer (omni#75520), except for an
// exact echo of the stored value: budgets saved before that check can store
// owner, and Read writes it into state and generated configuration, so the
// schema accepts it (Schema).
//
// The plan decides: an omitted public plans the stored value when nothing else
// changes and unknown otherwise, and lifecycle.ignore_changes plans the stored
// value; none of these is a change.
func validateBudgetLegacyPublic(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse, isCreate bool) {
	var planned types.String
	diags := req.Plan.GetAttribute(ctx, path.Root("public"), &planned)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if planned.IsNull() || planned.IsUnknown() || planned.ValueString() != "owner" {
		return
	}

	if !isCreate {
		var stored types.String
		diags = req.State.GetAttribute(ctx, path.Root("public"), &stored)
		resp.Diagnostics.Append(diags...)
		if diags.HasError() {
			return
		}
		if stored.Equal(planned) {
			return
		}
	}

	resp.Diagnostics.AddAttributeError(
		path.Root("public"),
		"Invalid Budget Public Access",
		"public = \"owner\" is a legacy value: the DoiT API accepts only \"editor\" or \"viewer\". "+
			"A budget saved with \"owner\" keeps it only while it is unchanged.",
	)
}

// budgetScopeNAValidator warns when legacy NullFallback sentinel values such as
// "[Service N/A]" are found in scopes[*].values. Users should use
// include_null = true on the scope block instead.
type budgetScopeNAValidator struct{}

var _ resource.ConfigValidator = budgetScopeNAValidator{}

func (v budgetScopeNAValidator) Description(_ context.Context) string {
	return "Warns when legacy NullFallback sentinel values (e.g. [Service N/A]) are used in scope values"
}

func (v budgetScopeNAValidator) MarkdownDescription(_ context.Context) string {
	return "Warns when legacy NullFallback sentinel values (e.g. `[Service N/A]`) are used in " +
		"`scopes[*].values`. Use `include_null = true` on the scope block instead."
}

func (v budgetScopeNAValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	basePath := path.Root("scopes")

	var scopes types.List
	diags := req.Config.GetAttribute(ctx, basePath, &scopes)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() || scopes.IsNull() || scopes.IsUnknown() {
		return
	}

	var scopeVals []resource_budget.ScopesValue
	diags = scopes.ElementsAs(ctx, &scopeVals, false)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}

	valueLists := make([]types.List, len(scopeVals))
	for i, s := range scopeVals {
		valueLists[i] = s.Values
	}
	warnNASentinels(ctx, basePath, valueLists, &resp.Diagnostics)
}

// budgetSlackChannelsValidator validates that customer_id and workspace
// are required for each Slack channel recipient unless shared is true.
type budgetSlackChannelsValidator struct{}

var _ resource.ConfigValidator = budgetSlackChannelsValidator{}

func (v budgetSlackChannelsValidator) Description(_ context.Context) string {
	return "Validates that customer_id and workspace are required for Slack channels unless shared is true"
}

func (v budgetSlackChannelsValidator) MarkdownDescription(_ context.Context) string {
	return "Validates that `customer_id` and `workspace` are required for Slack channels unless `shared` is true"
}

func (v budgetSlackChannelsValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var slackChannels types.List

	diags := req.Config.GetAttribute(ctx, path.Root("recipients_slack_channels"), &slackChannels)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() || slackChannels.IsNull() || slackChannels.IsUnknown() {
		return
	}

	var channelVals []resource_budget.RecipientsSlackChannelsValue
	diags = slackChannels.ElementsAs(ctx, &channelVals, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	for i, channel := range channelVals {
		if channel.IsNull() || channel.IsUnknown() {
			continue
		}

		if !channel.Shared.IsNull() && !channel.Shared.IsUnknown() && channel.Shared.ValueBool() {
			continue
		}
		if channel.Shared.IsUnknown() {
			continue
		}

		channelPath := path.Root("recipients_slack_channels").AtListIndex(i)

		if channel.CustomerId.IsNull() || (!channel.CustomerId.IsUnknown() && channel.CustomerId.ValueString() == "") {
			resp.Diagnostics.AddAttributeError(
				channelPath.AtName("customer_id"),
				"Missing Required Attribute",
				"Attribute customer_id is required for Slack channels unless shared is true.",
			)
		}

		if channel.Workspace.IsNull() || (!channel.Workspace.IsUnknown() && channel.Workspace.ValueString() == "") {
			resp.Diagnostics.AddAttributeError(
				channelPath.AtName("workspace"),
				"Missing Required Attribute",
				"Attribute workspace is required for Slack channels unless shared is true.",
			)
		}
	}
}

// budgetSeasonalAmountsPerInterval is the number of seasonal amounts the API
// requires per time interval. Seasonal amounts are not allowed for week.
var budgetSeasonalAmountsPerInterval = map[string]int{
	"day":     7, // Monday to Sunday
	"month":   12,
	"quarter": 4,
	"year":    5, // counted from the start year
}

// budgetRolloverMaxLimit is the largest rollover limit the API accepts per
// time interval.
var budgetRolloverMaxLimit = map[string]int64{
	"day":     90,
	"week":    52,
	"month":   12,
	"quarter": 8,
	"year":    5,
}

// budgetSeasonalAmountsIntervalError returns why count seasonal amounts do not
// fit timeInterval, or "" when they do.
func budgetSeasonalAmountsIntervalError(timeInterval string, count int) string {
	want, ok := budgetSeasonalAmountsPerInterval[timeInterval]
	if !ok {
		return fmt.Sprintf("seasonal_amounts cannot be used with time_interval %q. "+
			"Use day (7 amounts), month (12), quarter (4) or year (5).", timeInterval)
	}
	if count != want {
		return fmt.Sprintf("time_interval %q requires exactly %d seasonal_amounts, one per period in calendar order. Found %d.",
			timeInterval, want, count)
	}
	return ""
}

// budgetRolloverLimitError returns why limit is not a valid limit for an
// enabled rollover with timeInterval, or "" when it is. An unrecognized
// interval only checks the minimum; budgetTimeIntervalValidator reports it.
func budgetRolloverLimitError(timeInterval string, limit int64) string {
	if limit < 1 {
		return fmt.Sprintf("rollover.limit must be at least 1 when rollover is enabled. Found %d.", limit)
	}
	if maxLimit, ok := budgetRolloverMaxLimit[timeInterval]; ok && limit > maxLimit {
		return fmt.Sprintf("rollover.limit can be at most %d for time_interval %q. Found %d.", maxLimit, timeInterval, limit)
	}
	return ""
}

// budgetSeasonalAmountsValidator rejects what the API rejects together with
// seasonal amounts: an amount (the API takes the amount of each period from
// seasonal_amounts), growth, an enabled rollover, use_prev_spend, a fixed
// budget, the week interval, and a list whose length does not fit the
// interval. An empty list means no seasonal amounts and is always valid.
type budgetSeasonalAmountsValidator struct{}

var _ resource.ConfigValidator = budgetSeasonalAmountsValidator{}

func (v budgetSeasonalAmountsValidator) Description(_ context.Context) string {
	return "Validates that seasonal_amounts is not combined with amount, growth, rollover or use_prev_spend, and fits the time interval"
}

func (v budgetSeasonalAmountsValidator) MarkdownDescription(_ context.Context) string {
	return "Validates that `seasonal_amounts` is not combined with `amount`, `allow_growth`, an enabled `rollover` " +
		"or `use_prev_spend`, and has one amount per period of `time_interval`"
}

func (v budgetSeasonalAmountsValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var seasonal types.List
	diags := req.Config.GetAttribute(ctx, path.Root("seasonal_amounts"), &seasonal)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if seasonal.IsNull() || seasonal.IsUnknown() {
		return
	}
	count := len(seasonal.Elements())
	if count == 0 {
		return
	}

	validateBudgetSeasonalAmount(ctx, req, resp)
	validateBudgetSeasonalUsePrevSpend(ctx, req, resp)
	validateBudgetSeasonalAllowGrowth(ctx, req, resp)
	validateBudgetSeasonalRollover(ctx, req, resp)
	validateBudgetSeasonalType(ctx, req, resp)
	validateBudgetSeasonalInterval(ctx, req, resp, count)
}

func validateBudgetSeasonalAmount(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var amount types.Float64
	diags := req.Config.GetAttribute(ctx, path.Root("amount"), &amount)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if amount.IsNull() || amount.IsUnknown() {
		return
	}
	resp.Diagnostics.AddAttributeError(
		path.Root("amount"),
		"Invalid Attribute Combination",
		"Attribute amount cannot be set together with seasonal_amounts. The amount of each period comes from "+
			"seasonal_amounts, and the DoiT API rejects a request that has both. Remove amount; "+
			"current_period_amount shows the amount of the current period.",
	)
}

func validateBudgetSeasonalUsePrevSpend(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var usePrevSpend types.Bool
	diags := req.Config.GetAttribute(ctx, path.Root("use_prev_spend"), &usePrevSpend)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if usePrevSpend.IsNull() || usePrevSpend.IsUnknown() {
		return
	}
	if usePrevSpend.ValueBool() {
		resp.Diagnostics.AddAttributeError(
			path.Root("use_prev_spend"),
			"Invalid Attribute Combination",
			"Attribute use_prev_spend cannot be true together with seasonal_amounts.",
		)
	}
}

func validateBudgetSeasonalAllowGrowth(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var allowGrowth types.Bool
	diags := req.Config.GetAttribute(ctx, path.Root("allow_growth"), &allowGrowth)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if allowGrowth.IsNull() || allowGrowth.IsUnknown() {
		return
	}
	if allowGrowth.ValueBool() {
		resp.Diagnostics.AddAttributeError(
			path.Root("allow_growth"),
			"Invalid Attribute Combination",
			"Attribute allow_growth cannot be true together with seasonal_amounts.",
		)
	}
}

func validateBudgetSeasonalRollover(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var rollover resource_budget.RolloverValue
	diags := req.Config.GetAttribute(ctx, path.Root("rollover"), &rollover)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if rollover.IsNull() || rollover.IsUnknown() {
		return
	}
	if rollover.Enabled.IsNull() || rollover.Enabled.IsUnknown() {
		return
	}
	if rollover.Enabled.ValueBool() {
		resp.Diagnostics.AddAttributeError(
			path.Root("rollover").AtName("enabled"),
			"Invalid Attribute Combination",
			"Rollover cannot be enabled together with seasonal_amounts.",
		)
	}
}

func validateBudgetSeasonalType(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var budgetType types.String
	diags := req.Config.GetAttribute(ctx, path.Root("type"), &budgetType)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if budgetType.IsNull() || budgetType.IsUnknown() {
		return
	}
	if budgetType.ValueString() == "fixed" {
		resp.Diagnostics.AddAttributeError(
			path.Root("seasonal_amounts"),
			"Invalid Seasonal Amounts",
			"Attribute seasonal_amounts can only be set for recurring budgets.",
		)
	}
}

func validateBudgetSeasonalInterval(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse, count int) {
	var timeInterval types.String
	diags := req.Config.GetAttribute(ctx, path.Root("time_interval"), &timeInterval)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	// An omitted time_interval keeps the stored one on update; ModifyPlan
	// checks the list against it.
	if timeInterval.IsNull() || timeInterval.IsUnknown() {
		return
	}
	if msg := budgetSeasonalAmountsIntervalError(timeInterval.ValueString(), count); msg != "" {
		resp.Diagnostics.AddAttributeError(path.Root("seasonal_amounts"), "Invalid Seasonal Amounts", msg)
	}
}

// budgetRolloverValidator checks the limit of an enabled rollover: at least 1,
// and at most the maximum of the time interval.
type budgetRolloverValidator struct{}

var _ resource.ConfigValidator = budgetRolloverValidator{}

func (v budgetRolloverValidator) Description(_ context.Context) string {
	return "Validates that an enabled rollover has a limit between 1 and the maximum of the time interval"
}

func (v budgetRolloverValidator) MarkdownDescription(_ context.Context) string {
	return "Validates that an enabled `rollover` has a `limit` between 1 and the maximum of `time_interval` " +
		"(90 for day, 52 for week, 12 for month, 8 for quarter, 5 for year)"
}

func (v budgetRolloverValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var rollover resource_budget.RolloverValue
	diags := req.Config.GetAttribute(ctx, path.Root("rollover"), &rollover)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if rollover.IsNull() || rollover.IsUnknown() {
		return
	}
	if rollover.Enabled.IsUnknown() || rollover.Limit.IsUnknown() {
		return
	}
	if rollover.Enabled.IsNull() || rollover.Limit.IsNull() {
		return
	}
	if !rollover.Enabled.ValueBool() {
		return
	}

	// The minimum does not depend on the interval.
	limit := rollover.Limit.ValueInt64()
	if msg := budgetRolloverLimitError("", limit); msg != "" {
		resp.Diagnostics.AddAttributeError(path.Root("rollover").AtName("limit"), "Invalid Rollover Limit", msg)
		return
	}

	var timeInterval types.String
	diags = req.Config.GetAttribute(ctx, path.Root("time_interval"), &timeInterval)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	// A null time_interval keeps the stored one on update; ModifyPlan checks
	// the maximum against it.
	if timeInterval.IsNull() || timeInterval.IsUnknown() {
		return
	}
	if msg := budgetRolloverLimitError(timeInterval.ValueString(), limit); msg != "" {
		resp.Diagnostics.AddAttributeError(path.Root("rollover").AtName("limit"), "Invalid Rollover Limit", msg)
	}
}

// validateBudgetSeasonalGrowth rejects seasonal amounts on a budget that would
// grow, when the configuration omits allow_growth (a configured value is
// checked by budgetSeasonalAmountsValidator and budgetGrowthValidator). A rate
// above 0 turns growth on when allow_growth is omitted (the API does it on
// create, the request builder does it on update), and an update keeps a stored
// allow_growth = true.
func validateBudgetSeasonalGrowth(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse, isCreate bool) {
	var seasonal types.List
	diags := req.Plan.GetAttribute(ctx, path.Root("seasonal_amounts"), &seasonal)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if seasonal.IsNull() || seasonal.IsUnknown() {
		return
	}
	if len(seasonal.Elements()) == 0 {
		return
	}

	var configAllowGrowth types.Bool
	diags = req.Config.GetAttribute(ctx, path.Root("allow_growth"), &configAllowGrowth)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if configAllowGrowth.IsUnknown() {
		return
	}
	if !configAllowGrowth.IsNull() {
		return
	}

	validateBudgetSeasonalGrowthRate(ctx, req, resp)
	if !isCreate {
		validateBudgetSeasonalStoredGrowth(ctx, req, resp)
	}
}

func validateBudgetSeasonalGrowthRate(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var growth types.Float64
	diags := req.Plan.GetAttribute(ctx, path.Root("growth_per_period"), &growth)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if growth.IsNull() || growth.IsUnknown() {
		return
	}
	if growth.ValueFloat64() > 0 {
		resp.Diagnostics.AddAttributeError(
			path.Root("growth_per_period"),
			"Invalid Attribute Combination",
			"A growth_per_period above 0 turns growth on when allow_growth is omitted, and seasonal_amounts cannot "+
				"be combined with growth. Set growth_per_period to 0. The DoiT API rejects a rate above 0 "+
				"when growth is off, so allow_growth = false does not keep the rate.",
		)
	}
}

func validateBudgetSeasonalStoredGrowth(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var stored types.Bool
	diags := req.State.GetAttribute(ctx, path.Root("allow_growth"), &stored)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if stored.IsNull() || stored.IsUnknown() {
		return
	}
	if stored.ValueBool() {
		resp.Diagnostics.AddAttributeError(
			path.Root("allow_growth"),
			"Invalid Attribute Combination",
			"The budget has growth turned on, and seasonal_amounts cannot be combined with growth. "+
				"Set allow_growth = false and growth_per_period = 0 to switch it to seasonal amounts.",
		)
	}
}

// validateBudgetPlanAgainstStoredInterval checks seasonal_amounts and the
// rollover limit against the stored time_interval when an update omits it,
// since the API keeps the stored interval then. A configured interval is
// checked by the config validators.
func validateBudgetPlanAgainstStoredInterval(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var configInterval types.String
	diags := req.Config.GetAttribute(ctx, path.Root("time_interval"), &configInterval)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if configInterval.IsUnknown() {
		return
	}
	if !configInterval.IsNull() {
		return
	}

	var stored types.String
	diags = req.State.GetAttribute(ctx, path.Root("time_interval"), &stored)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if stored.IsNull() || stored.IsUnknown() {
		return
	}

	validateBudgetSeasonalAmountsForInterval(ctx, req, resp, stored.ValueString())
	validateBudgetRolloverLimitForInterval(ctx, req, resp, stored.ValueString())
}

func validateBudgetSeasonalAmountsForInterval(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse, timeInterval string) {
	var seasonal types.List
	diags := req.Plan.GetAttribute(ctx, path.Root("seasonal_amounts"), &seasonal)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if seasonal.IsNull() || seasonal.IsUnknown() {
		return
	}
	count := len(seasonal.Elements())
	if count == 0 {
		return
	}
	if msg := budgetSeasonalAmountsIntervalError(timeInterval, count); msg != "" {
		resp.Diagnostics.AddAttributeError(path.Root("seasonal_amounts"), "Invalid Seasonal Amounts", msg)
	}
}

func validateBudgetRolloverLimitForInterval(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse, timeInterval string) {
	var rollover resource_budget.RolloverValue
	diags := req.Plan.GetAttribute(ctx, path.Root("rollover"), &rollover)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if rollover.IsNull() || rollover.IsUnknown() {
		return
	}
	if rollover.Enabled.IsUnknown() || rollover.Limit.IsUnknown() {
		return
	}
	if rollover.Enabled.IsNull() || rollover.Limit.IsNull() {
		return
	}
	if !rollover.Enabled.ValueBool() {
		return
	}
	if msg := budgetRolloverLimitError(timeInterval, rollover.Limit.ValueInt64()); msg != "" {
		resp.Diagnostics.AddAttributeError(path.Root("rollover").AtName("limit"), "Invalid Rollover Limit", msg)
	}
}

// validateBudgetSeasonalRemoval rejects an update that removes the stored
// seasonal amounts without a replacement target: the API needs amount or
// use_prev_spend = true in the same request. The planned amount cannot tell an
// omitted amount from a configured one that is not known yet (it is null when
// the removal is the only change and unknown otherwise), so the configuration
// decides, and an unknown amount or use_prev_spend defers to apply.
func validateBudgetSeasonalRemoval(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var planned types.List
	diags := req.Plan.GetAttribute(ctx, path.Root("seasonal_amounts"), &planned)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if planned.IsUnknown() {
		return
	}
	if !planned.IsNull() && len(planned.Elements()) > 0 {
		return
	}

	var stored types.List
	diags = req.State.GetAttribute(ctx, path.Root("seasonal_amounts"), &stored)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if stored.IsNull() || stored.IsUnknown() {
		return
	}
	if len(stored.Elements()) == 0 {
		return
	}

	var amount types.Float64
	diags = req.Config.GetAttribute(ctx, path.Root("amount"), &amount)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if amount.IsUnknown() {
		return
	}
	if !amount.IsNull() {
		return
	}

	var usePrevSpend types.Bool
	diags = req.Config.GetAttribute(ctx, path.Root("use_prev_spend"), &usePrevSpend)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if usePrevSpend.IsUnknown() {
		return
	}
	// An omitted use_prev_spend is its default, false.
	if !usePrevSpend.IsNull() && usePrevSpend.ValueBool() {
		return
	}

	resp.Diagnostics.AddAttributeError(
		path.Root("seasonal_amounts"),
		"Missing Budget Amount",
		"Removing seasonal_amounts needs a replacement for the amount of each period: set amount, "+
			"or use_prev_spend = true. The DoiT API rejects removing seasonal amounts without one.",
	)
}

// The helpers below read one configuration value and append the diagnostics of
// their own GetAttribute call, so an independent check that runs after another
// is not suppressed by it. ok is false when the attribute could not be read.

func getBudgetConfigBool(ctx context.Context, config tfsdk.Config, name string, diags *diag.Diagnostics) (value types.Bool, ok bool) {
	d := config.GetAttribute(ctx, path.Root(name), &value)
	diags.Append(d...)
	return value, !d.HasError()
}

func getBudgetConfigFloat64(ctx context.Context, config tfsdk.Config, name string, diags *diag.Diagnostics) (value types.Float64, ok bool) {
	d := config.GetAttribute(ctx, path.Root(name), &value)
	diags.Append(d...)
	return value, !d.HasError()
}

func getBudgetConfigString(ctx context.Context, config tfsdk.Config, name string, diags *diag.Diagnostics) (value types.String, ok bool) {
	d := config.GetAttribute(ctx, path.Root(name), &value)
	diags.Append(d...)
	return value, !d.HasError()
}

// getBudgetConfigRolloverEnabled returns rollover.enabled from the
// configuration: null when the block or the attribute is omitted, unknown when
// either is not known yet.
func getBudgetConfigRolloverEnabled(ctx context.Context, config tfsdk.Config, diags *diag.Diagnostics) (enabled types.Bool, ok bool) {
	var rollover resource_budget.RolloverValue
	d := config.GetAttribute(ctx, path.Root("rollover"), &rollover)
	diags.Append(d...)
	if d.HasError() {
		return enabled, false
	}
	if rollover.IsNull() {
		return types.BoolNull(), true
	}
	if rollover.IsUnknown() {
		return types.BoolUnknown(), true
	}
	return rollover.Enabled, true
}

// budgetGrowthValidator rejects the growth settings the API rejects on its own:
// a negative growth_per_period, and a growth_per_period other than 0 next to
// allow_growth = false. The API (checked against the CI tenant) answers the
// second with 400 on create and on update, so a rate can no longer be kept
// "stored but not applied". An omitted allow_growth is not an error: the
// request builder turns it on for a rate above 0 (requestAllowGrowth).
type budgetGrowthValidator struct{}

var _ resource.ConfigValidator = budgetGrowthValidator{}

func (v budgetGrowthValidator) Description(_ context.Context) string {
	return "Validates that growth_per_period is not negative and is 0 when allow_growth is false"
}

func (v budgetGrowthValidator) MarkdownDescription(_ context.Context) string {
	return "Validates that `growth_per_period` is not negative and is 0 when `allow_growth` is false"
}

func (v budgetGrowthValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	validateBudgetGrowthNotNegative(ctx, req, resp)
	validateBudgetGrowthRateNeedsAllowGrowth(ctx, req, resp)
}

func validateBudgetGrowthNotNegative(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	growth, ok := getBudgetConfigFloat64(ctx, req.Config, "growth_per_period", &resp.Diagnostics)
	if !ok {
		return
	}
	if growth.IsNull() || growth.IsUnknown() {
		return
	}
	if growth.ValueFloat64() < 0 {
		resp.Diagnostics.AddAttributeError(
			path.Root("growth_per_period"),
			"Invalid Growth Per Period",
			fmt.Sprintf("growth_per_period must not be negative. Found %v.", growth.ValueFloat64()),
		)
	}
}

func validateBudgetGrowthRateNeedsAllowGrowth(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	allowGrowth, ok := getBudgetConfigBool(ctx, req.Config, "allow_growth", &resp.Diagnostics)
	if !ok {
		return
	}
	if allowGrowth.IsNull() || allowGrowth.IsUnknown() {
		return
	}
	growth, ok := getBudgetConfigFloat64(ctx, req.Config, "growth_per_period", &resp.Diagnostics)
	if !ok {
		return
	}
	if growth.IsNull() || growth.IsUnknown() {
		return
	}
	if !allowGrowth.ValueBool() && growth.ValueFloat64() != 0 {
		resp.Diagnostics.AddAttributeError(
			path.Root("growth_per_period"),
			"Invalid Attribute Combination",
			"Attribute growth_per_period must be 0 when allow_growth is false, and the DoiT API rejects any other value. "+
				"Set growth_per_period to 0 to turn growth off, or set allow_growth to true to apply the rate.",
		)
	}
}

// budgetFixedValidator rejects what the API rejects on a fixed budget: growth, a
// growth rate, an enabled rollover and use_prev_spend. They are for recurring
// budgets; the API checks all four on create and on update. A disabled rollover
// and use_prev_spend = false are accepted, and are what a fixed budget reads
// back as.
type budgetFixedValidator struct{}

var _ resource.ConfigValidator = budgetFixedValidator{}

func (v budgetFixedValidator) Description(_ context.Context) string {
	return "Validates that a fixed budget has no growth, enabled rollover or use_prev_spend"
}

func (v budgetFixedValidator) MarkdownDescription(_ context.Context) string {
	return "Validates that a budget with `type = \"fixed\"` has no `allow_growth`, no `growth_per_period` other than 0, " +
		"no enabled `rollover` and no `use_prev_spend`"
}

func (v budgetFixedValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	budgetType, ok := getBudgetConfigString(ctx, req.Config, "type", &resp.Diagnostics)
	if !ok {
		return
	}
	if budgetType.IsNull() || budgetType.IsUnknown() {
		return
	}
	if budgetType.ValueString() != "fixed" {
		return
	}

	validateBudgetFixedAllowGrowth(ctx, req, resp)
	validateBudgetFixedGrowthRate(ctx, req, resp)
	validateBudgetFixedRollover(ctx, req, resp)
	validateBudgetFixedUsePrevSpend(ctx, req, resp)
}

func validateBudgetFixedAllowGrowth(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	allowGrowth, ok := getBudgetConfigBool(ctx, req.Config, "allow_growth", &resp.Diagnostics)
	if !ok {
		return
	}
	if allowGrowth.IsNull() || allowGrowth.IsUnknown() {
		return
	}
	if allowGrowth.ValueBool() {
		resp.Diagnostics.AddAttributeError(
			path.Root("allow_growth"),
			"Invalid Attribute Combination",
			"Attribute allow_growth cannot be true when type is \"fixed\". Growth is only supported for recurring budgets.",
		)
	}
}

func validateBudgetFixedGrowthRate(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	growth, ok := getBudgetConfigFloat64(ctx, req.Config, "growth_per_period", &resp.Diagnostics)
	if !ok {
		return
	}
	if growth.IsNull() || growth.IsUnknown() {
		return
	}
	if growth.ValueFloat64() != 0 {
		resp.Diagnostics.AddAttributeError(
			path.Root("growth_per_period"),
			"Invalid Attribute Combination",
			"Attribute growth_per_period must be 0 when type is \"fixed\". Growth is only supported for recurring budgets.",
		)
	}
}

func validateBudgetFixedRollover(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	enabled, ok := getBudgetConfigRolloverEnabled(ctx, req.Config, &resp.Diagnostics)
	if !ok {
		return
	}
	if enabled.IsNull() || enabled.IsUnknown() {
		return
	}
	if enabled.ValueBool() {
		resp.Diagnostics.AddAttributeError(
			path.Root("rollover").AtName("enabled"),
			"Invalid Attribute Combination",
			"Rollover cannot be enabled when type is \"fixed\". Rollover is only supported for recurring budgets.",
		)
	}
}

func validateBudgetFixedUsePrevSpend(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	usePrevSpend, ok := getBudgetConfigBool(ctx, req.Config, "use_prev_spend", &resp.Diagnostics)
	if !ok {
		return
	}
	if usePrevSpend.IsNull() || usePrevSpend.IsUnknown() {
		return
	}
	if usePrevSpend.ValueBool() {
		resp.Diagnostics.AddAttributeError(
			path.Root("use_prev_spend"),
			"Invalid Attribute Combination",
			"Attribute use_prev_spend cannot be true when type is \"fixed\". Previous spend is only supported for recurring budgets.",
		)
	}
}

// budgetUsePrevSpendValidator rejects what the API rejects together with
// use_prev_spend = true, on create and on update: an enabled rollover, and an
// amount. The amount of a previous-spend budget is last period's spend, so the
// API rejects any amount next to it, 0 included, and does not return one for
// these budgets. The other combinations with use_prev_spend are checked by
// budgetFixedValidator and budgetSeasonalAmountsValidator.
type budgetUsePrevSpendValidator struct{}

var _ resource.ConfigValidator = budgetUsePrevSpendValidator{}

func (v budgetUsePrevSpendValidator) Description(_ context.Context) string {
	return "Validates that use_prev_spend is not combined with amount or an enabled rollover"
}

func (v budgetUsePrevSpendValidator) MarkdownDescription(_ context.Context) string {
	return "Validates that `use_prev_spend` is not combined with `amount` or an enabled `rollover`"
}

func (v budgetUsePrevSpendValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	usePrevSpend, ok := getBudgetConfigBool(ctx, req.Config, "use_prev_spend", &resp.Diagnostics)
	if !ok {
		return
	}
	if usePrevSpend.IsNull() || usePrevSpend.IsUnknown() {
		return
	}
	if !usePrevSpend.ValueBool() {
		return
	}

	validateBudgetUsePrevSpendAmount(ctx, req, resp)
	validateBudgetUsePrevSpendRollover(ctx, req, resp)
}

func validateBudgetUsePrevSpendAmount(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	amount, ok := getBudgetConfigFloat64(ctx, req.Config, "amount", &resp.Diagnostics)
	if !ok {
		return
	}
	if amount.IsNull() || amount.IsUnknown() {
		return
	}
	resp.Diagnostics.AddAttributeError(
		path.Root("amount"),
		"Invalid Attribute Combination",
		"Attribute amount cannot be set together with use_prev_spend = true. The amount of each period is "+
			"last period's spend, and the DoiT API rejects a request that has both, whatever the amount. "+
			"Remove amount; current_period_amount shows the amount of the current period.",
	)
}

func validateBudgetUsePrevSpendRollover(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	enabled, ok := getBudgetConfigRolloverEnabled(ctx, req.Config, &resp.Diagnostics)
	if !ok {
		return
	}
	if enabled.IsNull() || enabled.IsUnknown() {
		return
	}
	if enabled.ValueBool() {
		resp.Diagnostics.AddAttributeError(
			path.Root("rollover").AtName("enabled"),
			"Invalid Attribute Combination",
			"Rollover cannot be enabled together with use_prev_spend = true.",
		)
	}
}

// validateBudgetUsePrevSpendRemoval rejects an update that turns use_prev_spend
// off without an amount: the amount of a previous-spend budget is last period's
// spend, so the API needs the amount to keep in the same request ("invalid
// amount" otherwise), unless seasonal_amounts replaces it. The configuration
// decides, as in validateBudgetSeasonalRemoval: the planned amount is unknown
// for an omitted attribute as soon as anything else changes, and an unknown
// amount or seasonal_amounts defers the check to apply.
func validateBudgetUsePrevSpendRemoval(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var stored types.Bool
	diags := req.State.GetAttribute(ctx, path.Root("use_prev_spend"), &stored)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if stored.IsNull() || stored.IsUnknown() {
		return
	}
	if !stored.ValueBool() {
		return
	}

	var planned types.Bool
	diags = req.Plan.GetAttribute(ctx, path.Root("use_prev_spend"), &planned)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if planned.IsNull() || planned.IsUnknown() {
		return
	}
	if planned.ValueBool() {
		return
	}

	amount, ok := getBudgetConfigFloat64(ctx, req.Config, "amount", &resp.Diagnostics)
	if !ok {
		return
	}
	if amount.IsUnknown() {
		return
	}
	if !amount.IsNull() {
		return
	}

	var seasonal types.List
	diags = req.Config.GetAttribute(ctx, path.Root("seasonal_amounts"), &seasonal)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if seasonal.IsUnknown() {
		return
	}
	if !seasonal.IsNull() && len(seasonal.Elements()) > 0 {
		return
	}

	resp.Diagnostics.AddAttributeError(
		path.Root("amount"),
		"Missing Budget Amount",
		"Turning use_prev_spend off needs the amount to keep: set amount, or seasonal_amounts. "+
			"Without use_prev_spend the amount is no longer last period's spend, and the DoiT API rejects the update without one.",
	)
}
