package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_allocation"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

const (
	splitTypeAllocationRule = "allocation_rule"
	splitTypeUnallocated    = "unallocated"
	splitModeCustom         = "custom"
	splitModeProportional   = "proportional"
)

// allocationSplitsValidator checks the structure of each split, as the API states it:
//   - an origin or target of type "allocation_rule" needs an id; "unallocated" has none;
//   - targets carry a value in "custom" mode and only there;
//   - only a "proportional" split may have a driver.
//
// Rules that depend on the group (targets must be rules of this allocation, a rule
// may not receive from one split and be the origin of another, an origin is split
// once) are left to the API, which rejects them with a clear message. The API does
// not check that custom values total 1, so neither does this validator.
var _ validator.List = allocationSplitsValidator{}

type allocationSplitsValidator struct{}

func (v allocationSplitsValidator) Description(_ context.Context) string {
	return "validates that allocation_rule origins and targets have an id and unallocated ones do not, " +
		"that target values are set exactly in custom mode, and that only proportional splits have a driver"
}

func (v allocationSplitsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v allocationSplitsValidator) ValidateList(_ context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	for i, elem := range req.ConfigValue.Elements() {
		split, ok := elem.(resource_allocation.SplitsValue)
		if !ok {
			continue
		}
		if split.IsNull() || split.IsUnknown() {
			continue
		}
		splitPath := req.Path.AtListIndex(i)
		validateAllocationSplitDriver(splitPath, split.Mode, split.Driver, resp)
		validateAllocationSplitOrigin(splitPath.AtName("origin"), split.Origin, resp)
		validateAllocationSplitTargets(splitPath.AtName("targets"), split.Mode, split.Targets, resp)
	}
}

func validateAllocationSplitDriver(splitPath path.Path, mode basetypes.StringValue, driver resource_allocation.DriverValue, resp *validator.ListResponse) {
	if mode.IsUnknown() || driver.IsUnknown() {
		return
	}
	if mode.IsNull() || driver.IsNull() {
		return
	}
	if mode.ValueString() != splitModeProportional {
		resp.Diagnostics.AddAttributeError(
			splitPath.AtName("driver"),
			"Invalid Allocation Split",
			fmt.Sprintf("Only a %q split may have a driver; this split has mode %q. Remove driver or use mode %q.",
				splitModeProportional, mode.ValueString(), splitModeProportional),
		)
	}
}

func validateAllocationSplitOrigin(originPath path.Path, origin resource_allocation.OriginValue, resp *validator.ListResponse) {
	if origin.IsNull() || origin.IsUnknown() {
		return
	}
	validateAllocationSplitBucketID(originPath, "origin", origin.OriginType, origin.Id, resp)
}

func validateAllocationSplitTargets(targetsPath path.Path, mode basetypes.StringValue, targets basetypes.ListValue, resp *validator.ListResponse) {
	if targets.IsNull() || targets.IsUnknown() {
		return
	}
	for i, elem := range targets.Elements() {
		target, ok := elem.(resource_allocation.TargetsValue)
		if !ok {
			continue
		}
		if target.IsNull() || target.IsUnknown() {
			continue
		}
		targetPath := targetsPath.AtListIndex(i)
		validateAllocationSplitBucketID(targetPath, "target", target.TargetsType, target.Id, resp)
		validateAllocationSplitTargetValue(targetPath, mode, target.Value, resp)
	}
}

// validateAllocationSplitBucketID checks that an origin or target names a rule by id
// exactly when its type is "allocation_rule". The API treats an empty id as no id:
// it rejects one on an "allocation_rule" bucket and stores none on an "unallocated"
// one. An empty id on an "unallocated" bucket is still rejected here, because Read
// would then return no id and the configured "" would drift.
func validateAllocationSplitBucketID(bucketPath path.Path, what string, bucketType, id basetypes.StringValue, resp *validator.ListResponse) {
	if bucketType.IsUnknown() || id.IsUnknown() {
		return
	}
	if bucketType.IsNull() {
		return
	}
	switch bucketType.ValueString() {
	case splitTypeAllocationRule:
		if id.IsNull() || id.ValueString() == "" {
			resp.Diagnostics.AddAttributeError(
				bucketPath.AtName("id"),
				"Missing Allocation Split Rule ID",
				fmt.Sprintf("A split %s of type %q must set id to the id of one of the group's rules (the allocation the rule references).",
					what, splitTypeAllocationRule),
			)
		}
	case splitTypeUnallocated:
		if !id.IsNull() {
			resp.Diagnostics.AddAttributeError(
				bucketPath.AtName("id"),
				"Invalid Allocation Split Rule ID",
				fmt.Sprintf("A split %s of type %q is the group's unallocated costs and must not set id.", what, splitTypeUnallocated),
			)
		}
	}
}

// validateAllocationSplitTargetValue checks that a target has a value in custom mode
// and none in any other mode.
func validateAllocationSplitTargetValue(targetPath path.Path, mode basetypes.StringValue, value basetypes.Float64Value, resp *validator.ListResponse) {
	if mode.IsUnknown() || value.IsUnknown() {
		return
	}
	if mode.IsNull() {
		return
	}
	isCustom := mode.ValueString() == splitModeCustom
	if isCustom && value.IsNull() {
		resp.Diagnostics.AddAttributeError(
			targetPath.AtName("value"),
			"Missing Allocation Split Target Value",
			fmt.Sprintf("Every target of a %q split must set value, its share as a fraction (0.3 is 30%%).", splitModeCustom),
		)
	}
	if !isCustom && !value.IsNull() {
		resp.Diagnostics.AddAttributeError(
			targetPath.AtName("value"),
			"Invalid Allocation Split Target Value",
			fmt.Sprintf("Only targets of a %q split may set value; this split has mode %q.", splitModeCustom, mode.ValueString()),
		)
	}
}
