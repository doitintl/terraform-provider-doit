package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	maxNameLength        = 256
	maxDescriptionLength = 2500
)

// Reports, allocations (single, group, and the rules inside a group) and custom metrics
// share one limit: name up to 256 and description up to 2500 characters. The generated
// validators come from maxLength in the spec, so this test fails when a sync drops or
// changes a limit.
func TestNameAndDescriptionLengthLimits(t *testing.T) {
	t.Parallel()
	testNameAndDescriptionLengthLimits(t, false)
}

// The API counts characters, so a name of 100 Japanese characters (300 bytes) is valid.
func TestNameAndDescriptionLengthLimitsCountCharacters(t *testing.T) {
	t.Parallel()
	testNameAndDescriptionLengthLimits(t, true)
}

func testNameAndDescriptionLengthLimits(t *testing.T, multiByte bool) {
	t.Helper()

	ctx := t.Context()
	character := "a"
	if multiByte {
		// 3 bytes each: a byte count rejects these well below the limit.
		character = "あ"
	}

	allocationAttributes := resourceSchemaForTest(ctx, &allocationResource{}).Attributes
	groupRule, ok := allocationAttributes["rules"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("rules is %T, want schema.ListNestedAttribute", allocationAttributes["rules"])
	}

	tests := []struct {
		name       string
		attributes map[string]schema.Attribute
	}{
		{"report", resourceSchemaForTest(ctx, &reportResource{}).Attributes},
		{"allocation", allocationAttributes},
		{"allocation group rule", groupRule.NestedObject.Attributes},
		{"custom metric", resourceSchemaForTest(ctx, &customMetricResource{}).Attributes},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			for attribute, limit := range map[string]int{"name": maxNameLength, "description": maxDescriptionLength} {
				stringAttribute, ok := tc.attributes[attribute].(schema.StringAttribute)
				if !ok {
					t.Fatalf("%s is %T, want schema.StringAttribute", attribute, tc.attributes[attribute])
				}

				for _, value := range []struct {
					label string
					value string
					valid bool
				}{
					{"at the limit", strings.Repeat(character, limit), true},
					{"over the limit", strings.Repeat(character, limit+1), false},
				} {
					if got := stringValidatorsAccept(ctx, t, stringAttribute.Validators, attribute, value.value); got != value.valid {
						t.Errorf("%s %s: accepted = %t, want %t", attribute, value.label, got, value.valid)
					}
				}
			}
		})
	}
}

// stringValidatorsAccept reports whether every validator accepts value.
func stringValidatorsAccept(ctx context.Context, t *testing.T, validators []validator.String, attribute, value string) bool {
	t.Helper()

	for _, candidate := range validators {
		response := &validator.StringResponse{}
		candidate.ValidateString(ctx, validator.StringRequest{Path: path.Root(attribute), ConfigValue: types.StringValue(value)}, response)
		if response.Diagnostics.HasError() {
			return false
		}
	}

	return true
}
