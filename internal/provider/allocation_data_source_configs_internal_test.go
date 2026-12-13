package provider_test

import (
	"regexp"
	"testing"
)

func TestAllocationDataSourceGroupConfigs_UniqueChildNames(t *testing.T) {
	childName := regexp.MustCompile(`(?s)action\s*=\s*"create"\s+name\s*=\s*"([^"]+)"`)
	for _, tc := range []struct {
		name   string
		config func(string) string
	}{
		{"group", testAccAllocationDataSourceGroupConfig},
		{"group with value extraction", testAccAllocationDataSourceGroupValueExtractionConfig},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first := childName.FindStringSubmatch(tc.config("parent-one"))
			second := childName.FindStringSubmatch(tc.config("parent-two"))
			if len(first) != 2 || len(second) != 2 {
				t.Fatal("could not find inline allocation names in generated configs")
			}
			if first[1] == second[1] {
				t.Errorf("different parent allocations use the same inline child name %q", first[1])
			}
		})
	}
}
