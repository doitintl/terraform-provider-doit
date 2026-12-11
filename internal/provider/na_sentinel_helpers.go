package provider

import "strings"

// isNAFallback reports whether v is a NullFallback sentinel of the form "[... N/A]"
// as defined in the Cloud Analytics metadata keymap (metadata_keymap.go).
// The API (null_fallback.go StripNullFallback) silently removes these sentinels from
// filter values and converts them to includeNull=true. We use this check to restore
// them on read, preserving round-trip fidelity without importing the internal keymap.
func isNAFallback(v string) bool {
	return strings.HasPrefix(v, "[") && strings.HasSuffix(v, " N/A]")
}

// mergeSentinelValues merges API-returned values with the prior state to restore
// any NullFallback sentinels that the API strips during normalization.
//
// apiValues are the values returned by the API for a single filter/scope.
// stateVals are the values from the prior Terraform state for the same filter/scope.
// apiIncludeNull is the include_null flag returned by the API.
//
// Algorithm:
//  1. Build a set of apiValues for O(1) lookup.
//  2. Walk stateVals in order (preserving prior-state ordering):
//     - If the value is in apiValues: keep it and mark it as placed.
//     - Else if apiIncludeNull=true and it is a sentinel: restore it in-place.
//     - Otherwise: flag that a non-sentinel value disappeared.
//  3. If a non-sentinel disappeared AND API returned nothing: fall back to
//     the full state list (legacy behaviour for filters the API wiped entirely).
//  4. Append any apiValues not already placed (genuinely new values from the API),
//     in their API-returned order.
//
// Walking stateVals first (step 2) ensures sentinels are placed at their original
// indices, preventing order-sensitive drift in Terraform ListAttributes.
func mergeSentinelValues(apiValues []string, stateVals []string, apiIncludeNull bool) []string {
	apiValueSet := make(map[string]bool, len(apiValues))
	for _, v := range apiValues {
		apiValueSet[v] = true
	}

	// Walk prior state in order: keep API-present values and restore stripped sentinels.
	result := make([]string, 0, len(stateVals)+len(apiValues))
	usedAPIValues := make(map[string]bool, len(apiValues))
	hasLostNonSentinel := false

	for _, sv := range stateVals {
		if apiValueSet[sv] {
			// Value still returned by API: keep it at its original position.
			result = append(result, sv)
			usedAPIValues[sv] = true
		} else if apiIncludeNull && isNAFallback(sv) {
			// Sentinel was stripped by API normalization: restore it in-place.
			result = append(result, sv)
		} else if !isNAFallback(sv) {
			// A non-sentinel value disappeared according to the API.
			// (A sentinel that was not restored — because apiIncludeNull=false —
			// is intentionally dropped and does NOT trigger the full-state fallback.)
			hasLostNonSentinel = true
		}
	}

	if hasLostNonSentinel && len(apiValues) == 0 {
		// API returned nothing at all and a non-sentinel is missing:
		// fall back to preserving the full state list (legacy behaviour).
		return stateVals
	}

	// Append any API values not already placed (genuinely new entries),
	// preserving the API's ordering for these new entries.
	for _, v := range apiValues {
		if !usedAPIValues[v] {
			result = append(result, v)
		}
	}

	return result
}
