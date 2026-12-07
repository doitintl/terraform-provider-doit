package provider

import (
	"testing"
)

// dimensionsTypeSpellings are the values the normalizer tables combine: the
// four allocation spellings, ordinary types, an Attribute attribution tier
// (unrelated to the deprecated type) and the empty prior of an import.
var dimensionsTypeSpellings = []string{
	"attribution", "allocation_rule", "attribution_group", "allocation",
	"fixed", "label", "attribution_tier_1", "",
}

// wantNormalizedDimensionsType states rules 1-3 of normalizeDimensionsType
// independently of the implementation: keep equal values, keep the state
// value when it is the other spelling of the API value, otherwise use the
// current spelling of the API value.
func wantNormalizedDimensionsType(apiValue, stateValue string) string {
	sameObject := map[[2]string]bool{
		{"attribution", "allocation_rule"}:  true,
		{"allocation_rule", "attribution"}:  true,
		{"attribution_group", "allocation"}: true,
		{"allocation", "attribution_group"}: true,
	}
	switch {
	case apiValue == stateValue:
		return apiValue
	case sameObject[[2]string{apiValue, stateValue}]:
		return stateValue
	case apiValue == "attribution":
		return "allocation_rule"
	case apiValue == "attribution_group":
		return "allocation"
	default:
		return apiValue
	}
}

func TestNormalizeDimensionsTypeMatrix(t *testing.T) {
	t.Parallel()

	for _, apiValue := range dimensionsTypeSpellings {
		for _, stateValue := range dimensionsTypeSpellings {
			want := wantNormalizedDimensionsType(apiValue, stateValue)
			if got := normalizeDimensionsType(apiValue, stateValue); got != want {
				t.Errorf("normalizeDimensionsType(api %q, state %q) = %q, want %q", apiValue, stateValue, got, want)
			}
		}
	}
}

// The rows a reviewer looks for first, spelled out next to the matrix.
func TestNormalizeDimensionsTypeKeyRows(t *testing.T) {
	t.Parallel()

	for _, row := range []struct{ api, state, want string }{
		// Step 2 (API returns legacy): every configuration stays as configured.
		{"attribution", "attribution", "attribution"},
		{"attribution", "allocation_rule", "allocation_rule"},
		{"attribution_group", "attribution_group", "attribution_group"},
		{"attribution_group", "allocation", "allocation"},
		// Step 4 (API returns new): every configuration stays as configured.
		{"allocation_rule", "attribution", "attribution"},
		{"allocation_rule", "allocation_rule", "allocation_rule"},
		{"allocation", "attribution_group", "attribution_group"},
		{"allocation", "allocation", "allocation"},
		// Import, either API step: the current spelling.
		{"attribution", "", "allocation_rule"},
		{"allocation_rule", "", "allocation_rule"},
		{"attribution_group", "", "allocation"},
		{"allocation", "", "allocation"},
		// External change to another type: drift to the current spelling.
		{"attribution", "fixed", "allocation_rule"},
		{"fixed", "allocation_rule", "fixed"},
		// The two allocation types are different objects, not aliases.
		{"attribution_group", "allocation_rule", "allocation"},
		// Attribute attribution tiers are unrelated to "attribution".
		{"attribution_tier_1", "attribution", "attribution_tier_1"},
		{"attribution", "attribution_tier_1", "allocation_rule"},
		{"attribution_tier_2", "", "attribution_tier_2"},
	} {
		if got := normalizeDimensionsType(row.api, row.state); got != row.want {
			t.Errorf("normalizeDimensionsType(api %q, state %q) = %q, want %q", row.api, row.state, got, row.want)
		}
	}
}

func TestCanonicalDimensionsType(t *testing.T) {
	t.Parallel()

	for value, want := range map[string]string{
		"attribution":        "allocation_rule",
		"attribution_group":  "allocation",
		"allocation_rule":    "allocation_rule",
		"allocation":         "allocation",
		"fixed":              "fixed",
		"label":              "label",
		"attribution_tier_1": "attribution_tier_1",
		"":                   "",
	} {
		if got := canonicalDimensionsType(value); got != want {
			t.Errorf("canonicalDimensionsType(%q) = %q, want %q", value, got, want)
		}
	}
}

// The id of a filter, group, dimension or scope of the rule type is the type
// name itself ("attribution" / "allocation_rule"); every other id is a key or
// an object id and must never be rewritten or treated as an alias.
func TestNormalizeDimensionsID(t *testing.T) {
	t.Parallel()

	for _, row := range []struct {
		name               string
		apiID, stateID     string
		apiType, stateType string
		want               string
	}{
		{"legacy config, API legacy", "attribution", "attribution", "attribution", "attribution", "attribution"},
		{"new config, API legacy", "attribution", "allocation_rule", "attribution", "allocation_rule", "allocation_rule"},
		{"legacy config, API new", "allocation_rule", "attribution", "allocation_rule", "attribution", "attribution"},
		{"new config, API new", "allocation_rule", "allocation_rule", "allocation_rule", "allocation_rule", "allocation_rule"},
		// A mixed pair the user configured is kept as configured.
		{"mixed config, API legacy", "attribution", "attribution", "attribution", "allocation_rule", "attribution"},
		{"mixed config, API new", "allocation_rule", "attribution", "allocation_rule", "allocation_rule", "attribution"},
		// A rule element stored without an id (dimensions[*].id is
		// optional): the id takes the stored type's spelling.
		{"rule without prior id, legacy type, API new", "allocation_rule", "", "allocation_rule", "attribution", "attribution"},
		{"rule without prior id, new type, API legacy", "attribution", "", "attribution", "allocation_rule", "allocation_rule"},
		{"import, API legacy", "attribution", "", "attribution", "", "allocation_rule"},
		{"import, API new", "allocation_rule", "", "allocation_rule", "", "allocation_rule"},
		{"fixed changed to the rule type", "attribution", "service", "attribution", "fixed", "allocation_rule"},
		// A label keyed "attribution" changed to the rule type outside
		// Terraform: the id takes the type's spelling, never a mixed pair.
		{"label changed to the rule type, API legacy", "attribution", "attribution", "attribution", "label", "allocation_rule"},
		{"label changed to the rule type, API new", "allocation_rule", "attribution", "allocation_rule", "label", "allocation_rule"},
		{"label changed to the rule type, key allocation_rule", "attribution", "allocation_rule", "attribution", "label", "allocation_rule"},
		// Label keys are not aliases: a key changed outside Terraform is drift.
		{"label key allocation_rule to attribution", "attribution", "allocation_rule", "label", "label", "attribution"},
		{"label key attribution to allocation_rule", "allocation_rule", "attribution", "label", "label", "allocation_rule"},
		{"tag key attribution_group to allocation", "allocation", "attribution_group", "tag", "tag", "allocation"},
		// A rule changed to a label outside Terraform keeps the API's key.
		{"rule changed to a label", "attribution", "allocation_rule", "label", "allocation_rule", "attribution"},
		{"label key on import", "attribution", "", "label", "", "attribution"},
		{"tag key on import", "attribution_group", "", "tag", "", "attribution_group"},
		{"label key, prior equal", "attribution", "attribution", "label", "label", "attribution"},
		// Allocation ids pass through unchanged.
		{"allocation id on import", "aBcD1234", "", "attribution_group", "", "aBcD1234"},
		{"allocation id, API new type", "aBcD1234", "", "allocation", "", "aBcD1234"},
		{"allocation id changed outside Terraform", "zZz999", "aBcD1234", "allocation", "attribution_group", "zZz999"},
		{"fixed key on import", "service_description", "", "fixed", "", "service_description"},
		{"empty id", "", "", "attribution", "", ""},
	} {
		if got := normalizeDimensionsID(row.apiID, row.stateID, row.apiType, row.stateType); got != row.want {
			t.Errorf("%s: normalizeDimensionsID(%q, %q, %q, %q) = %q, want %q",
				row.name, row.apiID, row.stateID, row.apiType, row.stateType, got, row.want)
		}
	}
}

// For an allocation rule in the API, the stored type and id form the same
// spelling whenever the prior element was not a mixed pair the user
// configured, over every combination of API spelling and prior element.
func TestNormalizeDimensionsIDPairsWithType(t *testing.T) {
	t.Parallel()

	priorIDs := append([]string{"service", "x"}, dimensionsTypeSpellings...)
	for _, apiType := range []string{"attribution", "allocation_rule"} {
		for _, stateType := range dimensionsTypeSpellings {
			for _, stateID := range priorIDs {
				if isAllocationRuleType(stateType) && isAllocationRuleType(stateID) && stateID != stateType {
					continue // a mixed pair the user configured is kept
				}
				// The API pairs the rule type with an id in either spelling.
				for _, apiID := range []string{"attribution", "allocation_rule"} {
					gotType := normalizeDimensionsType(apiType, stateType)
					gotID := normalizeDimensionsID(apiID, stateID, apiType, stateType)
					if gotID != gotType {
						t.Errorf("API %s/%s, prior %q/%q: stored type %q with id %q",
							apiType, apiID, stateType, stateID, gotType, gotID)
					}
				}
			}
		}
	}
}

// For every other type the id is returned exactly as the API sends it.
func TestNormalizeDimensionsIDNeverRewritesOtherTypes(t *testing.T) {
	t.Parallel()

	for _, apiType := range []string{"label", "tag", "fixed", "attribution_group", "allocation", "attribution_tier_1"} {
		for _, apiID := range dimensionsTypeSpellings {
			for _, stateID := range dimensionsTypeSpellings {
				for _, stateType := range dimensionsTypeSpellings {
					if got := normalizeDimensionsID(apiID, stateID, apiType, stateType); got != apiID {
						t.Errorf("normalizeDimensionsID(%q, %q, %q, %q) = %q, want the API id",
							apiID, stateID, apiType, stateType, got)
					}
				}
			}
		}
	}
}

func TestCanonicalDimensionsID(t *testing.T) {
	t.Parallel()

	for _, row := range []struct{ id, typ, want string }{
		{"attribution", "attribution", "allocation_rule"},
		{"allocation_rule", "allocation_rule", "allocation_rule"},
		{"attribution", "label", "attribution"},
		{"grp123", "attribution_group", "grp123"},
		{"grp123", "allocation", "grp123"},
	} {
		if got := canonicalDimensionsID(row.id, row.typ); got != row.want {
			t.Errorf("canonicalDimensionsID(%q, %q) = %q, want %q", row.id, row.typ, got, row.want)
		}
	}
}

func TestPriorString(t *testing.T) {
	t.Parallel()

	values := []string{"a", "b"}
	for i, want := range []string{"a", "b", ""} {
		if got := priorString(values, i); got != want {
			t.Errorf("priorString(%v, %d) = %q, want %q", values, i, got, want)
		}
	}
	if got := priorString(nil, 0); got != "" {
		t.Errorf("priorString(nil, 0) = %q, want empty", got)
	}
}
