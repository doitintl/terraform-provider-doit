package main

import (
	"fmt"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// SelectionMode describes the acceptance test execution strategy.
type SelectionMode string

const (
	// ModeNone means no main-suite acceptance tests are affected.
	ModeNone SelectionMode = "none"
	// ModeSubset means only a subset of entities' acceptance tests are affected.
	ModeSubset SelectionMode = "subset"
	// ModeFull means the entire main acceptance suite (^TestAcc) must run.
	ModeFull SelectionMode = "full"
	// ModeFilter means the main tests matching a caller-supplied -run regex (workflow_dispatch).
	ModeFilter SelectionMode = "filter"
)

// SelectOptions configures acceptance test selection thresholds.
type SelectOptions struct {
	Threshold float64
}

// SelectionTrace records why a particular entity prefix or onboarding cloud was selected.
type SelectionTrace struct {
	Target string   `json:"target"`
	Path   []string `json:"path"`
}

// SelectionResult holds the final acceptance test selection output and rationale.
type SelectionResult struct {
	Mode             SelectionMode    `json:"mode"`
	Regex            string           `json:"regex"`
	Count            int              `json:"count"`
	Total            int              `json:"total"`
	AffectedPrefixes []string         `json:"affected_prefixes"`
	OnboardingClouds []string         `json:"onboarding_clouds"`
	FullReasons      []string         `json:"full_reasons,omitempty"`
	Traces           []SelectionTrace `json:"traces,omitempty"`
	IgnoredFiles     []string         `json:"ignored_files,omitempty"`

	// SerialTests are the selected main tests that call resource.Test. CI runs them in a
	// separate job that holds one concurrency group across all runs.
	SerialTests []string `json:"serial_tests"`
	// SerialRegex is the -run filter of the serial job: exactly SerialTests, and in
	// filter mode also the subtest levels of the original filter ("" when there are
	// no serial tests).
	SerialRegex string `json:"serial_regex"`
	SerialCount int    `json:"serial_count"`
	// ParallelCount is the number of selected main tests that may overlap other runs.
	ParallelCount int `json:"parallel_count"`
	// ParallelSkip matches every serial main test, selected or not, so that the parallel
	// job can pass it to go test -skip next to Regex.
	ParallelSkip string `json:"parallel_skip"`

	// filterMatches holds the main tests a ModeFilter selection matched.
	filterMatches []string
}

var (
	removedCtorRe            = regexp.MustCompile(`\bNew[A-Z][A-Za-z0-9]*(?:Resource|DataSource)\b`)
	removedMethodRecvRe      = regexp.MustCompile(`^\s*func\s*\(\s*(?:[A-Za-z_][A-Za-z0-9_]*\s+)?\*?([A-Za-z_][A-Za-z0-9_]*)(?:\[[^\]]*\])?\s*\)\s*([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	removedInterfaceMethodRe = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	removedInitFuncRe        = regexp.MustCompile(`^\s*func\s+init\s*\(`)
	removedTestAccRe         = regexp.MustCompile(`^\s*func\s+(TestAcc[A-Za-z0-9_]+)\s*\(`)
	removedBlankImportRe     = regexp.MustCompile(`^\s*(?:import\s+)?_\s+"[^"]+"`)
	removedDotImportRe       = regexp.MustCompile(`^\s*(?:import\s+)?\.\s+"[^"]+"`)
	removedExecBlankVarRe    = regexp.MustCompile(`^\s*var\s+_\s*(?:[A-Za-z0-9_.*\[\]]+\s+)?=.*\(`)
	removedTopDeclStartRe    = regexp.MustCompile(`^(?:func|type|const|var)(?:\s|\()`)
	directiveLineRe          = regexp.MustCompile(`^\s*(?://go:|//\s*\+build|/\*go:)`)
)

var corePlumbingFiles = map[string]bool{
	"main.go":                                        true,
	"go.mod":                                         true,
	"go.sum":                                         true,
	"GNUmakefile":                                    true,
	".github/workflows/tests.yml":                    true,
	"internal/provider/provider.go":                  true,
	"internal/provider/provider_data.go":             true,
	"internal/provider/client.go":                    true,
	"internal/provider/timeouts.go":                  true,
	"internal/provider/api_error.go":                 true,
	"internal/provider/api_problem.go":               true,
	"internal/provider/request_timeout_validator.go": true,
	"internal/provider/provider_test.go":             true,
}

var coreModelSymbols = map[string]bool{
	"Client":                       true,
	"ClientOption":                 true,
	"NewClient":                    true,
	"WithHTTPClient":               true,
	"WithRequestEditorFn":          true,
	"HttpRequestDoer":              true,
	"RequestEditorFn":              true,
	"ClientWithResponses":          true,
	"NewClientWithResponses":       true,
	"WithBaseURL":                  true,
	"Client.applyEditors":          true,
	"ClientInterface":              true,
	"ClientWithResponsesInterface": true,
}

var ignoredRootFiles = map[string]bool{
	".golangci.yml":                       true,
	".custom-gcl.yml":                     true,
	".pre-commit-config.yaml":             true,
	".gitignore":                          true,
	".goreleaser.yml":                     true,
	".envrc":                              true,
	".envrc.example":                      true,
	"flake.nix":                           true,
	"flake.lock":                          true,
	"catalog-info.yaml":                   true,
	"mkdocs.yml":                          true,
	"LICENSE":                             true,
	"terraform-registry-manifest.json":    true,
	".github/workflows/golangci-lint.yml": true,
	".github/workflows/release.yml":       true,
}

func selectDiffOrFallback(g *RepoGraph, diffs []FileDiff, diffErr error, opts SelectOptions) *SelectionResult {
	if diffErr != nil {
		res := &SelectionResult{
			Mode:             ModeFull,
			Regex:            "^TestAcc",
			Count:            g.TotalMainTests,
			Total:            g.TotalMainTests,
			AffectedPrefixes: []string{},
			OnboardingClouds: []string{"aws", "azure", "gcp"},
			FullReasons:      []string{fmt.Sprintf("diff parsing/loading failed: %v", diffErr)},
			Traces: []SelectionTrace{
				{Target: "onboarding:aws", Path: []string{"diff parsing/loading failed"}},
				{Target: "onboarding:azure", Path: []string{"diff parsing/loading failed"}},
				{Target: "onboarding:gcp", Path: []string{"diff parsing/loading failed"}},
			},
		}
		g.applySerialSplit(res)
		return res
	}
	return selectAcceptanceTests(g, diffs, opts)
}

// selectFull selects the whole main suite without looking at a diff (push to main,
// the daily schedule).
func selectFull(g *RepoGraph, reason string) *SelectionResult {
	res := &SelectionResult{
		Mode:             ModeFull,
		Regex:            "^TestAcc",
		Count:            g.TotalMainTests,
		Total:            g.TotalMainTests,
		AffectedPrefixes: []string{},
		OnboardingClouds: []string{},
		FullReasons:      []string{reason},
	}
	g.applySerialSplit(res)
	return res
}

// selectByFilter selects the main tests that go test -run filter would run, at the
// top level. Like go test, it rejects a filter with an invalid regexp at any level.
func selectByFilter(g *RepoGraph, filter string) (*SelectionResult, error) {
	alternatives := splitRunFilter(filter)
	var topLevel []*regexp.Regexp
	for _, levels := range alternatives {
		for i, level := range levels {
			re, err := regexp.Compile(level)
			if err != nil {
				return nil, fmt.Errorf("compiling element %d (%q) of -filter %q: %w", i, level, filter, err)
			}
			if i == 0 {
				topLevel = append(topLevel, re)
			}
		}
	}
	sel := &SelectionResult{
		Mode:             ModeFilter,
		Regex:            filter,
		Total:            g.TotalMainTests,
		AffectedPrefixes: []string{},
		OnboardingClouds: []string{},
	}
	for _, name := range g.allMainTests() {
		if slices.ContainsFunc(topLevel, func(re *regexp.Regexp) bool { return re.MatchString(name) }) {
			sel.filterMatches = append(sel.filterMatches, name)
		}
	}
	sel.Count = len(sel.filterMatches)
	if sel.Count == 0 {
		sel.Mode = ModeNone
		sel.Regex = ""
	}
	g.applySerialSplit(sel)
	sel.SerialRegex = serialRunFilter(alternatives, sel.SerialTests)
	return sel, nil
}

// splitRunFilter splits a go test -run filter the way splitRegexp in the testing
// package does: at every "|" outside brackets and parentheses into alternatives,
// and each alternative at every "/" outside them into levels (level 0 matches
// top-level tests, level 1 their subtests, ...). A backslash escapes the next byte.
// A test runs when every level of one alternative matches it.
func splitRunFilter(filter string) [][]string {
	var alternatives [][]string
	var levels []string
	brackets, parens := 0, 0
	start := 0
	for i := 0; i < len(filter); i++ {
		switch filter[i] {
		case '[':
			brackets++
		case ']':
			if brackets--; brackets < 0 { // An unmatched ']' is a literal.
				brackets = 0
			}
		case '(':
			if brackets == 0 {
				parens++
			}
		case ')':
			if brackets == 0 {
				parens--
			}
		case '\\':
			i++
		case '/', '|':
			if brackets != 0 || parens != 0 {
				continue
			}
			levels = append(levels, filter[start:i])
			start = i + 1
			if filter[i] == '|' {
				alternatives = append(alternatives, levels)
				levels = nil
			}
		}
	}
	return append(alternatives, append(levels, filter[start:]))
}

// serialRunFilter is the -run filter of the serial job in filter mode: each
// alternative of the original filter with its top level replaced by the serial
// tests it matches, so that its subtest levels still apply. Alternatives that
// match no serial test are dropped.
func serialRunFilter(alternatives [][]string, serial []string) string {
	var out []string
	for _, levels := range alternatives {
		top := regexp.MustCompile(levels[0]) // compiled before in selectByFilter
		var names []string
		for _, name := range serial {
			if top.MatchString(name) {
				names = append(names, name)
			}
		}
		if len(names) == 0 {
			continue
		}
		out = append(out, strings.Join(append([]string{exactTestNamesRegex(names)}, levels[1:]...), "/"))
	}
	return strings.Join(out, "|")
}

// allMainTests returns every main TestAcc* function, sorted.
func (g *RepoGraph) allMainTests() []string {
	var names []string
	for _, list := range g.MainTestsByPrefix {
		names = append(names, list...)
	}
	slices.Sort(names)
	return names
}

// applySerialSplit divides the selected main tests between the serial and the parallel
// CI job.
func (g *RepoGraph) applySerialSplit(res *SelectionResult) {
	var selected []string
	switch res.Mode {
	case ModeFull:
		selected = g.allMainTests()
	case ModeSubset:
		for _, prefix := range res.AffectedPrefixes {
			selected = append(selected, g.MainTestsByPrefix[prefix]...)
		}
	case ModeFilter:
		selected = res.filterMatches
	case ModeNone:
	}

	res.SerialTests = []string{}
	for _, name := range selected {
		if g.SerialMainTests[name] {
			res.SerialTests = append(res.SerialTests, name)
		}
	}
	slices.Sort(res.SerialTests)
	res.SerialCount = len(res.SerialTests)
	res.SerialRegex = exactTestNamesRegex(res.SerialTests)
	res.ParallelCount = res.Count - res.SerialCount

	allSerial := make([]string, 0, len(g.SerialMainTests))
	for name := range g.SerialMainTests {
		allSerial = append(allSerial, name)
	}
	slices.Sort(allSerial)
	res.ParallelSkip = exactTestNamesRegex(allSerial)
}

// exactTestNamesRegex matches exactly the given top-level test names.
func exactTestNamesRegex(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return "^(" + strings.Join(names, "|") + ")$"
}

func selectAcceptanceTests(g *RepoGraph, diffs []FileDiff, opts SelectOptions) *SelectionResult {
	if opts.Threshold <= 0 {
		opts.Threshold = 0.50
	}

	res := &SelectionResult{
		Mode:             ModeNone,
		Total:            g.TotalMainTests,
		AffectedPrefixes: []string{},
		OnboardingClouds: []string{},
	}
	// Every return below hands back res; split it once the mode is final.
	defer g.applySerialSplit(res)

	if len(diffs) == 0 {
		return res
	}

	seedSet := make(map[string]bool)
	var seeds []string
	addSeed := func(nodeID string) {
		if nodeID == "" || seedSet[nodeID] {
			return
		}
		seedSet[nodeID] = true
		seeds = append(seeds, nodeID)
	}

	cloudSet := make(map[string]bool)
	cloudTrace := make(map[string][]string)
	recordCloudTrace := func(cloud string, path []string) {
		cloudSet[cloud] = true
		if prev, exists := cloudTrace[cloud]; !exists || len(path) < len(prev) {
			cloudTrace[cloud] = path
		}
	}
	addAllClouds := func(reason string) {
		for _, c := range []string{"aws", "azure", "gcp"} {
			recordCloudTrace(c, []string{reason})
		}
	}

	addFullReason := func(reason string) {
		if !slices.Contains(res.FullReasons, reason) {
			res.FullReasons = append(res.FullReasons, reason)
		}
	}
	escalateFallback := func(reason string) {
		addFullReason(reason)
		addAllClouds(reason)
	}

	prefixSet := make(map[string]bool)
	prefixTrace := make(map[string][]string)

	recordPrefixTrace := func(prefix string, path []string) {
		if len(g.MainTestsByPrefix[prefix]) == 0 {
			return
		}
		prefixSet[prefix] = true
		if prev, exists := prefixTrace[prefix]; !exists || len(path) < len(prev) {
			prefixTrace[prefix] = path
		}
	}

	for _, fd := range diffs {
		p := filepath.ToSlash(fd.Path)

		if corePlumbingFiles[p] {
			addFullReason(fmt.Sprintf("core plumbing file changed: %s", p))
			continue
		}

		if p == ".github/workflows/onboarding-acceptance.yml" {
			addAllClouds(p)
			continue
		}

		if isIgnoredPath(p) {
			res.IgnoredFiles = append(res.IgnoredFiles, p)
			continue
		}

		if fd.IsBinary {
			if strings.HasPrefix(p, "internal/") || !strings.Contains(p, "/") {
				escalateFallback(fmt.Sprintf("binary file changed: %s", p))
			} else {
				res.IgnoredFiles = append(res.IgnoredFiles, p)
			}
			continue
		}

		if subPkg, ok := generatedSubpackageName(p); ok {
			g.handleGeneratedSubpackageDiff(fd, subPkg, addSeed, escalateFallback)
			continue
		}

		if p == g.RegistryPath && g.RegistryPath != "" {
			g.handleRegistryDiff(fd, addSeed, recordPrefixTrace, recordCloudTrace, addAllClouds, escalateFallback)
			continue
		}

		if p == modelsV1RelPath || p == modelsV2RelPath {
			g.handleModelsDiff(fd, p == modelsV2RelPath, addSeed, addAllClouds, addFullReason)
			continue
		}

		if isTrackedProviderGoFile(p) {
			g.handleProviderFileDiff(fd, addSeed, recordCloudTrace, addAllClouds, escalateFallback)
			continue
		}

		if strings.HasSuffix(p, ".go") {
			escalateFallback(fmt.Sprintf("unclassified Go file changed: %s", p))
			continue
		}

		if strings.HasPrefix(p, "internal/") {
			// Non-Go files inside internal/ (e.g. testdata fixtures if any) -> fail-safe.
			escalateFallback(fmt.Sprintf("non-Go file under internal/ changed: %s", p))
			continue
		}

		res.IgnoredFiles = append(res.IgnoredFiles, p)
	}

	slices.Sort(seeds)
	visited := g.bfsReach(seeds)

	for nodeID := range visited {
		if g.InitNodes[nodeID] {
			addFullReason(fmt.Sprintf("change reaches package initializer %s", nodeID))
			addAllClouds(fmt.Sprintf("package initializer %s", nodeID))
		}
		if info, ok := g.Entities[nodeID]; ok {
			p := tracePath(visited, nodeID)
			recordPrefixTrace(info.Prefix, p)
			if info.IsResource {
				companionPrefix := info.Prefix + "DataSource"
				if len(g.MainTestsByPrefix[companionPrefix]) > 0 {
					recordPrefixTrace(companionPrefix, append(slices.Clone(p), "companion-data-source:"+companionPrefix))
				}
			}
			for c := range g.OnboardingCloudsByEntity[nodeID] {
				recordCloudTrace(c, p)
			}
		}
		if prefix, ok := g.TestNodeToMainPrefix[nodeID]; ok {
			recordPrefixTrace(prefix, tracePath(visited, nodeID))
		}
		if cloud, ok := g.TestNodeToOnboardingCloud[nodeID]; ok {
			recordCloudTrace(cloud, tracePath(visited, nodeID))
		}
	}

	for c := range cloudSet {
		res.OnboardingClouds = append(res.OnboardingClouds, c)
	}
	slices.Sort(res.OnboardingClouds)
	for _, c := range res.OnboardingClouds {
		if p, ok := cloudTrace[c]; ok {
			res.Traces = append(res.Traces, SelectionTrace{
				Target: "onboarding:" + c,
				Path:   p,
			})
		} else {
			res.Traces = append(res.Traces, SelectionTrace{
				Target: "onboarding:" + c,
				Path:   []string{"onboarding-workflow-or-core"},
			})
		}
	}

	for prefix := range prefixSet {
		res.AffectedPrefixes = append(res.AffectedPrefixes, prefix)
	}
	slices.Sort(res.AffectedPrefixes)

	matchedCount := 0
	for _, prefix := range res.AffectedPrefixes {
		matchedCount += len(g.MainTestsByPrefix[prefix])
		res.Traces = append(res.Traces, SelectionTrace{
			Target: prefix,
			Path:   prefixTrace[prefix],
		})
	}

	if len(res.FullReasons) > 0 {
		res.Mode = ModeFull
		res.Regex = "^TestAcc"
		res.Count = g.TotalMainTests
		return res
	}

	if matchedCount == 0 {
		res.Mode = ModeNone
		res.Regex = ""
		res.Count = 0
		return res
	}

	if g.TotalMainTests > 0 && float64(matchedCount) > opts.Threshold*float64(g.TotalMainTests) {
		res.Mode = ModeFull
		res.Regex = "^TestAcc"
		res.Count = g.TotalMainTests
		addFullReason(fmt.Sprintf("affected test count %d/%d exceeds %.0f%% threshold", matchedCount, g.TotalMainTests, opts.Threshold*100))
		return res
	}

	res.Mode = ModeSubset
	res.Count = matchedCount
	res.Regex = buildAnchoredTestRegex(res.AffectedPrefixes)
	return res
}

func buildAnchoredTestRegex(prefixes []string) string {
	if len(prefixes) == 0 {
		return ""
	}
	if len(prefixes) == 1 {
		return "^" + prefixes[0] + "(_|$)"
	}
	return "^(" + strings.Join(prefixes, "|") + ")(_|$)"
}

func isIgnoredPath(p string) bool {
	if ignoredRootFiles[p] || strings.HasSuffix(p, ".md") {
		return true
	}
	for _, dirPrefix := range []string{
		"docs/",
		"templates/",
		"examples/",
		"tools/",
		"scripts/",
		"OpenAPI/",
		".agents/",
		".claude/",
	} {
		if strings.HasPrefix(p, dirPrefix) {
			return true
		}
	}
	if strings.HasPrefix(p, "internal/provider/") && strings.HasSuffix(p, "_internal_test.go") {
		return true
	}
	switch p {
	case "internal/provider/models/generate.go",
		"internal/provider/models/models.yml",
		"internal/provider/models/v2/generate.go",
		"internal/provider/models/v2/models.yml":
		return true
	}
	return false
}

func generatedSubpackageName(p string) (string, bool) {
	rest, ok := strings.CutPrefix(p, generatedPkgInfix)
	if !ok {
		return "", false
	}
	dir, _, hasSlash := strings.Cut(rest, "/")
	if !hasSlash || !strings.HasSuffix(p, ".go") {
		return "", false
	}
	if strings.HasPrefix(dir, "resource_") || strings.HasPrefix(dir, "datasource_") {
		return dir, true
	}
	return "", false
}

func isTrackedProviderGoFile(p string) bool {
	rest, ok := strings.CutPrefix(p, generatedPkgInfix)
	if !ok {
		return false
	}
	return !strings.Contains(rest, "/") && strings.HasSuffix(rest, ".go") && !strings.HasSuffix(rest, "_internal_test.go")
}

func (g *RepoGraph) hunkIsCommentOnly(relPath string, h DiffHunk) bool {
	return hunkIsCommentOnlyWithLines(g.FileCodeLines[relPath], g.FileRawStringSpans[relPath], h)
}

func hunkIsCommentOnlyWithLines(codeLines map[int]bool, rawSpans []LineRange, h DiffHunk) bool {
	if containsBlockCommentDelimiter(h.AddedLines) || containsBlockCommentDelimiter(h.RemovedLines) {
		return false
	}
	if h.NewCount == 0 {
		if lineStrictlyInsideRawString(rawSpans, h.NewStart) {
			return false
		}
		for _, rm := range h.RemovedLines {
			if !isBlankOrNonDirectiveSingleComment(rm) {
				return false
			}
		}
		return true
	}

	hStart, hEnd := h.NewStart, h.NewStart+h.NewCount-1
	if rangeOverlapsAny(hStart, hEnd, rawSpans) {
		return false
	}

	hasCodeLine := false
	for ln := hStart; ln <= hEnd; ln++ {
		if codeLines[ln] {
			hasCodeLine = true
			break
		}
	}
	if !hasCodeLine {
		for _, rm := range h.RemovedLines {
			if !isBlankOrNonDirectiveSingleComment(rm) {
				return false
			}
		}
		return true
	}

	// If both removed and added lines exist outside raw strings, compare their
	// non-comment Go token sequences so pure re-indentation / whitespace edits are ignored.
	if len(h.RemovedLines) > 0 && len(h.AddedLines) > 0 {
		oldToks, okOld := tokenizeForComparison(h.RemovedLines)
		newToks, okNew := tokenizeForComparison(h.AddedLines)
		if okOld && okNew && slices.Equal(oldToks, newToks) {
			return true
		}
	}
	return false
}

func containsBlockCommentDelimiter(lines []string) bool {
	for _, l := range lines {
		if strings.Contains(l, "/*") || strings.Contains(l, "*/") {
			return true
		}
	}
	return false
}

func lineStrictlyInsideRawString(spans []LineRange, line int) bool {
	for _, sp := range spans {
		if line >= sp.StartLine && line < sp.EndLine {
			return true
		}
	}
	return false
}

func rangeOverlapsAny(start, end int, spans []LineRange) bool {
	for _, sp := range spans {
		if rangesOverlap(start, end, sp.StartLine, sp.EndLine) {
			return true
		}
	}
	return false
}

type scannedToken struct {
	tok token.Token
	lit string
}

func tokenizeForComparison(lines []string) ([]scannedToken, bool) {
	joined := strings.Join(lines, "\n")
	if strings.ContainsRune(joined, '`') {
		return nil, false
	}
	src := []byte(joined)
	fset := token.NewFileSet()
	tf := fset.AddFile("", fset.Base(), len(src))
	var s scanner.Scanner
	s.Init(tf, src, nil, scanner.ScanComments)

	var out []scannedToken
	for {
		pos, tok, lit := s.Scan()
		_ = pos
		if tok == token.EOF {
			break
		}
		if tok == token.COMMENT {
			if isDirectiveComment(lit) {
				out = append(out, scannedToken{tok: tok, lit: lit})
			}
			continue
		}
		out = append(out, scannedToken{tok: tok, lit: lit})
	}
	if s.ErrorCount > 0 {
		return nil, false
	}
	return out, true
}

func isBlankOrNonDirectiveSingleComment(line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return true
	}
	if directiveLineRe.MatchString(trimmed) {
		return false
	}
	return strings.HasPrefix(trimmed, "//")
}

func (g *RepoGraph) handleGeneratedSubpackageDiff(fd FileDiff, subPkg string, addSeed func(string), addFullReason func(string)) {
	seed := "pkg:" + subPkg
	if fd.Status == StatusDeleted {
		addSeed(seed)
		return
	}

	abs := filepath.Join(g.RepoDir, filepath.FromSlash(fd.Path))
	// #nosec G304 -- reading generated schema Go file inside repoDir.
	src, err := os.ReadFile(abs)
	if err != nil {
		addFullReason(fmt.Sprintf("unable to read generated package file %s: %v", fd.Path, err))
		return
	}
	codeLines, rawSpans := scanCodeLines(src)
	if len(codeLines) == 0 {
		return
	}

	if fd.Status == StatusAdded || len(fd.Hunks) == 0 {
		addSeed(seed)
		return
	}

	for _, h := range fd.Hunks {
		if !hunkIsCommentOnlyWithLines(codeLines, rawSpans, h) {
			addSeed(seed)
			return
		}
	}
}

func (g *RepoGraph) handleRegistryDiff(fd FileDiff, addSeed func(string), recordPrefixTrace func(string, []string), recordCloudTrace func(string, []string), addAllClouds func(string), addFullReason func(string)) {
	if fd.Status == StatusDeleted {
		addFullReason(fmt.Sprintf("registry file deleted: %s", fd.Path))
		return
	}
	if fd.Status == StatusAdded || len(fd.Hunks) == 0 {
		addFullReason(fmt.Sprintf("registry file %s requires full scan", fd.Path))
		return
	}

	g.analyzeFileImports(fd, addSeed, addAllClouds, addFullReason)

	handleRemovedLines := func(lines []string, lineNum int) bool {
		for _, rm := range lines {
			if isBlankOrNonDirectiveSingleComment(rm) {
				continue
			}
			ctors := removedCtorRe.FindAllString(rm, -1)
			if len(ctors) == 0 {
				addFullReason(fmt.Sprintf("%s: non-constructor deletion at line %d", fd.Path, lineNum))
				return false
			}
			for _, c := range ctors {
				if _, registered := g.Entities["provider:"+c]; registered {
					addSeed("provider:" + c)
					continue
				}
				var isRes bool
				switch {
				case strings.HasSuffix(c, "Resource"):
					isRes = true
				case strings.HasSuffix(c, "DataSource"):
					isRes = false
				default:
					addFullReason(fmt.Sprintf("%s: removed unrecognized constructor %s at line %d", fd.Path, c, lineNum))
					return false
				}
				entity, valid := parseConstructorEntity(c, isRes)
				if !valid {
					addFullReason(fmt.Sprintf("%s: removed non-standard constructor %s at line %d", fd.Path, c, lineNum))
					return false
				}
				prefix := "TestAcc" + entity
				if !isRes {
					prefix += "DataSource"
				}
				trace := []string{fmt.Sprintf("removed from %s: %s", fd.Path, c)}
				if len(g.MainTestsByPrefix[prefix]) > 0 {
					recordPrefixTrace(prefix, trace)
				}
				if isRes {
					companionPrefix := prefix + "DataSource"
					if len(g.MainTestsByPrefix[companionPrefix]) > 0 {
						recordPrefixTrace(companionPrefix, append(slices.Clone(trace), "companion-data-source:"+companionPrefix))
					}
				}
				for _, cloud := range g.onboardingCloudsForEntity(pascalToSnake(entity), isRes) {
					recordCloudTrace(cloud, trace)
				}
			}
		}
		return true
	}

	for _, h := range fd.Hunks {
		if g.hunkIsCommentOnly(fd.Path, h) {
			continue
		}

		// Handle pure imports safely via standard import logic.
		if g.isPureImportHunk(fd.Path, h) {
			continue
		}

		matchedAny := false
		if h.NewCount > 0 {
			hStart, hEnd := h.NewStart, h.NewStart+h.NewCount-1
			var outsideElements bool
			for _, ms := range g.RegistrySpans {
				if !ms.HasSliceLit || hEnd < ms.StartLine || hStart > ms.EndLine {
					continue
				}
				if hStart < ms.SliceStart || hEnd > ms.SliceEnd {
					outsideElements = true
					break
				}
				for _, el := range ms.Elements {
					if rangesOverlap(hStart, hEnd, el.StartLine, el.EndLine) {
						addSeed("provider:" + el.CtorName)
						matchedAny = true
					}
				}
			}
			if outsideElements || !matchedAny {
				addFullReason(fmt.Sprintf("%s:%d-%d outside constructor list", fd.Path, hStart, hEnd))
				return
			}
			if !handleRemovedLines(h.RemovedLines, h.NewStart) {
				return
			}
			continue
		}

		// Pure deletion (NewCount == 0) inside registry slice:
		// seed moved constructors and preserve surviving tests for removed entities.
		insideSlice := false
		for _, ms := range g.RegistrySpans {
			if ms.HasSliceLit && h.NewStart >= ms.SliceStart && h.NewStart <= ms.SliceEnd {
				insideSlice = true
				break
			}
		}
		if !insideSlice {
			addFullReason(fmt.Sprintf("%s: deletion outside constructor list at line %d", fd.Path, h.NewStart))
			return
		}
		if !handleRemovedLines(h.RemovedLines, h.NewStart) {
			return
		}
	}
}

func (g *RepoGraph) handleModelsDiff(fd FileDiff, isV2 bool, addSeed func(string), addAllClouds func(string), addFullReason func(string)) {
	pkg := "models"
	if isV2 {
		pkg = "models/v2"
	}

	escalateCore := func(reason string) {
		if isV2 {
			addAllClouds("models/v2/models_gen.go (core client): " + reason)
			for _, ctorID := range g.ModelsV2Entities {
				addSeed(ctorID)
			}
		} else {
			addFullReason(reason)
		}
	}

	if fd.Status == StatusDeleted {
		escalateCore(fmt.Sprintf("deleted %s", fd.Path))
		return
	}
	if fd.Status == StatusAdded || len(fd.Hunks) == 0 {
		escalateCore(fmt.Sprintf("added %s", fd.Path))
		return
	}

	g.analyzeFileImports(fd, addSeed, addAllClouds, addFullReason)

	spans := g.FileDecls[fd.Path]
	for _, h := range fd.Hunks {
		if g.hunkIsCommentOnly(fd.Path, h) {
			continue
		}
		if g.isPureImportHunk(fd.Path, h) {
			continue
		}

		for _, rm := range h.RemovedLines {
			if directiveLineRe.MatchString(rm) {
				escalateCore(fmt.Sprintf("%s: removed compiler directive at line %d", fd.Path, h.NewStart))
				return
			}
			if m := removedMethodRecvRe.FindStringSubmatch(rm); m != nil {
				recv, meth := m[1], m[2]
				if recv == "Client" || recv == "ClientWithResponses" {
					if isCoreModelTarget(pkg, pkg+":"+recv+"."+meth) {
						escalateCore(fmt.Sprintf("%s: removed core client method %s.%s", fd.Path, recv, meth))
						return
					}
					for _, iface := range []string{"Client", "ClientInterface", "ClientWithResponses", "ClientWithResponsesInterface"} {
						if g.DeclaredSymbols[pkg][iface+"."+meth] {
							addSeed(pkg + ":" + iface + "." + meth)
						}
					}
				} else if g.DeclaredSymbols[pkg][recv] {
					if isCoreModelTarget(pkg, pkg+":"+recv) {
						escalateCore(fmt.Sprintf("%s: removed method on core %s", fd.Path, recv))
						return
					}
					addSeed(pkg + ":" + recv)
				}
			}
		}

		if h.NewCount == 0 {
			// Check first if deletion occurred inside ClientInterface / ClientWithResponsesInterface.
			handledInterfaceDeletion := false
			for _, sp := range spans {
				if sp.Kind != DeclKindInterfaceOuter {
					continue
				}
				if h.NewStart >= sp.StartLine && h.NewStart < sp.EndLine {
					handledInterfaceDeletion = true
					seededAny := false
					for _, rm := range h.RemovedLines {
						if isBlankOrNonDirectiveSingleComment(rm) {
							continue
						}
						m := removedInterfaceMethodRe.FindStringSubmatch(rm)
						if m == nil {
							escalateCore(fmt.Sprintf("%s: structural deletion in %v at line %d", fd.Path, sp.Targets, h.NewStart))
							return
						}
						mName := m[1]
						for _, iface := range []string{"Client", "ClientInterface", "ClientWithResponses", "ClientWithResponsesInterface"} {
							if g.DeclaredSymbols[pkg][iface+"."+mName] {
								addSeed(pkg + ":" + iface + "." + mName)
								seededAny = true
							}
						}
					}
					if !seededAny {
						escalateCore(fmt.Sprintf("%s: deleted client interface method with no surviving implementation at line %d", fd.Path, h.NewStart))
						return
					}
					break
				}
			}
			if handledInterfaceDeletion {
				continue
			}

			// Otherwise check enclosing non-interface declarations.
			mapped := false
			for _, sp := range spans {
				if sp.Kind == DeclKindImport || sp.Kind == DeclKindInterfaceOuter {
					continue
				}
				if h.NewStart >= sp.StartLine && h.NewStart < sp.EndLine {
					for _, t := range sp.Targets {
						if isCoreModelTarget(pkg, t) {
							escalateCore(fmt.Sprintf("%s: core symbol %s modified", fd.Path, t))
							return
						}
						addSeed(t)
					}
					mapped = true
					if sp.Kind != DeclKindInterfaceMethod {
						break
					}
				}
			}
			if !mapped && !isCleanTopLevelDeclRemoval(h.RemovedLines) {
				escalateCore(fmt.Sprintf("%s: unmapped deletion at line %d", fd.Path, h.NewStart))
				return
			}
			continue
		}

		hStart, hEnd := h.NewStart, h.NewStart+h.NewCount-1
		matched := false
		matchedMethod := false
		for _, sp := range spans {
			if sp.Kind == DeclKindImport {
				continue
			}
			if !rangesOverlap(hStart, hEnd, sp.StartLine, sp.EndLine) {
				continue
			}
			if sp.Kind == DeclKindInterfaceOuter {
				if matchedMethod {
					continue
				}
				escalateCore(fmt.Sprintf("%s:%d-%d modifies outer client interface", fd.Path, hStart, hEnd))
				return
			}
			for _, t := range sp.Targets {
				if isCoreModelTarget(pkg, t) {
					escalateCore(fmt.Sprintf("%s:%d-%d touches core symbol %s", fd.Path, hStart, hEnd, t))
					return
				}
				addSeed(t)
			}
			matched = true
			if sp.Kind == DeclKindInterfaceMethod {
				matchedMethod = true
			}
		}

		if !matched {
			escalateCore(fmt.Sprintf("%s:%d-%d outside mapped declarations", fd.Path, hStart, hEnd))
			return
		}
	}
}

func isCoreModelTarget(pkg, nodeID string) bool {
	sym, ok := strings.CutPrefix(nodeID, pkg+":")
	if !ok {
		return false
	}
	return coreModelSymbols[sym]
}

func (g *RepoGraph) handleProviderFileDiff(fd FileDiff, addSeed func(string), recordCloudTrace func(string, []string), addAllClouds func(string), addFullReason func(string)) {
	if fd.Status == StatusDeleted {
		g.handleDeletedProviderFile(fd, addSeed, recordCloudTrace, addAllClouds, addFullReason)
		return
	}

	spans := g.FileDecls[fd.Path]
	if fd.Status == StatusAdded {
		if len(g.FileCodeLines[fd.Path]) == 0 {
			return
		}
		for _, sp := range spans {
			if sp.Kind == DeclKindImport {
				if sp.IsBlankImp {
					reason := fmt.Sprintf("new blank import in %s", fd.Path)
					addFullReason(reason)
					addAllClouds(reason)
					return
				}
				continue
			}
			for _, t := range sp.Targets {
				addSeed(t)
			}
		}
		return
	}

	if len(fd.Hunks) == 0 {
		addFullReason(fmt.Sprintf("no hunk details for modified file %s", fd.Path))
		return
	}

	g.analyzeFileImports(fd, addSeed, addAllClouds, addFullReason)

	for _, h := range fd.Hunks {
		if g.hunkIsCommentOnly(fd.Path, h) {
			continue
		}

		// Inspect removed lines for BOTH pure deletions and replacement hunks.
		removedMapped := false
		for _, rm := range h.RemovedLines {
			if directiveLineRe.MatchString(rm) {
				addFullReason(fmt.Sprintf("%s: removed compiler directive at line %d", fd.Path, h.NewStart))
				return
			}
			if isExecutableBlankVarLine(rm) {
				addFullReason(fmt.Sprintf("%s: removed executable blank var initializer at line %d", fd.Path, h.NewStart))
				return
			}
			if removedInitFuncRe.MatchString(rm) {
				addFullReason(fmt.Sprintf("%s: removed init() at line %d", fd.Path, h.NewStart))
				return
			}
			if removedBlankImportRe.MatchString(rm) {
				addFullReason(fmt.Sprintf("%s: removed blank import at line %d", fd.Path, h.NewStart))
				return
			}
			if m := removedMethodRecvRe.FindStringSubmatch(rm); m != nil {
				for _, pkg := range []string{"provider", "provider_test"} {
					if g.DeclaredSymbols[pkg][m[1]] {
						addSeed(pkg + ":" + m[1])
						removedMapped = true
					}
				}
			}
		}

		if g.isPureImportHunk(fd.Path, h) {
			continue
		}

		if h.NewCount == 0 {
			mapped := removedMapped
			// If deletion occurred inside an enclosing declaration at HEAD, seed that declaration.
			for _, sp := range spans {
				if sp.Kind == DeclKindImport {
					continue
				}
				if h.NewStart >= sp.StartLine && h.NewStart < sp.EndLine {
					for _, t := range sp.Targets {
						addSeed(t)
					}
					mapped = true
				}
			}
			if !mapped && !isCleanTopLevelDeclRemoval(h.RemovedLines) {
				addFullReason(fmt.Sprintf("%s: unmapped deletion at line %d", fd.Path, h.NewStart))
				return
			}
			continue
		}

		hStart, hEnd := h.NewStart, h.NewStart+h.NewCount-1
		matched := false
		for _, sp := range spans {
			if sp.Kind == DeclKindImport {
				continue
			}
			if !rangesOverlap(hStart, hEnd, sp.StartLine, sp.EndLine) {
				continue
			}
			for _, t := range sp.Targets {
				addSeed(t)
			}
			matched = true
		}

		if !matched {
			addFullReason(fmt.Sprintf("%s:%d-%d outside mapped declarations", fd.Path, hStart, hEnd))
			return
		}
	}
}

func (g *RepoGraph) handleDeletedProviderFile(fd FileDiff, addSeed func(string), recordCloudTrace func(string, []string), addAllClouds func(string), addFullReason func(string)) {
	for _, h := range fd.Hunks {
		for _, rm := range h.RemovedLines {
			if directiveLineRe.MatchString(rm) {
				reason := fmt.Sprintf("deleted file %s contained compiler directive", fd.Path)
				addFullReason(reason)
				addAllClouds(reason)
				return
			}
			if isExecutableBlankVarLine(rm) {
				reason := fmt.Sprintf("deleted file %s contained executable blank var initializer", fd.Path)
				addFullReason(reason)
				addAllClouds(reason)
				return
			}
			if removedInitFuncRe.MatchString(rm) {
				reason := fmt.Sprintf("deleted file %s contained init()", fd.Path)
				addFullReason(reason)
				addAllClouds(reason)
				return
			}
			if removedBlankImportRe.MatchString(rm) {
				reason := fmt.Sprintf("deleted file %s contained blank import", fd.Path)
				addFullReason(reason)
				addAllClouds(reason)
				return
			}
			if m := removedMethodRecvRe.FindStringSubmatch(rm); m != nil {
				for _, pkg := range []string{"provider", "provider_test"} {
					if g.DeclaredSymbols[pkg][m[1]] {
						addSeed(pkg + ":" + m[1])
					}
				}
			}
			if m := removedTestAccRe.FindStringSubmatch(rm); m != nil {
				testName := m[1]
				if om := onboardingTestRe.FindStringSubmatch(testName); om != nil {
					cloud := strings.ToLower(om[1])
					// Only add onboarding cloud if that cloud still has tests at HEAD.
					for _, c := range g.TestNodeToOnboardingCloud {
						if c == cloud {
							recordCloudTrace(cloud, []string{"deleted " + fd.Path})
							break
						}
					}
					continue
				}
				prefix, _, _ := strings.Cut(testName, "_")
				if info, exists := g.EntityByPrefix[prefix]; exists {
					addSeed(info.CtorNodeID)
				}
			}
		}
	}
}

type importEntry struct {
	alias   string
	path    string
	isBlank bool
	isDot   bool
}

func (g *RepoGraph) analyzeFileImports(fd FileDiff, addSeed func(string), addAllClouds func(string), addFullReason func(string)) {
	addedCounts := make(map[importEntry]int)
	removedCounts := make(map[importEntry]int)

	for _, h := range fd.Hunks {
		if g.hunkIsCommentOnly(fd.Path, h) {
			continue
		}
		inBlock := g.isPureImportHunk(fd.Path, h)
		if h.NewCount > 0 {
			for _, sp := range g.FileDecls[fd.Path] {
				if sp.Kind != DeclKindImport {
					continue
				}
				if rangesOverlap(h.NewStart, h.NewStart+h.NewCount-1, sp.StartLine, sp.EndLine) && sp.IsBlankImp {
					reason := fmt.Sprintf("blank import changed in %s", fd.Path)
					addFullReason(reason)
					addAllClouds(reason)
					return
				}
			}
		}
		if inBlock {
			for _, line := range h.AddedLines {
				if entry, ok := parseImportSpecLine(line); ok {
					if entry.isBlank {
						reason := fmt.Sprintf("blank import added in %s", fd.Path)
						addFullReason(reason)
						addAllClouds(reason)
						return
					}
					addedCounts[entry]++
				}
			}
			for _, line := range h.RemovedLines {
				if entry, ok := parseImportSpecLine(line); ok {
					if entry.isBlank {
						reason := fmt.Sprintf("blank import removed in %s", fd.Path)
						addFullReason(reason)
						addAllClouds(reason)
						return
					}
					removedCounts[entry]++
				}
			}
			continue
		}
		for _, line := range h.RemovedLines {
			if removedBlankImportRe.MatchString(line) {
				reason := fmt.Sprintf("blank import removed in %s", fd.Path)
				addFullReason(reason)
				addAllClouds(reason)
				return
			}
			if removedDotImportRe.MatchString(line) || strings.HasPrefix(strings.TrimSpace(line), "import ") {
				if entry, ok := parseImportSpecLine(line); ok {
					removedCounts[entry]++
				}
			}
		}
	}

	netAdded := false
	netRemoved := false
	dotChanged := false
	for entry, cnt := range addedCounts {
		if cnt > removedCounts[entry] {
			netAdded = true
			if entry.isDot {
				dotChanged = true
			}
		}
	}
	for entry, cnt := range removedCounts {
		if cnt > addedCounts[entry] {
			netRemoved = true
			if entry.isDot {
				dotChanged = true
			}
		}
	}

	// Substitution (net addition + net removal, across single or split hunks) or dot-import change
	// can change the behavior of every declaration in the file, regardless of internal vs external package.
	if dotChanged || (netAdded && netRemoved) {
		for _, decl := range g.FileDecls[fd.Path] {
			if decl.Kind != DeclKindImport {
				for _, t := range decl.Targets {
					addSeed(t)
				}
			}
		}
	}
}

func parseImportSpecLine(line string) (importEntry, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "//") {
		return importEntry{}, false
	}
	if rest, hasImport := strings.CutPrefix(trimmed, "import"); hasImport {
		if rest == "" || (rest[0] != ' ' && rest[0] != '\t' && rest[0] != '(' && rest[0] != '"' && rest[0] != '_' && rest[0] != '.') {
			return importEntry{}, false
		}
		trimmed = strings.TrimSpace(rest)
	}
	first := strings.IndexByte(trimmed, '"')
	last := strings.LastIndexByte(trimmed, '"')
	if first < 0 || last <= first {
		return importEntry{}, false
	}
	path := trimmed[first+1 : last]
	if path == "" {
		return importEntry{}, false
	}
	alias := strings.TrimSpace(trimmed[:first])
	return importEntry{
		alias:   alias,
		path:    path,
		isBlank: alias == "_",
		isDot:   alias == ".",
	}, true
}

// isPureImportHunk reports whether a hunk lies entirely inside the file's import declarations.
func (g *RepoGraph) isPureImportHunk(relPath string, h DiffHunk) bool {
	blocks := g.FileImportBlocks[relPath]
	if len(blocks) == 0 {
		return false
	}

	inImportBlock := func(start, end int) bool {
		for _, blk := range blocks {
			if start >= blk.StartLine && end <= blk.EndLine {
				return true
			}
		}
		return false
	}

	if h.NewCount == 0 {
		return inImportBlock(h.NewStart, h.NewStart)
	}

	hStart, hEnd := h.NewStart, h.NewStart+h.NewCount-1
	if !inImportBlock(hStart, hEnd) {
		return false
	}

	for _, sp := range g.FileDecls[relPath] {
		if sp.Kind != DeclKindImport && rangesOverlap(hStart, hEnd, sp.StartLine, sp.EndLine) {
			return false
		}
	}
	return true
}

func isExecutableBlankVarLine(line string) bool {
	if !removedExecBlankVarRe.MatchString(line) {
		return false
	}
	return !strings.Contains(line, ")(nil)")
}

func isCleanTopLevelDeclRemoval(lines []string) bool {
	for _, rm := range lines {
		if isBlankOrNonDirectiveSingleComment(rm) {
			continue
		}
		if directiveLineRe.MatchString(rm) || isExecutableBlankVarLine(rm) {
			return false
		}
		trimmed := strings.TrimSpace(rm)
		return removedTopDeclStartRe.MatchString(trimmed)
	}
	return true
}

func rangesOverlap(aStart, aEnd, bStart, bEnd int) bool {
	return aStart <= bEnd && bStart <= aEnd
}

func formatMarkdownSummary(res *SelectionResult) string {
	var b strings.Builder
	b.WriteString("### Selective Acceptance Test Selection\n\n")
	fmt.Fprintf(&b, "- **Mode:** `%s`\n", res.Mode)
	fmt.Fprintf(&b, "- **Matched tests:** `%d` / `%d`\n", res.Count, res.Total)
	if res.Regex != "" {
		fmt.Fprintf(&b, "- **Regex:** `%s`\n", res.Regex)
	}
	if len(res.OnboardingClouds) > 0 {
		fmt.Fprintf(&b, "- **Onboarding clouds:** `%s`\n", strings.Join(res.OnboardingClouds, "`, `"))
	} else {
		b.WriteString("- **Onboarding clouds:** none\n")
	}
	fmt.Fprintf(&b, "- **Parallel-safe tests:** `%d`\n", res.ParallelCount)
	if res.SerialCount > 0 {
		fmt.Fprintf(&b, "- **Serial tests** (`resource.Test`, one run at a time across CI): `%s`\n", strings.Join(res.SerialTests, "`, `"))
	} else {
		b.WriteString("- **Serial tests:** none\n")
	}

	if len(res.FullReasons) > 0 {
		b.WriteString("\n**Full-suite escalation reasons:**\n")
		for _, r := range res.FullReasons {
			fmt.Fprintf(&b, "- %s\n", r)
		}
	}

	if len(res.Traces) > 0 {
		b.WriteString("\n| Target | Dependency Trace |\n")
		b.WriteString("| --- | --- |\n")
		for _, tr := range res.Traces {
			fmt.Fprintf(&b, "| `%s` | `%s` |\n", tr.Target, strings.Join(tr.Path, " -> "))
		}
	}

	return b.String()
}
