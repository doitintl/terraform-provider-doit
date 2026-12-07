package provider

// dimensionsTypeAliases is a bidirectional map between the legacy dimension
// type names and their replacements.
//
// Background: CMP-36999 introduced "allocation" and "allocation_rule" as the
// new names for "attribution_group" and "attribution". CMP-51621 retires the
// legacy names in steps: the API accepts both spellings in requests, returns
// the legacy one for a while (report configurations) or already the new one
// (dimensions), then returns only the new one, and finally rejects the legacy
// one. Allocations and attributions are the same backend object, so the API
// cannot remember which spelling a client sent.
//
// The normalization functions below keep the configured spelling in state
// whichever spelling the API returns, so neither direction of that switch
// shows up as a Terraform diff.
var dimensionsTypeAliases = map[string]string{
	"allocation":        "attribution_group",
	"allocation_rule":   "attribution",
	"attribution_group": "allocation",
	"attribution":       "allocation_rule",
}

// canonicalDimensionsTypes maps each legacy dimension type to its replacement.
var canonicalDimensionsTypes = map[string]string{
	"attribution":       "allocation_rule",
	"attribution_group": "allocation",
}

// canonicalDimensionsType returns the current spelling of a dimension type:
// "attribution" becomes "allocation_rule", "attribution_group" becomes
// "allocation", and every other value (including "attribution_tier_1", which
// is unrelated) is returned unchanged.
func canonicalDimensionsType(value string) string {
	if canonical, ok := canonicalDimensionsTypes[value]; ok {
		return canonical
	}
	return value
}

// normalizeDimensionsType returns the value that should be stored in Terraform
// state for a dimension type field. It compares the API response value with
// the value currently in state (which reflects what the user configured):
//
//  1. The API value equals the state value: keep it. A legacy configuration
//     against an API that returns the legacy spelling stays legacy.
//  2. The state value is the alias of the API value: keep the state value, so
//     the configured spelling survives an API that returns the other one.
//  3. Anything else: the current spelling of the API value. This covers
//     import and elements without a prior value (stateValue is empty), where
//     the provider must not write a legacy value it would then warn about, and
//     external changes to another type, which show up as drift. Non-alias
//     values ("fixed", "label", ...) are returned unchanged.
func normalizeDimensionsType(apiValue, stateValue string) string {
	if apiValue == stateValue {
		return apiValue
	}

	if alias, ok := dimensionsTypeAliases[stateValue]; ok && alias == apiValue {
		return stateValue
	}

	return canonicalDimensionsType(apiValue)
}

// normalizeDimensionsID returns the value that should be stored in Terraform
// state for the id that goes with a dimension type. Rules 1 and 2 of
// normalizeDimensionsType apply unchanged. Rule 3 rewrites a legacy id only
// when apiType is the allocation rule type ("attribution" or
// "allocation_rule"): only there is the id the type name itself. Every other
// id is a key or an object id ("attribution" can be the key of a label, and an
// "attribution_group" id is an allocation id) and is kept as the API returns it.
func normalizeDimensionsID(apiID, stateID, apiType string) string {
	if apiID == stateID {
		return apiID
	}

	if alias, ok := dimensionsTypeAliases[stateID]; ok && alias == apiID {
		return stateID
	}

	if canonicalDimensionsType(apiType) == "allocation_rule" {
		return canonicalDimensionsType(apiID)
	}

	return apiID
}

// canonicalDimensionsID returns the id a data source exposes for the dimension
// type apiType: the current spelling of the id when the type is the
// allocation rule type, otherwise the id unchanged (see normalizeDimensionsID).
func canonicalDimensionsID(apiID, apiType string) string {
	return normalizeDimensionsID(apiID, "", apiType)
}

// priorString returns values[i], or "" when the prior list has no element i,
// so an element that is new to the state still goes through the normalizers.
func priorString(values []string, i int) string {
	if i < len(values) {
		return values[i]
	}
	return ""
}
