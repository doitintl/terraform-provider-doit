package provider

import (
	"math/big"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

// preserveCostAnomalyAmount keeps the amount in state when it has the same
// value as the API's. The API always answers with two decimals ("100" →
// "100.00"), so taking its spelling would drift from a config that omits them.
func preserveCostAnomalyAmount(prior types.String, apiAmount string) types.String {
	if !prior.IsUnknown() && !prior.IsNull() && costAnomalyAmountsEqual(prior.ValueString(), apiAmount) {
		return prior
	}
	return types.StringValue(apiAmount)
}

func costAnomalyAmountsEqual(a, b string) bool {
	ra, ok := new(big.Rat).SetString(a)
	if !ok {
		return false
	}
	rb, ok := new(big.Rat).SetString(b)
	if !ok {
		return false
	}
	return ra.Cmp(rb) == 0
}
