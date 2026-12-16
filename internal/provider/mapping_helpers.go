package provider

import (
	"context"
	"strings"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/oapi-codegen/nullable"
)

// A fresh model can mean either a resource import or a data source read.
// Only the former applies resource defaults to omitted API fields.
type mappingTarget int

const (
	resourceMapping mappingTarget = iota
	dataSourceMapping
)

// filterBool keeps configured flags that the API does not reliably echo.
// Data sources have no prior values and expose an omitted flag as null.
func (target mappingTarget) filterBool(api *bool, prior []*bool, i int) types.Bool {
	if target == dataSourceMapping {
		return types.BoolPointerValue(api)
	}
	if i < len(prior) && prior[i] != nil {
		return types.BoolValue(*prior[i])
	}
	return types.BoolValue(api != nil && *api)
}

func (target mappingTarget) folderID(id *string) types.String {
	if target == resourceMapping && id == nil {
		return types.StringValue("root")
	}
	return types.StringPointerValue(id)
}

// mapStringSlice returns a known, iterable string list even when the API
// omitted the array. Callers that distinguish null must handle it first.
func mapStringSlice(ctx context.Context, values []string) (types.List, diag.Diagnostics) {
	return types.ListValueFrom(ctx, types.StringType, nonNilStrings(values))
}

func mapStringList(ctx context.Context, values *[]string) (types.List, diag.Diagnostics) {
	return mapStringSlice(ctx, sliceFromPointer(values))
}

// stringListPointer omits a null or unknown request field. A known empty list
// sends an explicit array. Unknown or null elements are conversion errors.
func stringListPointer(ctx context.Context, list types.List) (*[]string, diag.Diagnostics) {
	if list.IsNull() || list.IsUnknown() {
		return nil, nil
	}
	values := []string{}
	diags := list.ElementsAs(ctx, &values, false)
	if diags.HasError() {
		return nil, diags
	}
	return &values, diags
}

func sliceFromPointer[T any](p *[]T) []T {
	if p == nil {
		return []T{}
	}
	return *p
}

// nonNilStrings keeps an empty array distinct from null in state and requests.
func nonNilStrings(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func intPointerToInt64(v *int) types.Int64 {
	if v == nil {
		return types.Int64Null()
	}
	return types.Int64Value(int64(*v))
}

// int64ToIntPointer returns nil for null and for unknown: an omitted resend
// control that is not stored plans unknown, and there is nothing to send.
func int64ToIntPointer(v types.Int64) *int {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	return new(int(v.ValueInt64()))
}

// int64ToNullableInt returns an explicit null for null and for unknown (an
// omitted control that is not stored).
func int64ToNullableInt(v types.Int64) nullable.Nullable[int] {
	if v.IsNull() || v.IsUnknown() {
		return nullable.NewNullNullable[int]()
	}
	return valueToNullable(int(v.ValueInt64()))
}

// keepSpellingIfEqualFold returns prior when it is known and equals apiValue
// apart from case, and apiValue otherwise. Used for the Azure ids and names
// that the API compares without case (Cloud Connect management groups, billing
// subscriptions).
func keepSpellingIfEqualFold(prior types.String, apiValue string) types.String {
	if !prior.IsNull() && !prior.IsUnknown() && strings.EqualFold(prior.ValueString(), apiValue) {
		return prior
	}
	return types.StringValue(apiValue)
}

// mapPtrSlice converts the elements of an optional API list. A nil list gives nil.
func mapPtrSlice[S, D any](in *[]S, convert func(S) D) []D {
	if in == nil {
		return nil
	}
	out := make([]D, 0, len(*in))
	for _, item := range *in {
		out = append(out, convert(item))
	}
	return out
}

// moneyAttrs builds the attribute map shared by every generated Money-shaped
// nested object ({amount, currency}), regardless of which schema or nesting
// path generated the Go type that wraps it.
func moneyAttrs(amount, currency string) map[string]attr.Value {
	return map[string]attr.Value{
		"amount":   types.StringValue(amount),
		"currency": types.StringValue(currency),
	}
}

// buildObjectList maps a slice of API items into a Terraform list of a
// generated nested-object value type, defaulting to an empty (never null)
// list when there are no items, per the Computed-Only List Attributes rule.
func buildObjectList[V attr.Value](elemType attr.Type, attrTypes map[string]attr.Type, n int, attrsAt func(i int) (map[string]attr.Value, diag.Diagnostics), newFn func(map[string]attr.Type, map[string]attr.Value) (V, diag.Diagnostics)) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics

	if n == 0 {
		return types.ListValueMust(elemType, []attr.Value{}), diags
	}

	vals := make([]attr.Value, 0, n)
	for i := range n {
		a, d := attrsAt(i)
		diags.Append(d...)
		v, d := newFn(attrTypes, a)
		diags.Append(d...)
		vals = append(vals, v)
	}

	list, d := types.ListValue(elemType, vals)
	diags.Append(d...)
	return list, diags
}

// mapEnumPointerValue converts a typed enum pointer to types.String.
// Works for any ~string enum type.
func mapEnumPointerValue[T ~string](v *T) types.String {
	if v != nil {
		return types.StringValue(string(*v))
	}
	return types.StringNull()
}

// buildMoneyValue constructs a nested Money object with its generated
// constructor, preserving a missing Money as a null object.
func buildMoneyValue[V attr.Value](m *models.Money, attrTypes map[string]attr.Type, newFn func(map[string]attr.Type, map[string]attr.Value) (V, diag.Diagnostics), newNullFn func() V) (V, diag.Diagnostics) {
	if m == nil {
		return newNullFn(), nil
	}
	return newFn(attrTypes, moneyAttrs(m.Amount, m.Currency))
}
