package provider

import (
	"math"
	"math/big"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// configFloat64 is the Float64 a configuration literal of v decodes to: Terraform
// parses number literals at 512-bit precision, not as a float64.
func configFloat64(t *testing.T, v *float64) types.Float64 {
	t.Helper()
	if v == nil {
		return types.Float64Null()
	}
	bf, _, err := big.ParseFloat(strconv.FormatFloat(*v, 'g', -1, 64), 10, 512, big.ToNearestEven)
	if err != nil {
		t.Fatal(err)
	}
	val, err := types.Float64Type.ValueFromTerraform(t.Context(), tftypes.NewValue(tftypes.Number, bf))
	if err != nil {
		t.Fatal(err)
	}
	return val.(types.Float64)
}

var float64DecimalTestValues = []float64{0.3, 0.7, 0.1, 0.2, 0.5, 1, 0, -10.1, 1234.56, 0.3333333333333333, 1e-7, 1e21, 5e-324, math.MaxFloat64}

func TestFloat64Decimal(t *testing.T) {
	for _, v := range float64DecimalTestValues {
		t.Run(strconv.FormatFloat(v, 'g', -1, 64), func(t *testing.T) {
			got := float64Decimal(v)
			if want := configFloat64(t, &v); !got.Equal(want) {
				t.Errorf("got %s, want the configuration form %s", got, want)
			}
			if got.ValueFloat64() != v {
				t.Errorf("ValueFloat64() = %v, want %v", got.ValueFloat64(), v)
			}
		})
	}
	// The binary float64 is a different number unless it is exact in binary.
	if binary := types.Float64Value(0.3); binary.Equal(configFloat64(t, new(0.3))) {
		t.Fatal("types.Float64Value(0.3) equals the configuration 0.3; the helpers would not be needed")
	}
	// JSON cannot carry infinities; they keep the types.Float64Value form.
	for _, v := range []float64{math.Inf(1), math.Inf(-1)} {
		if got := float64Decimal(v); !got.Equal(types.Float64Value(v)) {
			t.Errorf("float64Decimal(%v) = %s, want %s", v, got, types.Float64Value(v))
		}
	}
}

func TestFloat64DecimalPointer(t *testing.T) {
	if got := float64DecimalPointer(nil); !got.IsNull() {
		t.Errorf("nil: got %s, want null", got)
	}
	if got, want := float64DecimalPointer(new(0.3)), configFloat64(t, new(0.3)); !got.Equal(want) {
		t.Errorf("got %s, want the configuration form %s", got, want)
	}
}

func TestFloat64DecimalList(t *testing.T) {
	got, diags := float64DecimalList(nil)
	if diags.HasError() || !got.IsNull() {
		t.Errorf("nil: got %s, %v; want a null list", got, diags)
	}

	got, diags = float64DecimalList([]float64{})
	if diags.HasError() || got.IsNull() || len(got.Elements()) != 0 {
		t.Errorf("empty: got %s, %v; want an empty list", got, diags)
	}

	got, diags = float64DecimalList(float64DecimalTestValues)
	if diags.HasError() {
		t.Fatalf("float64DecimalList: %v", diags)
	}
	elems := make([]attr.Value, len(float64DecimalTestValues))
	for i := range float64DecimalTestValues {
		elems[i] = configFloat64(t, &float64DecimalTestValues[i])
	}
	if want := types.ListValueMust(types.Float64Type, elems); !got.Equal(want) {
		t.Errorf("got %s, want the configuration form %s", got, want)
	}
}
