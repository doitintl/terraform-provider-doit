package provider_test

import (
	"fmt"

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
