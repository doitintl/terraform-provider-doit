package provider_test

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
)

// Shared knownvalue.Check matchers used by both the main acceptance suite and
// the onboarding acceptance suite.

// nonEmptyList passes for a list with at least one element.
type nonEmptyList struct{}

func (nonEmptyList) CheckValue(other any) error {
	list, ok := other.([]any)
	if !ok {
		return fmt.Errorf("expected []any value for nonEmptyList check, got: %T", other)
	}
	if len(list) == 0 {
		return fmt.Errorf("expected a non-empty list")
	}
	return nil
}

func (nonEmptyList) String() string { return "non-empty list" }

// anyListElement passes when at least one element of a list passes check.
type anyListElement struct {
	check knownvalue.Check
}

func (c anyListElement) CheckValue(other any) error {
	list, ok := other.([]any)
	if !ok {
		return fmt.Errorf("expected []any value for anyListElement check, got: %T", other)
	}
	for _, element := range list {
		if c.check.CheckValue(element) == nil {
			return nil
		}
	}
	return fmt.Errorf("no element of the list matches %s", c.check)
}

func (c anyListElement) String() string { return "any element: " + c.check.String() }
