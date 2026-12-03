package float64decimal_test

import (
	"testing"

	"github.com/doitintl/terraform-provider-doit/tools/linters/float64decimal"
	"github.com/doitintl/terraform-provider-doit/tools/linters/internal/lintertest"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestFloat64Decimal(t *testing.T) {
	testdata := analysistest.TestData()
	lintertest.RunUniqueLines(t, testdata, float64decimal.Analyzer, "float64decimaltest")
}
