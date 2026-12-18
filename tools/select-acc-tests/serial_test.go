package main

import (
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// serialFixture has three resources:
//   - customer: only serial tests (resource.Test), one of them through a closure;
//   - label: one serial test and one parallel test;
//   - alert: only parallel tests.
//
// It also has an onboarding test that calls resource.Test, which belongs to the
// onboarding workflow and is never serial in the main suite, and a test file that
// imports the resource package under another name.
func serialFixture() map[string]string {
	return map[string]string{
		"go.mod": "module github.com/doitintl/terraform-provider-doit\n\ngo 1.27.4\n",
		"internal/provider/provider_registry.go": `package provider

import "context"

func (p *doitProvider) Resources(_ context.Context) []func() any {
	return []func() any{
		NewAlertResource,
		NewCustomerResource,
		NewLabelResource,
		NewBillingV2AwsAccountResource,
	}
}
`,
		"internal/provider/alert_resource.go": `package provider

type alertResource struct{}

func NewAlertResource() any { return &alertResource{} }
func (r *alertResource) Create() {}
`,
		"internal/provider/customer_resource.go": `package provider

type customerResource struct{}

func NewCustomerResource() any { return &customerResource{} }
func (r *customerResource) Create() {}
`,
		"internal/provider/label_resource.go": `package provider

type labelResource struct{}

func NewLabelResource() any { return &labelResource{} }
func (r *labelResource) Create() {}
`,
		"internal/provider/billing_v2_aws_account_resource.go": `package provider

type billingV2AwsAccountResource struct{}

func NewBillingV2AwsAccountResource() any { return &billingV2AwsAccountResource{} }
`,
		"internal/provider/alert_resource_test.go": `package provider_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccAlert_Basic(t *testing.T) { resource.ParallelTest(t, resource.TestCase{}) }
func TestAccAlert_Update(t *testing.T) { resource.ParallelTest(t, resource.TestCase{}) }
`,
		"internal/provider/customer_resource_test.go": `package provider_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccCustomer_Basic(t *testing.T) {
	resource.Test(t, resource.TestCase{}) //nolint:paralleltest // singleton
}

func TestAccCustomer_Import(t *testing.T) {
	run := func() { resource.Test(t, resource.TestCase{}) } //nolint:paralleltest // singleton
	run()
}
`,
		"internal/provider/label_resource_test.go": `package provider_test

import (
	"testing"

	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccLabel_Shared(t *testing.T) {
	tfresource.Test(t, tfresource.TestCase{}) //nolint:paralleltest // shared fixture
}

func TestAccLabel_Basic(t *testing.T) { tfresource.ParallelTest(t, tfresource.TestCase{}) }
`,
		"internal/provider/billing_v2_aws_account_resource_test.go": `package provider_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccOnboardingAwsBillingAccount(t *testing.T) {
	resource.Test(t, resource.TestCase{}) //nolint:paralleltest // one account
}
`,
	}
}

func buildSerialFixtureGraph(t *testing.T, files map[string]string) *RepoGraph {
	t.Helper()
	g, err := buildRepoGraph(writeTestRepoFiles(t, files))
	if err != nil {
		t.Fatalf("buildRepoGraph: %v", err)
	}
	return g
}

func TestSerialTestIndex(t *testing.T) {
	t.Parallel()

	g := buildSerialFixtureGraph(t, serialFixture())
	var got []string
	for name := range g.SerialMainTests {
		got = append(got, name)
	}
	slices.Sort(got)
	want := []string{"TestAccCustomer_Basic", "TestAccCustomer_Import", "TestAccLabel_Shared"}
	if !slices.Equal(got, want) {
		t.Fatalf("SerialMainTests = %v, want %v", got, want)
	}
}

func TestSerialSplit(t *testing.T) {
	t.Parallel()

	const allSerial = "^(TestAccCustomer_Basic|TestAccCustomer_Import|TestAccLabel_Shared)$"

	type want struct {
		mode          SelectionMode
		regex         string
		count         int
		serialTests   []string
		serialRegex   string
		parallelCount int
	}
	cases := []struct {
		name string
		run  func(t *testing.T, g *RepoGraph, files map[string]string) *SelectionResult
		want want
	}{
		{
			name: "full",
			run: func(_ *testing.T, g *RepoGraph, _ map[string]string) *SelectionResult {
				return selectFull(g, "test")
			},
			want: want{
				mode: ModeFull, regex: "^TestAcc", count: 6,
				serialTests: []string{"TestAccCustomer_Basic", "TestAccCustomer_Import", "TestAccLabel_Shared"},
				serialRegex: allSerial, parallelCount: 3,
			},
		},
		{
			name: "subset_mixed_entity",
			run: func(t *testing.T, g *RepoGraph, files map[string]string) *SelectionResult {
				t.Helper()
				return selectAcceptanceTests(g, []FileDiff{createHunk(t, files, "internal/provider/label_resource.go", "func (r *labelResource) Create()")}, SelectOptions{Threshold: 0.9})
			},
			want: want{
				mode: ModeSubset, regex: "^TestAccLabel(_|$)", count: 2,
				serialTests: []string{"TestAccLabel_Shared"},
				serialRegex: "^(TestAccLabel_Shared)$", parallelCount: 1,
			},
		},
		{
			name: "subset_only_serial",
			run: func(t *testing.T, g *RepoGraph, files map[string]string) *SelectionResult {
				t.Helper()
				return selectAcceptanceTests(g, []FileDiff{createHunk(t, files, "internal/provider/customer_resource.go", "func (r *customerResource) Create()")}, SelectOptions{Threshold: 0.9})
			},
			want: want{
				mode: ModeSubset, regex: "^TestAccCustomer(_|$)", count: 2,
				serialTests: []string{"TestAccCustomer_Basic", "TestAccCustomer_Import"},
				serialRegex: "^(TestAccCustomer_Basic|TestAccCustomer_Import)$", parallelCount: 0,
			},
		},
		{
			name: "subset_only_parallel",
			run: func(t *testing.T, g *RepoGraph, files map[string]string) *SelectionResult {
				t.Helper()
				return selectAcceptanceTests(g, []FileDiff{createHunk(t, files, "internal/provider/alert_resource.go", "func (r *alertResource) Create()")}, SelectOptions{Threshold: 0.9})
			},
			want: want{
				mode: ModeSubset, regex: "^TestAccAlert(_|$)", count: 2,
				serialTests: []string{}, serialRegex: "", parallelCount: 2,
			},
		},
		{
			name: "subset_escalated_to_full",
			run: func(t *testing.T, g *RepoGraph, files map[string]string) *SelectionResult {
				t.Helper()
				return selectAcceptanceTests(g, []FileDiff{createHunk(t, files, "internal/provider/alert_resource.go", "func (r *alertResource) Create()")}, SelectOptions{Threshold: 0.1})
			},
			want: want{
				mode: ModeFull, regex: "^TestAcc", count: 6,
				serialTests: []string{"TestAccCustomer_Basic", "TestAccCustomer_Import", "TestAccLabel_Shared"},
				serialRegex: allSerial, parallelCount: 3,
			},
		},
		{
			name: "none",
			run: func(_ *testing.T, g *RepoGraph, _ map[string]string) *SelectionResult {
				return selectAcceptanceTests(g, nil, SelectOptions{Threshold: 0.5})
			},
			want: want{mode: ModeNone, regex: "", count: 0, serialTests: []string{}, serialRegex: "", parallelCount: 0},
		},
		{
			name: "diff_error_fallback",
			run: func(_ *testing.T, g *RepoGraph, _ map[string]string) *SelectionResult {
				return selectDiffOrFallback(g, nil, os.ErrNotExist, SelectOptions{Threshold: 0.5})
			},
			want: want{
				mode: ModeFull, regex: "^TestAcc", count: 6,
				serialTests: []string{"TestAccCustomer_Basic", "TestAccCustomer_Import", "TestAccLabel_Shared"},
				serialRegex: allSerial, parallelCount: 3,
			},
		},
		{
			name: "filter_unanchored_like_go_test",
			run: func(t *testing.T, g *RepoGraph, _ map[string]string) *SelectionResult {
				t.Helper()
				res, err := selectByFilter(g, "_Basic")
				if err != nil {
					t.Fatalf("selectByFilter: %v", err)
				}
				return res
			},
			want: want{
				mode: ModeFilter, regex: "_Basic", count: 3,
				serialTests: []string{"TestAccCustomer_Basic"},
				serialRegex: "^(TestAccCustomer_Basic)$", parallelCount: 2,
			},
		},
		{
			name: "filter_subtest_part_ignored",
			run: func(t *testing.T, g *RepoGraph, _ map[string]string) *SelectionResult {
				t.Helper()
				res, err := selectByFilter(g, "^TestAccLabel_Shared$/step")
				if err != nil {
					t.Fatalf("selectByFilter: %v", err)
				}
				return res
			},
			want: want{
				mode: ModeFilter, regex: "^TestAccLabel_Shared$/step", count: 1,
				serialTests: []string{"TestAccLabel_Shared"},
				serialRegex: "^(TestAccLabel_Shared)$", parallelCount: 0,
			},
		},
		{
			name: "filter_onboarding_only_matches_nothing",
			run: func(t *testing.T, g *RepoGraph, _ map[string]string) *SelectionResult {
				t.Helper()
				res, err := selectByFilter(g, "^TestAccOnboarding")
				if err != nil {
					t.Fatalf("selectByFilter: %v", err)
				}
				return res
			},
			want: want{mode: ModeNone, regex: "", count: 0, serialTests: []string{}, serialRegex: "", parallelCount: 0},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			files := serialFixture()
			g := buildSerialFixtureGraph(t, files)
			res := tc.run(t, g, files)

			if res.Mode != tc.want.mode {
				t.Errorf("Mode = %q, want %q", res.Mode, tc.want.mode)
			}
			if res.Regex != tc.want.regex {
				t.Errorf("Regex = %q, want %q", res.Regex, tc.want.regex)
			}
			if res.Count != tc.want.count {
				t.Errorf("Count = %d, want %d", res.Count, tc.want.count)
			}
			if !slices.Equal(res.SerialTests, tc.want.serialTests) || res.SerialTests == nil {
				t.Errorf("SerialTests = %#v, want %#v", res.SerialTests, tc.want.serialTests)
			}
			if res.SerialCount != len(tc.want.serialTests) {
				t.Errorf("SerialCount = %d, want %d", res.SerialCount, len(tc.want.serialTests))
			}
			if res.SerialRegex != tc.want.serialRegex {
				t.Errorf("SerialRegex = %q, want %q", res.SerialRegex, tc.want.serialRegex)
			}
			if res.ParallelCount != tc.want.parallelCount {
				t.Errorf("ParallelCount = %d, want %d", res.ParallelCount, tc.want.parallelCount)
			}
			// The skip list is the same whatever was selected: a parallel job must
			// never run a serial test, selected or not.
			if res.ParallelSkip != allSerial {
				t.Errorf("ParallelSkip = %q, want %q", res.ParallelSkip, allSerial)
			}
		})
	}
}

func TestSerialSplitInvalidFilter(t *testing.T) {
	t.Parallel()

	g := buildSerialFixtureGraph(t, serialFixture())
	if _, err := selectByFilter(g, "^TestAcc("); err == nil {
		t.Fatal("selectByFilter accepted an invalid regex")
	}
}

func TestSerialSplitNoSerialTests(t *testing.T) {
	t.Parallel()

	files := serialFixture()
	delete(files, "internal/provider/customer_resource_test.go")
	files["internal/provider/label_resource_test.go"] = strings.ReplaceAll(files["internal/provider/label_resource_test.go"], "tfresource.Test(", "tfresource.ParallelTest(")
	g := buildSerialFixtureGraph(t, files)
	res := selectFull(g, "test")
	if res.SerialCount != 0 || res.SerialRegex != "" || res.ParallelSkip != "" || res.ParallelCount != res.Count {
		t.Fatalf("got serial_count=%d serial_regex=%q parallel_skip=%q parallel_count=%d count=%d; want no serial tests",
			res.SerialCount, res.SerialRegex, res.ParallelSkip, res.ParallelCount, res.Count)
	}
}

func TestSerialTestIndexRejectsWrappedResourceTest(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"helper_func": `package provider_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func runSequential(t *testing.T) { resource.Test(t, resource.TestCase{}) }

func TestAccAlert_Wrapped(t *testing.T) { runSequential(t) }
`,
		"package_var": `package provider_test

import "github.com/hashicorp/terraform-plugin-testing/helper/resource"

var runner = resource.Test
`,
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := serialFixture()
			files["internal/provider/alert_wrapped_test.go"] = src
			_, err := buildRepoGraph(writeTestRepoFiles(t, files))
			if err == nil || !strings.Contains(err.Error(), "internal/provider/alert_wrapped_test.go:") {
				t.Fatalf("buildRepoGraph error = %v, want one naming alert_wrapped_test.go", err)
			}
		})
	}
}

// createHunk is a one-line modification of the line of rel that contains needle.
func createHunk(t *testing.T, files map[string]string, rel, needle string) FileDiff {
	t.Helper()
	return FileDiff{
		Path:   rel,
		Status: StatusModified,
		Hunks:  []DiffHunk{{NewStart: lineContaining(t, files[rel], needle), NewCount: 1}},
	}
}

func TestTopLevelRunPatterns(t *testing.T) {
	t.Parallel()

	cases := map[string][]string{
		"^TestAccAlert":                        {"^TestAccAlert"},
		"^TestAccAlert$/step":                  {"^TestAccAlert$"},
		"^TestAccCustomer[_/]Import$":          {"^TestAccCustomer[_/]Import$"},
		`^TestAccCustomer\/Import$`:            {`^TestAccCustomer\/Import$`},
		"^TestAcc(Alert/x|Budget)$":            {"^TestAcc(Alert/x|Budget)$"},
		"^TestAccA$/x|^TestAccB$":              {"^TestAccA$", "^TestAccB$"},
		"^TestAccA$/x/y|^TestAccB$/z|TestAccC": {"^TestAccA$", "^TestAccB$", "TestAccC"},
		"a]b/c":                                {"a]b"},
		"":                                     {""},
	}
	for filter, want := range cases {
		if got := topLevelRunPatterns(filter); !slices.Equal(got, want) {
			t.Errorf("topLevelRunPatterns(%q) = %q, want %q", filter, got, want)
		}
	}
}

// TestSelectByFilterMatchesGoTest runs go test -run on a package of empty tests and
// compares the top-level tests it ran with the ones selectByFilter selects.
func TestSelectByFilterMatchesGoTest(t *testing.T) {
	t.Parallel()

	names := []string{"TestAccAlert_Basic", "TestAccAlert_Update", "TestAccBudget", "TestAccCustomer_Import", "TestAccCustomer_Lifecycle"}
	var src strings.Builder
	src.WriteString("package p\n\nimport \"testing\"\n\n")
	for _, n := range names {
		src.WriteString("func " + n + "(t *testing.T) {}\n")
	}
	dir := writeTestRepoFiles(t, map[string]string{
		"go.mod":    "module example.com/p\n\ngo 1.27.4\n",
		"p_test.go": src.String(),
	})

	filters := []string{
		"^TestAccCustomer[_/]Import$",
		`^TestAccCustomer_Import$/x|^TestAccCustomer_Lifecycle$`,
		"^TestAccAlert_(Basic|Update)$/step",
		"Budget|_Basic$",
		"^TestAcc(Alert/x|Budget)",
	}
	for _, filter := range filters {
		cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-v", "-run", filter, ".")
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go test -run %q: %v\n%s", filter, err, out)
		}
		var ran []string
		for line := range strings.SplitSeq(string(out), "\n") {
			if name, ok := strings.CutPrefix(line, "=== RUN   "); ok && !strings.Contains(name, "/") {
				ran = append(ran, name)
			}
		}
		slices.Sort(ran)

		var selected []string
		for _, n := range names {
			for _, p := range topLevelRunPatterns(filter) {
				if regexp.MustCompile(p).MatchString(n) {
					selected = append(selected, n)
					break
				}
			}
		}
		if !slices.Equal(selected, ran) {
			t.Errorf("filter %q: selector picks %v, go test runs %v", filter, selected, ran)
		}
	}
}
