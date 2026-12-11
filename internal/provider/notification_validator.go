package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// destinationList is one list of delivery targets checked by validateDestinationLists.
type destinationList struct {
	name          string
	list          types.List
	caseSensitive bool
}

// validateDestinationLists requires one non-empty list and rejects empty and
// duplicate entries (emails compare case-insensitively). Unknown lists or
// elements defer the checks that depend on them.
func validateDestinationLists(basePath path.Path, lists []destinationList, noneDetail string, diags *diag.Diagnostics) {
	anyEntry := false // a known or unknown entry exists in some list
	for _, l := range lists {
		if l.list.IsUnknown() {
			anyEntry = true // might be non-empty
			continue
		}
		if l.list.IsNull() {
			continue
		}
		seen := map[string]bool{}
		for _, element := range l.list.Elements() {
			value, ok := element.(types.String)
			if !ok {
				continue
			}
			anyEntry = true
			if value.IsUnknown() {
				continue
			}
			listPath := basePath.AtName(l.name)
			if value.IsNull() || strings.TrimSpace(value.ValueString()) == "" {
				diags.AddAttributeError(listPath, "Invalid Destination", "Destination entries must not be null or empty.")
				continue
			}
			key := value.ValueString()
			if !l.caseSensitive {
				key = strings.ToLower(key)
			}
			if seen[key] {
				diags.AddAttributeError(listPath, "Duplicate Destination", fmt.Sprintf("%q is listed more than once.", value.ValueString()))
			}
			seen[key] = true
		}
	}

	if !anyEntry {
		diags.AddAttributeError(basePath, "No Destinations", noneDetail)
	}
}

// customerNotificationTrimmedValidator rejects values with leading or trailing
// whitespace: the API trims them, which would otherwise differ from the config.
type customerNotificationTrimmedValidator struct{}

var _ validator.String = customerNotificationTrimmedValidator{}

func (v customerNotificationTrimmedValidator) Description(_ context.Context) string {
	return "value must not have leading or trailing whitespace"
}

func (v customerNotificationTrimmedValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v customerNotificationTrimmedValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if value := req.ConfigValue.ValueString(); value != strings.TrimSpace(value) {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Value",
			fmt.Sprintf("Attribute %s must not have leading or trailing whitespace, got: %q", req.Path, value),
		)
	}
}
