// Package testaccnaming enforces canonical TestAcc* function naming,
// single-entity acceptance test files, and filename-to-entity alignment:
//
//   - Non-onboarding resources (New<Entity>Resource -> doit_<snake>):
//     TestAcc<Entity> or TestAcc<Entity>_<Case> in <snake>_*_test.go
//     (not <snake>_data_source_test.go).
//   - Non-onboarding data sources (New<Entity>DataSource -> doit_<snake>):
//     TestAcc<Entity>DataSource or TestAcc<Entity>DataSource_<Case> in
//     <snake>_data_source*_test.go.
//   - Onboarding (v2):
//     TestAccOnboarding<Aws|Gcp|Azure><Billing|Cloudconnect><Name> in
//     <product>_v2_<cloud>_*_test.go.
//   - Each acceptance test file defines TestAcc* tests for at most one entity.
package testaccnaming

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

var onboardingTestPattern = regexp.MustCompile(`^TestAccOnboarding(Aws|Gcp|Azure)(Billing|Cloudconnect)[A-Z][A-Za-z0-9_]*$`)

type registeredEntity struct {
	Prefix string
	Snake  string
}

// registeredEntitiesFact carries the canonical TestAcc* prefixes derived from
// the provider's Resources() and DataSources() registries so external test
// packages (package foo_test) can validate test names against them.
// Fields are sorted slices so gob encoding is deterministic.
type registeredEntitiesFact struct {
	Resources   []registeredEntity
	DataSources []registeredEntity
}

func (*registeredEntitiesFact) AFact() {}

func (f *registeredEntitiesFact) String() string {
	return fmt.Sprintf("registered_entities(resources=%d,datasources=%d)", len(f.Resources), len(f.DataSources))
}

type entityIndex struct {
	resources   map[string]string
	dataSources map[string]string
}

// Analyzer is the go/analysis Analyzer for testaccnaming.
var Analyzer = &analysis.Analyzer{
	Name:      "testaccnaming",
	Doc:       "Enforces canonical TestAcc* naming, single-entity acceptance test files, and filename alignment.",
	Run:       run,
	FactTypes: []analysis.Fact{new(registeredEntitiesFact)},
}

func run(pass *analysis.Pass) (any, error) {
	localIdx := extractRegisteredEntities(pass)
	idx := loadRegisteredEntities(pass, localIdx)
	checkTestAccFiles(pass, idx)
	return nil, nil
}

func extractRegisteredEntities(pass *analysis.Pass) *entityIndex {
	if strings.HasSuffix(pass.Pkg.Name(), "_test") {
		return nil
	}

	idx := &entityIndex{
		resources:   make(map[string]string),
		dataSources: make(map[string]string),
	}

	type registryEntry struct {
		isResource bool
		prefix     string
		snake      string
		pos        token.Pos
	}
	var entries []registryEntry

	for _, file := range pass.Files {
		tf := pass.Fset.File(file.Pos())
		if tf == nil || strings.HasSuffix(filepath.Base(tf.Name()), "_test.go") {
			continue
		}

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Name == nil || fn.Body == nil {
				continue
			}

			var isResource bool
			switch fn.Name.Name {
			case "Resources":
				isResource = true
			case "DataSources":
				isResource = false
			default:
				continue
			}

			if !returnsConstructorSlice(fn.Type) {
				continue
			}

			ast.Inspect(fn.Body, func(n ast.Node) bool {
				ret, ok := n.(*ast.ReturnStmt)
				if !ok || len(ret.Results) != 1 {
					return true
				}
				lit, ok := ret.Results[0].(*ast.CompositeLit)
				if !ok {
					return true
				}
				for _, elt := range lit.Elts {
					ident, ok := elt.(*ast.Ident)
					if !ok {
						pass.Reportf(elt.Pos(), "provider %s registry entry must be a constructor identifier", fn.Name.Name)
						continue
					}
					entity, valid := parseConstructorEntity(ident.Name, isResource)
					if !valid {
						wantSuffix := "DataSource"
						if isResource {
							wantSuffix = "Resource"
						}
						pass.Reportf(ident.Pos(), "provider %s constructor %q must be named New<Entity>%s without underscores or Onboarding prefix", fn.Name.Name, ident.Name, wantSuffix)
						continue
					}
					prefix := "TestAcc" + entity
					if !isResource {
						prefix += "DataSource"
					}
					entries = append(entries, registryEntry{
						isResource: isResource,
						prefix:     prefix,
						snake:      pascalToSnake(entity),
						pos:        ident.Pos(),
					})
				}
				return false
			})
		}
	}

	for _, e := range entries {
		if e.isResource {
			if _, collides := idx.dataSources[e.prefix]; collides {
				pass.Reportf(e.pos, "resource test prefix %q collides with a registered data source prefix", e.prefix)
				continue
			}
			idx.resources[e.prefix] = e.snake
		} else {
			if _, collides := idx.resources[e.prefix]; collides {
				pass.Reportf(e.pos, "data source test prefix %q collides with a registered resource prefix", e.prefix)
				continue
			}
			idx.dataSources[e.prefix] = e.snake
		}
	}

	if len(idx.resources) == 0 && len(idx.dataSources) == 0 {
		return nil
	}

	fact := &registeredEntitiesFact{
		Resources:   sortedEntities(idx.resources),
		DataSources: sortedEntities(idx.dataSources),
	}
	pass.ExportPackageFact(fact)
	return idx
}

func sortedEntities(m map[string]string) []registeredEntity {
	out := make([]registeredEntity, 0, len(m))
	for prefix, snake := range m {
		out = append(out, registeredEntity{Prefix: prefix, Snake: snake})
	}
	slices.SortFunc(out, func(a, b registeredEntity) int {
		return cmp.Compare(a.Prefix, b.Prefix)
	})
	return out
}

func returnsConstructorSlice(ft *ast.FuncType) bool {
	if ft == nil || ft.Results == nil || len(ft.Results.List) != 1 {
		return false
	}
	arr, ok := ft.Results.List[0].Type.(*ast.ArrayType)
	if !ok || arr.Len != nil {
		return false
	}
	elemFn, ok := arr.Elt.(*ast.FuncType)
	if !ok || elemFn.Results == nil || len(elemFn.Results.List) != 1 {
		return false
	}
	return elemFn.Params == nil || len(elemFn.Params.List) == 0
}

func parseConstructorEntity(name string, isResource bool) (string, bool) {
	suffix := "DataSource"
	if isResource {
		suffix = "Resource"
	}
	if !strings.HasPrefix(name, "New") || !strings.HasSuffix(name, suffix) {
		return "", false
	}
	entity := strings.TrimSuffix(strings.TrimPrefix(name, "New"), suffix)
	if entity == "" || strings.Contains(entity, "_") || strings.HasPrefix(entity, "Onboarding") {
		return "", false
	}
	return entity, true
}

func loadRegisteredEntities(pass *analysis.Pass, localIdx *entityIndex) *entityIndex {
	if localIdx != nil {
		return localIdx
	}
	if pass.Pkg == nil {
		return nil
	}
	merged := &entityIndex{
		resources:   make(map[string]string),
		dataSources: make(map[string]string),
	}
	for _, imp := range pass.Pkg.Imports() {
		var imported registeredEntitiesFact
		if pass.ImportPackageFact(imp, &imported) {
			for _, e := range imported.Resources {
				merged.resources[e.Prefix] = e.Snake
			}
			for _, e := range imported.DataSources {
				merged.dataSources[e.Prefix] = e.Snake
			}
		}
	}
	if len(merged.resources) == 0 && len(merged.dataSources) == 0 {
		return nil
	}
	return merged
}

func checkTestAccFiles(pass *analysis.Pass, idx *entityIndex) {
	for _, file := range pass.Files {
		tf := pass.Fset.File(file.Pos())
		if tf == nil {
			continue
		}
		base := filepath.Base(tf.Name())
		if !strings.HasSuffix(base, "_test.go") || strings.HasSuffix(base, "_internal_test.go") {
			continue
		}

		firstOwner := ""
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name == nil {
				continue
			}
			name := fn.Name.Name
			if !strings.HasPrefix(name, "TestAcc") {
				continue
			}

			if idx == nil {
				pass.Reportf(fn.Name.Pos(), "acceptance test %s found in package with no registered provider entities", name)
				continue
			}

			owner, wantFileDesc, fileOK := validateTestAccFunc(name, base, idx)
			if owner == "" {
				pass.Reportf(fn.Name.Pos(), "%s", wantFileDesc)
				continue
			}

			if firstOwner != "" && owner != firstOwner {
				pass.Reportf(fn.Name.Pos(),
					"acceptance test %s (%s) is mixed with %s in %s; split multi-entity test files so each file covers one entity",
					name, owner, firstOwner, base)
				continue
			}
			if firstOwner == "" {
				firstOwner = owner
			}

			if !fileOK {
				pass.Reportf(fn.Name.Pos(),
					"acceptance test %s must live in a file named %s, not %s",
					name, wantFileDesc, base)
			}
		}
	}
}

func validateTestAccFunc(name, base string, idx *entityIndex) (owner, desc string, fileOK bool) {
	if strings.HasPrefix(name, "TestAccOnboarding") {
		m := onboardingTestPattern.FindStringSubmatch(name)
		if m == nil {
			return "", fmt.Sprintf("onboarding test %s must match TestAccOnboarding<Aws|Gcp|Azure><Billing|Cloudconnect><Name>", name), false
		}
		prefix, _, _ := strings.Cut(name, "_")
		wantPrefix := strings.ToLower(m[2]) + "_v2_" + strings.ToLower(m[1]) + "_"
		return prefix, wantPrefix + "*_test.go", strings.HasPrefix(base, wantPrefix)
	}

	prefix, suffix, hasUnderscore := strings.Cut(name, "_")
	if hasUnderscore && suffix == "" {
		return "", fmt.Sprintf("acceptance test %s has a trailing underscore with no case name", name), false
	}

	if snake, ok := idx.resources[prefix]; ok {
		validFile := strings.HasPrefix(base, snake+"_") && base != snake+"_data_source_test.go"
		return prefix, snake + "_*_test.go (excluding " + snake + "_data_source_test.go)", validFile
	}

	if snake, ok := idx.dataSources[prefix]; ok {
		validFile := strings.HasPrefix(base, snake+"_data_source")
		return prefix, snake + "_data_source*_test.go", validFile
	}

	if trimmed, hadResource := strings.CutSuffix(prefix, "Resource"); hadResource {
		if _, ok := idx.resources[trimmed]; ok {
			return "", fmt.Sprintf("acceptance test %s uses redundant Resource suffix; rename prefix to %s", name, trimmed), false
		}
	}
	if _, ok := idx.dataSources[prefix+"DataSource"]; ok {
		return "", fmt.Sprintf("data source acceptance test %s is missing DataSource suffix; rename prefix to %sDataSource", name, prefix), false
	}

	return "", fmt.Sprintf("acceptance test %s has unrecognized prefix %q (must match a registered resource TestAcc<Entity> or data source TestAcc<Entity>DataSource)", name, prefix), false
}

func pascalToSnake(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 4)
	for i := range len(s) {
		c := s[i]
		if i > 0 && c >= 'A' && c <= 'Z' {
			prev := s[i-1]
			if (prev >= 'a' && prev <= 'z') || (prev >= '0' && prev <= '9') {
				b.WriteByte('_')
			}
		}
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b.WriteByte(c)
	}
	return b.String()
}
