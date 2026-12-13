package provider_test

import "testing"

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
