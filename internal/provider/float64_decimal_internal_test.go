package provider

import (
	"math"
	"math/rand/v2"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// literalFloat64 is the Float64 the provider receives for a number written as
// the decimal literal in the wire JSON Terraform sends. A protocol
// DynamicValue parses it as the protocol does, independently of the code under
// test.
func literalFloat64(t *testing.T, literal string) types.Float64 {
	t.Helper()
	tv, err := tfprotov6.DynamicValue{JSON: []byte(literal)}.Unmarshal(tftypes.Number)
	if err != nil {
		t.Fatal(err)
	}
	val, err := types.Float64Type.ValueFromTerraform(t.Context(), tv)
	if err != nil {
		t.Fatal(err)
	}
	return val.(types.Float64)
}

// configFloat64 is the Float64 a configuration literal of v's shortest decimal
// spelling decodes to.
func configFloat64(t *testing.T, v *float64) types.Float64 {
	t.Helper()
	if v == nil {
		return types.Float64Null()
	}
	return literalFloat64(t, strconv.FormatFloat(*v, 'g', -1, 64))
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

// TestFloat64DecimalAnyFloat checks random float64 bit patterns, so every
// exponent and magnitude is covered: the value equals the configuration literal
// of the shortest spelling and converts back to the same float64.
func TestFloat64DecimalAnyFloat(t *testing.T) {
	r := rand.New(rand.NewPCG(528, 531))
	for range 100_000 {
		v := math.Float64frombits(r.Uint64())
		if math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		got := float64Decimal(v)
		if want := configFloat64(t, &v); !got.Equal(want) {
			t.Fatalf("%v: got %s, want the configuration form %s", v, got, want)
		}
		if got.ValueFloat64() != v {
			t.Fatalf("%v: ValueFloat64() = %v", v, got.ValueFloat64())
		}
	}
	// An integer up to 2^53 in magnitude is its own shortest spelling, so its
	// literal written in full matches.
	for range 100_000 {
		n := r.Int64N(1<<54+1) - 1<<53
		want := literalFloat64(t, strconv.FormatInt(n, 10))
		if got := float64Decimal(float64(n)); !got.Equal(want) {
			t.Fatalf("%d: got %s, want the literal %d", n, got, n)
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
