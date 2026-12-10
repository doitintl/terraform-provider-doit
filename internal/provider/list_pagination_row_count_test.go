package provider_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// checkListPaginationRowCounts compares the row_count and the number of items
// of a list data source's first page and of the read from its page token. A
// total from the API is the same for both reads; without one, row_count is
// the number of items each read fetched.
func checkListPaginationRowCounts(firstRowCount, firstItems, tokenRowCount, tokenItems string, apiTotal bool) error {
	if apiTotal {
		if firstRowCount != tokenRowCount {
			return fmt.Errorf("row_count of the first page = %q, of the read from the token = %q, want the same total", firstRowCount, tokenRowCount)
		}
		return nil
	}
	if firstRowCount != firstItems {
		return fmt.Errorf("row_count of the first page = %q, want its %s items", firstRowCount, firstItems)
	}
	if tokenRowCount != tokenItems {
		return fmt.Errorf("row_count of the read from the token = %q, want its %s items", tokenRowCount, tokenItems)
	}
	return nil
}

// testCheckListPaginationRowCounts runs checkListPaginationRowCounts on the
// data sources firstAddr (the first page) and tokenAddr (the read from its
// page token).
func testCheckListPaginationRowCounts(firstAddr, tokenAddr string, apiTotal bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		first, ok := s.RootModule().Resources[firstAddr]
		if !ok {
			return fmt.Errorf("resource %s not found", firstAddr)
		}
		token, ok := s.RootModule().Resources[tokenAddr]
		if !ok {
			return fmt.Errorf("resource %s not found", tokenAddr)
		}
		f, t := first.Primary.Attributes, token.Primary.Attributes
		return checkListPaginationRowCounts(f["row_count"], f["items.#"], t["row_count"], t["items.#"], apiTotal)
	}
}

func TestCheckListPaginationRowCounts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                                                 string
		firstRowCount, firstItems, tokenRowCount, tokenItems string
		apiTotal                                             bool
		wantErr                                              bool
	}{
		{"API total, same for both reads", "3", "1", "3", "2", true, false},
		{"API total, reads disagree", "3", "1", "2", "2", true, true},
		{"no API total, each read reports its items", "1", "1", "2", "2", false, false},
		{"no API total, the read from the token misreports", "1", "1", "1", "2", false, true},
		{"no API total, the first page misreports", "3", "1", "2", "2", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := checkListPaginationRowCounts(tc.firstRowCount, tc.firstItems, tc.tokenRowCount, tc.tokenItems, tc.apiTotal)
			if (err != nil) != tc.wantErr {
				t.Errorf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
