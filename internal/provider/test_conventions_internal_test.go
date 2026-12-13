package provider

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// isGoTestFunc reports whether name matches Go's testing package test-function
// naming rule ("Test" optionally followed by a non-lowercase rune).
func isGoTestFunc(name string) bool {
	if !strings.HasPrefix(name, "Test") {
		return false
	}
	if len(name) == len("Test") {
		return true
	}
	r, _ := utf8.DecodeRuneInString(name[len("Test"):])
	return !unicode.IsLower(r)
}

// checkTestFileSeparation parses every *_test.go file in dir and returns
// convention violations:
//   - *_internal_test.go files must not define any TestAcc* function.
//   - non-*_internal_test.go test files must not define any non-TestAcc* Test*
//     function (except TestMain in provider_test.go).
func checkTestFileSeparation(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	fset := token.NewFileSet()
	var violations []string

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, "_test.go") {
			continue
		}

		file, parseErr := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if parseErr != nil {
			return nil, fmt.Errorf("parse %s: %w", name, parseErr)
		}

		isInternal := strings.HasSuffix(name, "_internal_test.go")

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil {
				continue
			}
			fnName := fn.Name.Name
			if !isGoTestFunc(fnName) {
				continue
			}

			isAcc := strings.HasPrefix(fnName, "TestAcc")
			if isInternal {
				if isAcc {
					violations = append(violations, fmt.Sprintf(
						"%s: acceptance test %s must not be in a *_internal_test.go file (move to a *_test.go file)",
						name, fnName,
					))
				}
				continue
			}

			if fnName == "TestMain" && name == "provider_test.go" {
				continue
			}
			if !isAcc {
				violations = append(violations, fmt.Sprintf(
					"%s: unit test %s must be in a *_internal_test.go file",
					name, fnName,
				))
			}
		}
	}

	return violations, nil
}

// TestTestFileSeparation enforces the strict filename boundary between unit
// tests (*_internal_test.go) and acceptance tests (*_test.go) in
// internal/provider/.
func TestTestFileSeparation(t *testing.T) {
	t.Parallel()

	violations, err := checkTestFileSeparation(".")
	if err != nil {
		t.Fatalf("checkTestFileSeparation failed: %v", err)
	}
	if len(violations) > 0 {
		t.Errorf("test file separation violations (%d):\n  %s",
			len(violations), strings.Join(violations, "\n  "))
	}
}

func TestCheckTestFileSeparation_DetectsViolations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name: "valid separation",
			files: map[string]string{
				"provider_test.go": `package provider_test
import "testing"
func TestMain(m *testing.M) {}
`,
				"foo_resource_test.go": `package provider_test
import "testing"
type helper struct{}
func (helper) TestMethod() {}
func TestAccFoo_Basic(t *testing.T) {}
func TestingHelper() {}
`,
				"foo_internal_test.go": `package provider
import "testing"
func TestFoo_Unit(t *testing.T) {}
`,
				"acc_helpers_test.go": `package provider_test
func helperFunc() {}
`,
				"foo.go": `package provider
func TestNotATestFile() {}
`,
			},
			want: nil,
		},
		{
			name: "acceptance test in _internal_test.go",
			files: map[string]string{
				"foo_internal_test.go": `package provider
import "testing"
func TestAccFoo_Bad(t *testing.T) {}
`,
			},
			want: []string{
				"foo_internal_test.go: acceptance test TestAccFoo_Bad must not be in a *_internal_test.go file (move to a *_test.go file)",
			},
		},
		{
			name: "unit-only test in non-internal _test.go",
			files: map[string]string{
				"foo_test.go": `package provider
import "testing"
func TestFoo_Unit(t *testing.T) {}
`,
			},
			want: []string{
				"foo_test.go: unit test TestFoo_Unit must be in a *_internal_test.go file",
			},
		},
		{
			name: "mixed acceptance and unit tests in _test.go",
			files: map[string]string{
				"mixed_test.go": `package provider_test
import "testing"
func TestAccMixed(t *testing.T) {}
func TestMixed_Unit(t *testing.T) {}
`,
			},
			want: []string{
				"mixed_test.go: unit test TestMixed_Unit must be in a *_internal_test.go file",
			},
		},
		{
			name: "TestMain outside provider_test.go",
			files: map[string]string{
				"other_test.go": `package provider_test
import "testing"
func TestMain(m *testing.M) {}
`,
			},
			want: []string{
				"other_test.go: unit test TestMain must be in a *_internal_test.go file",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			for filename, content := range tc.files {
				if err := os.WriteFile(filepath.Join(dir, filename), []byte(content), 0o600); err != nil {
					t.Fatalf("write %s: %v", filename, err)
				}
			}

			got, err := checkTestFileSeparation(dir)
			if err != nil {
				t.Fatalf("checkTestFileSeparation failed: %v", err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("violations =\n  %v\nwant:\n  %v", got, tc.want)
			}
		})
	}
}
