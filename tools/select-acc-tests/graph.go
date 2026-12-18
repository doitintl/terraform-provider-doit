package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	modulePrefix        = "github.com/doitintl/terraform-provider-doit/"
	providerImportPath  = modulePrefix + "internal/provider"
	modelsV1ImportPath  = modulePrefix + "internal/provider/models"
	modelsV2ImportPath  = modulePrefix + "internal/provider/models/v2"
	generatedPkgInfix   = "internal/provider/"
	modelsV1RelPath     = "internal/provider/models/models_gen.go"
	modelsV2RelPath     = "internal/provider/models/v2/models_gen.go"
	registryRelPath     = "internal/provider/provider_registry.go"
	providerFallbackRel = "internal/provider/provider.go"
	tfResourceTestPath  = "github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

var (
	onboardingTestRe  = regexp.MustCompile(`^TestAccOnboarding(Aws|Gcp|Azure)(Billing|Cloudconnect)[A-Z][A-Za-z0-9_]*$`)
	onboardingSnakeRe = regexp.MustCompile(`^(?:billing|cloudconnect)_v2_(aws|gcp|azure)_`)
)

// DeclKind classifies a top-level declaration span within a parsed Go file.
type DeclKind int

const (
	// DeclKindNormal represents a regular func, method, type, var, or const declaration.
	DeclKindNormal DeclKind = iota
	// DeclKindInterfaceMethod represents an individual method entry inside ClientInterface / ClientWithResponsesInterface.
	DeclKindInterfaceMethod
	// DeclKindInterfaceOuter represents the outer ClientInterface / ClientWithResponsesInterface block.
	DeclKindInterfaceOuter
	// DeclKindIotaBlock represents an entire iota const block.
	DeclKindIotaBlock
	// DeclKindBlankVar represents a blank-identifier var _ declaration.
	DeclKindBlankVar
	// DeclKindImport represents a single import spec.
	DeclKindImport
)

// LineRange represents an inclusive 1-based line range.
type LineRange struct {
	StartLine int
	EndLine   int
}

// DeclSpan describes a line range in a source file and the graph node(s) it maps to.
type DeclSpan struct {
	StartLine  int
	EndLine    int
	Kind       DeclKind
	Targets    []string
	ImportPath string
	ImportName string
	IsBlankImp bool
}

// RegistryElemSpan tracks a single constructor entry inside provider_registry.go.
type RegistryElemSpan struct {
	StartLine int
	EndLine   int
	CtorName  string
}

// RegistryMethodSpan tracks the outer Resources()/DataSources() methods and their return slices.
type RegistryMethodSpan struct {
	StartLine   int
	EndLine     int
	SliceStart  int
	SliceEnd    int
	Elements    []RegistryElemSpan
	MethodName  string
	HasSliceLit bool
}

// EntityInfo holds metadata about a registered resource or data source constructor.
type EntityInfo struct {
	CtorName   string // e.g. NewAlertResource
	CtorNodeID string // e.g. provider:NewAlertResource
	Prefix     string // e.g. TestAccAlert or TestAccAlertDataSource
	Snake      string // e.g. alert
	IsResource bool
}

type parsedDecl struct {
	pkg       string
	relPath   string
	nodeID    string
	node      ast.Node
	recvName  string
	recvIdent string
	imports   map[string]string // local import alias -> full import path
	dotImps   []string          // dot-imported internal subpackages
	hasV1     bool
	hasV2     bool
}

type parsedFile struct {
	pkg       string
	relPath   string
	src       []byte
	file      *ast.File
	fset      *token.FileSet
	imports   map[string]string
	dotImps   []string
	blankImps []string
	hasV1     bool
	hasV2     bool
}

type onboardingTestFile struct {
	src    string
	clouds map[string]bool
}

// RepoGraph holds the declaration index, reverse-dependency edges, entity registry,
// and test mappings built from the repository at HEAD.
type RepoGraph struct {
	RepoDir string

	// FileDecls maps repo-relative Go path -> declaration spans in that file.
	FileDecls map[string][]DeclSpan
	// FileImportBlocks maps repo-relative Go path -> full import GenDecl line ranges.
	FileImportBlocks map[string][]LineRange
	// FileRawStringSpans maps repo-relative Go path -> multiline raw string literal line ranges.
	FileRawStringSpans map[string][]LineRange
	// FileCodeLines maps repo-relative Go path -> set of 1-based lines containing non-comment Go tokens (or compiler directives).
	FileCodeLines map[string]map[int]bool
	// FileImports maps repo-relative Go path -> local import alias -> full import path.
	FileImports map[string]map[string]string

	// RegistryPath is the repo-relative path where Resources()/DataSources() were found.
	RegistryPath  string
	RegistrySpans []RegistryMethodSpan

	// Entities maps constructor node ID ("provider:NewAlertResource") -> EntityInfo.
	Entities map[string]EntityInfo
	// EntityByPrefix maps main TestAcc prefix ("TestAccAlert") -> EntityInfo.
	EntityByPrefix map[string]EntityInfo

	// MainTestsByPrefix maps main TestAcc prefix -> sorted TestAcc function names.
	MainTestsByPrefix map[string][]string
	// TestNodeToMainPrefix maps "provider_test:TestAccAlert_Basic" -> "TestAccAlert".
	TestNodeToMainPrefix map[string]string
	// TestNodeToOnboardingCloud maps "provider_test:TestAccOnboardingAws..." -> "aws".
	TestNodeToOnboardingCloud map[string]string
	// OnboardingCloudsByEntity maps constructor node ID -> set of clouds ("aws", "azure", "gcp").
	OnboardingCloudsByEntity map[string]map[string]bool
	// OnboardingTestFiles maps onboarding test file path -> source text and covered clouds.
	OnboardingTestFiles map[string]onboardingTestFile
	// InitNodes records all package initializer node IDs (func init() and unreferenced/blank executable var initializers).
	InitNodes map[string]bool
	// ExecVarNodes records named package var nodes with executable initializer calls.
	ExecVarNodes map[string]bool
	// inheritedConstEdges stores (precedingConstNodeID, inheritingConstNodeID) pairs.
	inheritedConstEdges [][2]string
	// TotalMainTests is the total number of non-onboarding TestAcc* functions in internal/provider.
	TotalMainTests int
	// SerialMainTests holds the main TestAcc* functions that call resource.Test instead of
	// resource.ParallelTest. They use fixtures or singletons shared by every run, so CI runs
	// them in a job that holds one concurrency group across all runs.
	SerialMainTests map[string]bool

	// DeclaredSymbols maps package name ("provider", "models", "models/v2", "provider_test") -> set of declared symbol/method names.
	DeclaredSymbols map[string]map[string]bool
	// ClientMethods maps "models" / "models/v2" -> set of method names on Client/ClientInterface/ClientWithResponses*.
	ClientMethods map[string]map[string]bool
	// ModelsV2Entities holds constructor node IDs for entities whose files reference models/v2.
	ModelsV2Entities []string

	// RevEdges maps dependency nodeID -> set of dependent nodeIDs.
	RevEdges map[string]map[string]bool
}

func buildRepoGraph(repoDir string) (*RepoGraph, error) {
	g := &RepoGraph{
		RepoDir:                   repoDir,
		FileDecls:                 make(map[string][]DeclSpan),
		FileImportBlocks:          make(map[string][]LineRange),
		FileRawStringSpans:        make(map[string][]LineRange),
		FileCodeLines:             make(map[string]map[int]bool),
		FileImports:               make(map[string]map[string]string),
		Entities:                  make(map[string]EntityInfo),
		EntityByPrefix:            make(map[string]EntityInfo),
		MainTestsByPrefix:         make(map[string][]string),
		TestNodeToMainPrefix:      make(map[string]string),
		TestNodeToOnboardingCloud: make(map[string]string),
		OnboardingCloudsByEntity:  make(map[string]map[string]bool),
		OnboardingTestFiles:       make(map[string]onboardingTestFile),
		InitNodes:                 make(map[string]bool),
		ExecVarNodes:              make(map[string]bool),
		SerialMainTests:           make(map[string]bool),
		DeclaredSymbols: map[string]map[string]bool{
			"models":        make(map[string]bool),
			"models/v2":     make(map[string]bool),
			"provider":      make(map[string]bool),
			"provider_test": make(map[string]bool),
		},
		ClientMethods: map[string]map[string]bool{
			"models":    make(map[string]bool),
			"models/v2": make(map[string]bool),
		},
		RevEdges: make(map[string]map[string]bool),
	}

	var files []*parsedFile

	// Parse models and models/v2 generated files if present.
	for _, spec := range []struct {
		pkg     string
		relPath string
	}{
		{"models", modelsV1RelPath},
		{"models/v2", modelsV2RelPath},
	} {
		pf, err := parseOptionalGoFile(repoDir, spec.pkg, spec.relPath)
		if err != nil {
			return nil, err
		}
		if pf != nil {
			files = append(files, pf)
		}
	}

	// Parse internal/provider/*.go (excluding *_internal_test.go).
	provEntries, err := os.ReadDir(filepath.Join(repoDir, "internal", "provider"))
	if err != nil {
		return nil, fmt.Errorf("reading internal/provider: %w", err)
	}
	for _, entry := range provEntries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_internal_test.go") {
			continue
		}
		relPath := filepath.ToSlash(filepath.Join("internal", "provider", name))
		pf, err := parseGoFile(repoDir, "", relPath)
		if err != nil {
			return nil, err
		}
		switch pf.file.Name.Name {
		case "provider":
			pf.pkg = "provider"
		case "provider_test":
			pf.pkg = "provider_test"
		default:
			continue
		}
		files = append(files, pf)
	}

	knownStructs := map[string]map[string]bool{
		"models":        make(map[string]bool),
		"models/v2":     make(map[string]bool),
		"provider":      make(map[string]bool),
		"provider_test": make(map[string]bool),
	}
	structClientFields := map[string]map[string]map[string]string{
		"models":        make(map[string]map[string]string),
		"models/v2":     make(map[string]map[string]string),
		"provider":      make(map[string]map[string]string),
		"provider_test": make(map[string]map[string]string),
	}

	var decls []parsedDecl

	// Pass 1: Index declared symbols, line spans, code lines, and imports.
	for _, pf := range files {
		codeLines, rawSpans := scanCodeLines(pf.src)
		g.FileCodeLines[pf.relPath] = codeLines
		g.FileRawStringSpans[pf.relPath] = rawSpans
		g.FileImports[pf.relPath] = pf.imports
		fileDecls := g.indexFileDeclarations(pf, knownStructs[pf.pkg], structClientFields[pf.pkg])
		decls = append(decls, fileDecls...)
	}

	// Pass 2: Extract registry entries from provider_registry.go (or provider.go fallback).
	g.extractRegistry(files)

	// Pass 3: Index all TestAcc* functions and onboarding entity->cloud mappings.
	g.indexTestsAndOnboardingClouds(files)
	if err := g.indexSerialTests(files); err != nil {
		return nil, err
	}

	// Pass 4: Build reverse dependency edges.
	g.buildEdges(files, decls, knownStructs, structClientFields)

	// Identify entities whose implementation files import models/v2 (used if models/v2 core Client changes).
	v2Importers := make(map[string]bool)
	for _, pf := range files {
		if pf.pkg == "provider" && pf.hasV2 {
			v2Importers[pf.relPath] = true
		}
	}
	g.ModelsV2Entities = g.findModelsV2Entities(v2Importers)

	return g, nil
}

func parseOptionalGoFile(repoDir, pkg, relPath string) (*parsedFile, error) {
	abs := filepath.Join(repoDir, filepath.FromSlash(relPath))
	if _, err := os.Stat(abs); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return parseGoFile(repoDir, pkg, relPath)
}

func parseGoFile(repoDir, pkg, relPath string) (*parsedFile, error) {
	abs := filepath.Join(repoDir, filepath.FromSlash(relPath))
	// #nosec G304 -- reading repository source files inside repoDir.
	src, err := os.ReadFile(abs)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", relPath, err)
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, abs, src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: %w", relPath, err)
	}

	imports := make(map[string]string)
	var dotImps, blankImps []string
	var hasV1, hasV2 bool

	for _, imp := range file.Imports {
		impPath := strings.Trim(imp.Path.Value, `"`)
		switch impPath {
		case modelsV1ImportPath:
			hasV1 = true
		case modelsV2ImportPath:
			hasV2 = true
		}
		if imp.Name != nil {
			switch imp.Name.Name {
			case "_":
				if isTrackedInternalPkg(impPath) {
					blankImps = append(blankImps, impPath)
				}
				continue
			case ".":
				if isTrackedInternalPkg(impPath) {
					dotImps = append(dotImps, impPath)
				}
				continue
			default:
				imports[imp.Name.Name] = impPath
				continue
			}
		}
		imports[defaultImportName(impPath)] = impPath
	}

	return &parsedFile{
		pkg:       pkg,
		relPath:   relPath,
		src:       src,
		file:      file,
		fset:      fset,
		imports:   imports,
		dotImps:   dotImps,
		blankImps: blankImps,
		hasV1:     hasV1,
		hasV2:     hasV2,
	}, nil
}

func isTrackedInternalPkg(impPath string) bool {
	return impPath == providerImportPath ||
		impPath == modelsV1ImportPath ||
		impPath == modelsV2ImportPath ||
		strings.HasPrefix(impPath, providerImportPath+"/resource_") ||
		strings.HasPrefix(impPath, providerImportPath+"/datasource_")
}

// scanCodeLines returns the set of 1-based line numbers containing at least one
// non-comment Go token or a Go compiler directive comment (//go: or // +build),
// along with line ranges of multiline raw string literals.
func scanCodeLines(src []byte) (map[int]bool, []LineRange) {
	fset := token.NewFileSet()
	tf := fset.AddFile("", fset.Base(), len(src))
	var s scanner.Scanner
	s.Init(tf, src, nil, scanner.ScanComments)

	codeLines := make(map[int]bool)
	var rawSpans []LineRange
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON && lit == "\n" {
			// Skip synthetic semicolons inserted by Go's scanner at line endings.
			continue
		}
		startLine := fset.Position(pos).Line
		if tok == token.COMMENT {
			if isDirectiveComment(lit) {
				endLine := startLine + strings.Count(lit, "\n")
				for ln := startLine; ln <= endLine; ln++ {
					codeLines[ln] = true
				}
			}
			continue
		}
		endLine := startLine
		if strings.Contains(lit, "\n") {
			endLine += strings.Count(lit, "\n")
			if tok == token.STRING && strings.HasPrefix(lit, "`") && endLine > startLine {
				rawSpans = append(rawSpans, LineRange{StartLine: startLine, EndLine: endLine})
			}
		}
		for ln := startLine; ln <= endLine; ln++ {
			codeLines[ln] = true
		}
	}
	return codeLines, rawSpans
}

func isDirectiveComment(lit string) bool {
	return strings.HasPrefix(lit, "//go:") ||
		strings.HasPrefix(lit, "// +build") ||
		strings.HasPrefix(lit, "/*go:")
}

func (g *RepoGraph) indexFileDeclarations(pf *parsedFile, knownStructs map[string]bool, structClientFields map[string]map[string]string) []parsedDecl {
	var out []parsedDecl
	isModelsPkg := pf.pkg == "models" || pf.pkg == "models/v2"

	for _, decl := range pf.file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Name == nil {
				continue
			}
			startLine := pf.fset.Position(d.Pos()).Line
			endLine := pf.fset.Position(d.End()).Line

			var sym string
			var recvName, recvIdent string
			isInit := false
			if d.Recv != nil && len(d.Recv.List) > 0 {
				recvName = exprTypeName(d.Recv.List[0].Type)
				if len(d.Recv.List[0].Names) > 0 {
					recvIdent = d.Recv.List[0].Names[0].Name
				}
				if recvName != "" {
					sym = recvName + "." + d.Name.Name
					if isModelsPkg && (recvName == "Client" || recvName == "ClientWithResponses") {
						g.ClientMethods[pf.pkg][d.Name.Name] = true
					}
				} else {
					sym = d.Name.Name
				}
			} else if d.Name.Name == "init" {
				sym = fmt.Sprintf("init#%s:%d", pf.relPath, startLine)
				isInit = true
			} else {
				sym = d.Name.Name
			}

			nodeID := pf.pkg + ":" + sym
			if isInit {
				g.InitNodes[nodeID] = true
			}
			g.DeclaredSymbols[pf.pkg][sym] = true
			g.FileDecls[pf.relPath] = append(g.FileDecls[pf.relPath], DeclSpan{
				StartLine: startLine,
				EndLine:   endLine,
				Kind:      DeclKindNormal,
				Targets:   []string{nodeID},
			})
			out = append(out, parsedDecl{
				pkg:       pf.pkg,
				relPath:   pf.relPath,
				nodeID:    nodeID,
				node:      d,
				recvName:  recvName,
				recvIdent: recvIdent,
				imports:   pf.imports,
				dotImps:   pf.dotImps,
				hasV1:     pf.hasV1,
				hasV2:     pf.hasV2,
			})

		case *ast.GenDecl:
			switch d.Tok {
			case token.IMPORT:
				g.FileImportBlocks[pf.relPath] = append(g.FileImportBlocks[pf.relPath], LineRange{
					StartLine: pf.fset.Position(d.Pos()).Line,
					EndLine:   pf.fset.Position(d.End()).Line,
				})
				for _, spec := range d.Specs {
					imp, ok := spec.(*ast.ImportSpec)
					if !ok {
						continue
					}
					impPath := strings.Trim(imp.Path.Value, `"`)
					localName := defaultImportName(impPath)
					isBlank := false
					if imp.Name != nil {
						if imp.Name.Name == "_" {
							isBlank = true
						}
						localName = imp.Name.Name
					}
					g.FileDecls[pf.relPath] = append(g.FileDecls[pf.relPath], DeclSpan{
						StartLine:  pf.fset.Position(imp.Pos()).Line,
						EndLine:    pf.fset.Position(imp.End()).Line,
						Kind:       DeclKindImport,
						ImportPath: impPath,
						ImportName: localName,
						IsBlankImp: isBlank,
					})
				}

			case token.TYPE:
				for _, spec := range d.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok || ts.Name == nil {
						continue
					}
					sym := ts.Name.Name
					nodeID := pf.pkg + ":" + sym
					g.DeclaredSymbols[pf.pkg][sym] = true
					if st, isStruct := ts.Type.(*ast.StructType); isStruct {
						knownStructs[sym] = true
						if !isModelsPkg && st.Fields != nil {
							for _, field := range st.Fields.List {
								mPkg := resolveClientTypeExpr(field.Type, pf.imports)
								if mPkg == "" {
									continue
								}
								if structClientFields[sym] == nil {
									structClientFields[sym] = make(map[string]string)
								}
								if len(field.Names) == 0 {
									structClientFields[sym][""] = mPkg
									continue
								}
								for _, fn := range field.Names {
									structClientFields[sym][fn.Name] = mPkg
								}
							}
						}
					}

					startLine := pf.fset.Position(ts.Pos()).Line
					endLine := pf.fset.Position(ts.End()).Line
					if len(d.Specs) == 1 && d.Lparen == token.NoPos {
						startLine = pf.fset.Position(d.Pos()).Line
						endLine = pf.fset.Position(d.End()).Line
					}

					if isModelsPkg && (sym == "ClientInterface" || sym == "ClientWithResponsesInterface") {
						if iface, ok := ts.Type.(*ast.InterfaceType); ok && iface.Methods != nil {
							for _, m := range iface.Methods.List {
								if len(m.Names) == 0 {
									continue
								}
								mName := m.Names[0].Name
								mSym := sym + "." + mName
								mNodeID := pf.pkg + ":" + mSym
								g.DeclaredSymbols[pf.pkg][mSym] = true
								g.ClientMethods[pf.pkg][mName] = true
								g.FileDecls[pf.relPath] = append(g.FileDecls[pf.relPath], DeclSpan{
									StartLine: pf.fset.Position(m.Pos()).Line,
									EndLine:   pf.fset.Position(m.End()).Line,
									Kind:      DeclKindInterfaceMethod,
									Targets:   []string{mNodeID},
								})
								out = append(out, parsedDecl{
									pkg:     pf.pkg,
									relPath: pf.relPath,
									nodeID:  mNodeID,
									node:    m,
									imports: pf.imports,
									dotImps: pf.dotImps,
									hasV1:   pf.hasV1,
									hasV2:   pf.hasV2,
								})
							}
							g.FileDecls[pf.relPath] = append(g.FileDecls[pf.relPath], DeclSpan{
								StartLine: startLine,
								EndLine:   endLine,
								Kind:      DeclKindInterfaceOuter,
								Targets:   []string{nodeID},
							})
							continue
						}
					}

					g.FileDecls[pf.relPath] = append(g.FileDecls[pf.relPath], DeclSpan{
						StartLine: startLine,
						EndLine:   endLine,
						Kind:      DeclKindNormal,
						Targets:   []string{nodeID},
					})
					out = append(out, parsedDecl{
						pkg:     pf.pkg,
						relPath: pf.relPath,
						nodeID:  nodeID,
						node:    ts,
						imports: pf.imports,
						dotImps: pf.dotImps,
						hasV1:   pf.hasV1,
						hasV2:   pf.hasV2,
					})
				}

			case token.CONST, token.VAR:
				if d.Tok == token.CONST && declUsesIota(d) {
					var targets []string
					var lastType ast.Expr
					var lastValues []ast.Expr
					var prevTargets []string
					for _, spec := range d.Specs {
						vs, ok := spec.(*ast.ValueSpec)
						if !ok {
							continue
						}
						evalSpec := vs
						inherited := false
						if len(vs.Values) > 0 {
							lastType = vs.Type
							lastValues = vs.Values
						} else if len(lastValues) > 0 {
							inherited = true
							evalSpec = &ast.ValueSpec{
								Names:  vs.Names,
								Type:   lastType,
								Values: lastValues,
							}
						}
						var curTargets []string
						for _, name := range vs.Names {
							if name.Name == "_" {
								continue
							}
							nodeID := pf.pkg + ":" + name.Name
							g.DeclaredSymbols[pf.pkg][name.Name] = true
							targets = append(targets, nodeID)
							curTargets = append(curTargets, nodeID)
							out = append(out, parsedDecl{
								pkg:     pf.pkg,
								relPath: pf.relPath,
								nodeID:  nodeID,
								node:    evalSpec,
								imports: pf.imports,
								dotImps: pf.dotImps,
								hasV1:   pf.hasV1,
								hasV2:   pf.hasV2,
							})
							if inherited {
								for _, prevID := range prevTargets {
									g.inheritedConstEdges = append(g.inheritedConstEdges, [2]string{prevID, nodeID})
								}
							}
						}
						if len(curTargets) > 0 {
							prevTargets = curTargets
						}
					}
					if len(targets) > 0 {
						g.FileDecls[pf.relPath] = append(g.FileDecls[pf.relPath], DeclSpan{
							StartLine: pf.fset.Position(d.Pos()).Line,
							EndLine:   pf.fset.Position(d.End()).Line,
							Kind:      DeclKindIotaBlock,
							Targets:   targets,
						})
					}
					continue
				}

				var lastConstType ast.Expr
				var lastConstValues []ast.Expr
				var prevConstTargets []string
				for _, spec := range d.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					startLine := pf.fset.Position(vs.Pos()).Line
					endLine := pf.fset.Position(vs.End()).Line
					if len(d.Specs) == 1 && d.Lparen == token.NoPos {
						startLine = pf.fset.Position(d.Pos()).Line
						endLine = pf.fset.Position(d.End()).Line
					}

					evalSpec := vs
					inheritedConst := false
					if d.Tok == token.CONST {
						if len(vs.Values) > 0 {
							lastConstType = vs.Type
							lastConstValues = vs.Values
						} else if len(lastConstValues) > 0 {
							inheritedConst = true
							evalSpec = &ast.ValueSpec{
								Names:  vs.Names,
								Type:   lastConstType,
								Values: lastConstValues,
							}
						}
					}

					execVar := d.Tok == token.VAR && hasExecutableCallExpr(vs.Values)

					var targets []string
					for _, name := range vs.Names {
						if name.Name == "_" {
							continue
						}
						nodeID := pf.pkg + ":" + name.Name
						g.DeclaredSymbols[pf.pkg][name.Name] = true
						targets = append(targets, nodeID)
						if execVar {
							g.ExecVarNodes[nodeID] = true
						}
						out = append(out, parsedDecl{
							pkg:     pf.pkg,
							relPath: pf.relPath,
							nodeID:  nodeID,
							node:    evalSpec,
							imports: pf.imports,
							dotImps: pf.dotImps,
							hasV1:   pf.hasV1,
							hasV2:   pf.hasV2,
						})
						if inheritedConst {
							for _, prevID := range prevConstTargets {
								g.inheritedConstEdges = append(g.inheritedConstEdges, [2]string{prevID, nodeID})
							}
						}
					}
					if d.Tok == token.CONST && len(targets) > 0 {
						prevConstTargets = targets
					}

					if len(targets) > 0 {
						g.FileDecls[pf.relPath] = append(g.FileDecls[pf.relPath], DeclSpan{
							StartLine: startLine,
							EndLine:   endLine,
							Kind:      DeclKindNormal,
							Targets:   targets,
						})
					} else {
						blankTargets := extractBlankVarRefs(pf.pkg, vs)
						if execVar {
							initID := fmt.Sprintf("%s:varinit#%s:%d", pf.pkg, pf.relPath, startLine)
							g.InitNodes[initID] = true
							blankTargets = append(blankTargets, initID)
							out = append(out, parsedDecl{
								pkg:     pf.pkg,
								relPath: pf.relPath,
								nodeID:  initID,
								node:    vs,
								imports: pf.imports,
								dotImps: pf.dotImps,
								hasV1:   pf.hasV1,
								hasV2:   pf.hasV2,
							})
						}
						// Blank var (e.g. var _ resource.Resource = (*alertResource)(nil) or var _ = register())
						g.FileDecls[pf.relPath] = append(g.FileDecls[pf.relPath], DeclSpan{
							StartLine: startLine,
							EndLine:   endLine,
							Kind:      DeclKindBlankVar,
							Targets:   blankTargets,
						})
					}
				}
			}
		}
	}

	return out
}

func declUsesIota(d *ast.GenDecl) bool {
	found := false
	ast.Inspect(d, func(n ast.Node) bool {
		if found {
			return false
		}
		if id, ok := n.(*ast.Ident); ok && id.Name == "iota" {
			found = true
			return false
		}
		return true
	})
	return found
}

func hasExecutableCallExpr(exprs []ast.Expr) bool {
	found := false
	for _, e := range exprs {
		ast.Inspect(e, func(n ast.Node) bool {
			if found {
				return false
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if !isTypeConversionFun(call.Fun) {
				found = true
				return false
			}
			return true
		})
	}
	return found
}

func isTypeConversionFun(fun ast.Expr) bool {
	switch t := fun.(type) {
	case *ast.ParenExpr:
		switch inner := t.X.(type) {
		case *ast.StarExpr, *ast.ArrayType, *ast.MapType, *ast.ChanType, *ast.StructType, *ast.InterfaceType, *ast.FuncType:
			return true
		default:
			return isTypeConversionFun(inner)
		}
	case *ast.ArrayType, *ast.MapType, *ast.ChanType, *ast.StructType, *ast.InterfaceType, *ast.FuncType:
		return true
	case *ast.Ident:
		switch t.Name {
		case "any", "bool", "byte", "complex64", "complex128", "error",
			"float32", "float64", "int", "int8", "int16", "int32", "int64",
			"rune", "string", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr":
			return true
		}
	}
	return false
}

func extractBlankVarRefs(pkg string, vs *ast.ValueSpec) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(sym string) {
		if sym == "" || sym == "_" || sym == "nil" {
			return
		}
		id := pkg + ":" + sym
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, val := range vs.Values {
		ast.Inspect(val, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				ast.Inspect(sel.X, func(inner ast.Node) bool {
					if id, ok := inner.(*ast.Ident); ok {
						add(id.Name)
					}
					return true
				})
				return false
			}
			if id, ok := n.(*ast.Ident); ok {
				add(id.Name)
			}
			return true
		})
	}
	return out
}

func exprTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return exprTypeName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return exprTypeName(t.X)
	case *ast.IndexListExpr:
		return exprTypeName(t.X)
	default:
		return ""
	}
}

func (g *RepoGraph) extractRegistry(files []*parsedFile) {
	var regFile *parsedFile
	var fallbackFile *parsedFile
	for _, pf := range files {
		switch pf.relPath {
		case registryRelPath:
			regFile = pf
		case providerFallbackRel:
			fallbackFile = pf
		}
	}
	target := regFile
	if target == nil {
		target = fallbackFile
	}
	if target == nil {
		return
	}
	g.RegistryPath = target.relPath

	for _, decl := range target.file.Decls {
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

		ms := RegistryMethodSpan{
			StartLine:  target.fset.Position(fn.Pos()).Line,
			EndLine:    target.fset.Position(fn.End()).Line,
			MethodName: fn.Name.Name,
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
			ms.HasSliceLit = true
			ms.SliceStart = target.fset.Position(lit.Lbrace).Line
			ms.SliceEnd = target.fset.Position(lit.Rbrace).Line
			for _, elt := range lit.Elts {
				ident, ok := elt.(*ast.Ident)
				if !ok {
					continue
				}
				ms.Elements = append(ms.Elements, RegistryElemSpan{
					StartLine: target.fset.Position(elt.Pos()).Line,
					EndLine:   target.fset.Position(elt.End()).Line,
					CtorName:  ident.Name,
				})
				entity, valid := parseConstructorEntity(ident.Name, isResource)
				if !valid {
					continue
				}
				prefix := "TestAcc" + entity
				if !isResource {
					prefix += "DataSource"
				}
				ctorNodeID := "provider:" + ident.Name
				info := EntityInfo{
					CtorName:   ident.Name,
					CtorNodeID: ctorNodeID,
					Prefix:     prefix,
					Snake:      pascalToSnake(entity),
					IsResource: isResource,
				}
				g.Entities[ctorNodeID] = info
				g.EntityByPrefix[prefix] = info
			}
			return false
		})

		g.RegistrySpans = append(g.RegistrySpans, ms)
	}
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

func (g *RepoGraph) indexTestsAndOnboardingClouds(files []*parsedFile) {
	// First pass: collect all TestAcc* functions and track which clouds each onboarding test file covers.
	fileClouds := make(map[string]map[string]bool)
	for _, pf := range files {
		if !strings.HasSuffix(pf.relPath, "_test.go") || (pf.pkg != "provider_test" && pf.pkg != "provider") {
			continue
		}
		for _, decl := range pf.file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name == nil {
				continue
			}
			name := fn.Name.Name
			if !strings.HasPrefix(name, "TestAcc") {
				continue
			}
			nodeID := pf.pkg + ":" + name

			if m := onboardingTestRe.FindStringSubmatch(name); m != nil {
				cloud := strings.ToLower(m[1])
				g.TestNodeToOnboardingCloud[nodeID] = cloud
				if fileClouds[pf.relPath] == nil {
					fileClouds[pf.relPath] = make(map[string]bool)
				}
				fileClouds[pf.relPath][cloud] = true
				continue
			}

			prefix, _, _ := strings.Cut(name, "_")
			g.TestNodeToMainPrefix[nodeID] = prefix
			g.MainTestsByPrefix[prefix] = append(g.MainTestsByPrefix[prefix], name)
			g.TotalMainTests++
		}
	}

	for prefix, list := range g.MainTestsByPrefix {
		slices.Sort(list)
		g.MainTestsByPrefix[prefix] = list
	}

	// Second pass: map onboarding entities to clouds via filename, HCL blocks in onboarding test files,
	// and snake_case naming fallback for entities with zero main tests.
	for _, pf := range files {
		clouds := fileClouds[pf.relPath]
		if len(clouds) == 0 {
			continue
		}
		base := filepath.Base(pf.relPath)
		srcStr := string(pf.src)
		g.OnboardingTestFiles[pf.relPath] = onboardingTestFile{
			src:    srcStr,
			clouds: clouds,
		}

		for ctorNodeID, info := range g.Entities {
			if matchesOnboardingTestFile(base, srcStr, info.Snake, info.IsResource) {
				if g.OnboardingCloudsByEntity[ctorNodeID] == nil {
					g.OnboardingCloudsByEntity[ctorNodeID] = make(map[string]bool)
				}
				for c := range clouds {
					g.OnboardingCloudsByEntity[ctorNodeID][c] = true
				}
			}
		}
	}

	for ctorNodeID, info := range g.Entities {
		if len(g.MainTestsByPrefix[info.Prefix]) > 0 {
			continue
		}
		if m := onboardingSnakeRe.FindStringSubmatch(info.Snake); m != nil {
			cloud := m[1]
			if g.OnboardingCloudsByEntity[ctorNodeID] == nil {
				g.OnboardingCloudsByEntity[ctorNodeID] = make(map[string]bool)
			}
			g.OnboardingCloudsByEntity[ctorNodeID][cloud] = true
		}
	}
}

// indexSerialTests records the main TestAcc* functions that reference resource.Test
// (terraform-plugin-testing's sequential runner). A reference anywhere else, such as a
// helper that wraps resource.Test, is an error: the test that calls the helper would run
// in the parallel CI job although it must not overlap other runs.
func (g *RepoGraph) indexSerialTests(files []*parsedFile) error {
	var outside []string
	for _, pf := range files {
		if !strings.HasSuffix(pf.relPath, "_test.go") || (pf.pkg != "provider_test" && pf.pkg != "provider") {
			continue
		}
		alias := ""
		for _, imp := range pf.file.Imports {
			if strings.Trim(imp.Path.Value, `"`) != tfResourceTestPath {
				continue
			}
			alias = "resource"
			if imp.Name != nil {
				alias = imp.Name.Name
			}
		}
		if alias == "" || alias == "_" || alias == "." {
			continue
		}
		for _, decl := range pf.file.Decls {
			refs := resourceTestRefs(decl, alias)
			if len(refs) == 0 {
				continue
			}
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "TestAcc") {
				if _, isMain := g.TestNodeToMainPrefix[pf.pkg+":"+fn.Name.Name]; isMain {
					g.SerialMainTests[fn.Name.Name] = true
				}
				continue
			}
			for _, pos := range refs {
				outside = append(outside, fmt.Sprintf("%s:%d", pf.relPath, pf.fset.Position(pos).Line))
			}
		}
	}
	if len(outside) > 0 {
		slices.Sort(outside)
		return fmt.Errorf("resource.Test referenced outside a TestAcc function (%s): call it directly in the test so the selector can route the test to the serial job", strings.Join(outside, ", "))
	}
	return nil
}

// resourceTestRefs returns the positions of every alias.Test selector in node.
func resourceTestRefs(node ast.Node, alias string) []token.Pos {
	var refs []token.Pos
	ast.Inspect(node, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Test" {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == alias {
			refs = append(refs, sel.Pos())
		}
		return true
	})
	return refs
}

func matchesOnboardingTestFile(base, srcStr, snake string, isResource bool) bool {
	if isResource {
		return (strings.HasPrefix(base, snake+"_") && base != snake+"_data_source_test.go") ||
			strings.Contains(srcStr, `resource "doit_`+snake+`"`)
	}
	return strings.HasPrefix(base, snake+"_data_source") ||
		strings.Contains(srcStr, `data "doit_`+snake+`"`)
}

func (g *RepoGraph) onboardingCloudsForEntity(snake string, isResource bool) []string {
	cloudSet := make(map[string]bool)
	for relPath, tf := range g.OnboardingTestFiles {
		if matchesOnboardingTestFile(filepath.Base(relPath), tf.src, snake, isResource) {
			for c := range tf.clouds {
				cloudSet[c] = true
			}
		}
	}
	out := make([]string, 0, len(cloudSet))
	for c := range cloudSet {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}

func (g *RepoGraph) addEdge(dep, dependent string) {
	if dep == "" || dependent == "" || dep == dependent {
		return
	}
	if g.RevEdges[dep] == nil {
		g.RevEdges[dep] = make(map[string]bool)
	}
	g.RevEdges[dep][dependent] = true
}

func (g *RepoGraph) buildEdges(files []*parsedFile, decls []parsedDecl, knownStructs map[string]map[string]bool, structClientFields map[string]map[string]map[string]string) {
	// 1. Client interface implementation edges and method-to-receiver edges.
	for _, mPkg := range []string{"models", "models/v2"} {
		for m := range g.ClientMethods[mPkg] {
			if g.DeclaredSymbols[mPkg]["Client."+m] && g.DeclaredSymbols[mPkg]["ClientInterface."+m] {
				g.addEdge(mPkg+":Client."+m, mPkg+":ClientInterface."+m)
			}
			if g.DeclaredSymbols[mPkg]["ClientWithResponses."+m] && g.DeclaredSymbols[mPkg]["ClientWithResponsesInterface."+m] {
				g.addEdge(mPkg+":ClientWithResponses."+m, mPkg+":ClientWithResponsesInterface."+m)
			}
		}
	}

	for pkg, syms := range g.DeclaredSymbols {
		isModels := pkg == "models" || pkg == "models/v2"
		for sym := range syms {
			recv, meth, hasDot := strings.Cut(sym, ".")
			if !hasDot {
				continue
			}
			if isModels && (recv == "Client" || recv == "ClientWithResponses" || recv == "ClientInterface" || recv == "ClientWithResponsesInterface") {
				continue
			}
			if pkg == "provider" && recv == "doitProvider" && (meth == "Resources" || meth == "DataSources") {
				continue
			}
			if syms[recv] {
				g.addEdge(pkg+":"+sym, pkg+":"+recv)
			}
		}
	}

	// 2. Declaration AST reference edges.
	for _, d := range decls {
		// Dot-imported internal subpackages affect all declarations in the file.
		for _, impPath := range d.dotImps {
			if targetPrefix := g.importTargetPrefix(impPath); targetPrefix != "" && strings.HasPrefix(targetPrefix, "pkg:") {
				g.addEdge(targetPrefix, d.nodeID)
			}
		}

		// Blank-var assertions link targets directly.
		g.extractDeclRefs(d, knownStructs[d.pkg], structClientFields)
	}

	// 2b. Inherited constant expression dependencies (preceding constant -> inheriting constant).
	for _, edge := range g.inheritedConstEdges {
		g.addEdge(edge[0], edge[1])
	}

	// 2c. Named package vars with executable initializers that have no callers act as init roots.
	for nodeID := range g.ExecVarNodes {
		if len(g.RevEdges[nodeID]) == 0 {
			g.InitNodes[nodeID] = true
		}
	}

	// 3. Blank var spans in files (e.g. var _ iface = (*alertResource)(nil)) and blank imports.
	for _, pf := range files {
		for _, span := range g.FileDecls[pf.relPath] {
			if span.Kind == DeclKindBlankVar {
				for _, target := range span.Targets {
					// Modifying or removing an interface check doesn't need reverse edges from target,
					// only forward seeding when the blank var line itself is modified (handled in select.go).
					_ = target
				}
			}
		}
	}
}

func (g *RepoGraph) extractDeclRefs(d parsedDecl, pkgStructs map[string]bool, structClientFields map[string]map[string]map[string]string) {
	isModelsPkg := d.pkg == "models" || d.pkg == "models/v2"

	// Skip the FuncDecl receiver / name itself and TypeSpec name itself? Even if visited,
	// addEdge ignores self-loops (dep == dependent). However, we MUST NOT visit SelectorExpr.Sel
	// as an unqualified symbol, and MUST NOT visit CompositeLit struct field keys as symbols.
	var walk func(n ast.Node)
	walk = func(n ast.Node) {
		if n == nil {
			return
		}
		switch node := n.(type) {
		case *ast.SelectorExpr:
			if xIdent, ok := node.X.(*ast.Ident); ok {
				if impPath, isPkgAlias := d.imports[xIdent.Name]; isPkgAlias {
					if prefix := g.importTargetPrefix(impPath); prefix != "" {
						if strings.HasPrefix(prefix, "pkg:") {
							g.addEdge(prefix, d.nodeID)
						} else {
							g.addEdge(prefix+node.Sel.Name, d.nodeID)
						}
					}
					return
				}
			}
			// Walk X normally (e.g. r.client), and match Sel against known Client* methods.
			walk(node.X)
			g.linkClientMethodCall(d, node.X, node.Sel.Name, isModelsPkg, structClientFields)
			return

		case *ast.CompositeLit:
			if node.Type != nil {
				walk(node.Type)
			}
			isKnownStruct := isKnownStructLit(node.Type, pkgStructs)
			for _, elt := range node.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok && isKnownStruct {
					walk(kv.Value)
					continue
				}
				walk(elt)
			}
			return

		case *ast.Field:
			if node.Type != nil {
				walk(node.Type)
			}
			return

		case *ast.Ident:
			if g.DeclaredSymbols[d.pkg][node.Name] {
				g.addEdge(d.pkg+":"+node.Name, d.nodeID)
			}
			return
		}

		ast.Inspect(n, func(child ast.Node) bool {
			if child == nil || child == n {
				return true
			}
			switch child.(type) {
			case *ast.SelectorExpr, *ast.CompositeLit, *ast.Field, *ast.Ident:
				walk(child)
				return false
			default:
				return true
			}
		})
	}

	walk(d.node)
}

func isKnownStructLit(typeExpr ast.Expr, pkgStructs map[string]bool) bool {
	switch t := typeExpr.(type) {
	case *ast.StructType:
		return true
	case *ast.SelectorExpr:
		// External qualified composite literals like models.Foo{...} or resource_x.Model{...}
		return true
	case *ast.Ident:
		return pkgStructs[t.Name]
	case *ast.IndexExpr:
		return isKnownStructLit(t.X, pkgStructs)
	case *ast.IndexListExpr:
		return isKnownStructLit(t.X, pkgStructs)
	default:
		return false
	}
}

func (g *RepoGraph) importTargetPrefix(impPath string) string {
	switch impPath {
	case modelsV1ImportPath:
		return "models:"
	case modelsV2ImportPath:
		return "models/v2:"
	case providerImportPath:
		return "provider:"
	}
	if rest, ok := strings.CutPrefix(impPath, providerImportPath+"/"); ok {
		if strings.HasPrefix(rest, "resource_") || strings.HasPrefix(rest, "datasource_") {
			return "pkg:" + rest
		}
	}
	return ""
}

func defaultImportName(impPath string) string {
	// internal/provider/models/v2 declares "package modelsv2", not "v2".
	if impPath == modelsV2ImportPath {
		return "modelsv2"
	}
	if _, after, ok := strings.CutLast(impPath, "/"); ok {
		return after
	}
	return impPath
}

func resolveClientTypeExpr(expr ast.Expr, imports map[string]string) string {
	for {
		star, ok := expr.(*ast.StarExpr)
		if !ok {
			break
		}
		expr = star.X
	}
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	xIdent, ok := sel.X.(*ast.Ident)
	if !ok {
		return ""
	}
	switch sel.Sel.Name {
	case "Client", "ClientInterface", "ClientWithResponses", "ClientWithResponsesInterface":
	default:
		return ""
	}
	switch imports[xIdent.Name] {
	case modelsV1ImportPath:
		return "models"
	case modelsV2ImportPath:
		return "models/v2"
	default:
		return ""
	}
}

func resolveClientReceiverPkg(d parsedDecl, recvExpr ast.Expr, pkgClientFields map[string]map[string]string) string {
	switch r := recvExpr.(type) {
	case *ast.SelectorExpr:
		id, ok := r.X.(*ast.Ident)
		if !ok {
			return ""
		}
		if d.recvName != "" && d.recvIdent != "" && id.Name == d.recvIdent {
			return pkgClientFields[d.recvName][r.Sel.Name]
		}
	case *ast.Ident:
		if d.recvName != "" && d.recvIdent != "" && r.Name == d.recvIdent {
			return pkgClientFields[d.recvName][""]
		}
		if fd, ok := d.node.(*ast.FuncDecl); ok && fd.Type != nil && fd.Type.Params != nil {
			for _, param := range fd.Type.Params.List {
				for _, name := range param.Names {
					if name.Name == r.Name {
						return resolveClientTypeExpr(param.Type, d.imports)
					}
				}
			}
		}
	}
	return ""
}

func (g *RepoGraph) linkClientMethodCall(d parsedDecl, recvExpr ast.Expr, methodName string, isModelsPkg bool, structClientFields map[string]map[string]map[string]string) {
	var candidates []string
	if isModelsPkg {
		candidates = []string{d.pkg}
	} else if mPkg := resolveClientReceiverPkg(d, recvExpr, structClientFields[d.pkg]); mPkg != "" {
		candidates = []string{mPkg}
	} else {
		// Receiver API version cannot be proven unambiguously; conservatively link both.
		candidates = []string{"models", "models/v2"}
	}

	for _, mPkg := range candidates {
		if !g.ClientMethods[mPkg][methodName] {
			continue
		}
		for _, iface := range []string{"Client", "ClientInterface", "ClientWithResponses", "ClientWithResponsesInterface"} {
			sym := iface + "." + methodName
			if g.DeclaredSymbols[mPkg][sym] {
				g.addEdge(mPkg+":"+sym, d.nodeID)
			}
		}
	}
}

func (g *RepoGraph) findModelsV2Entities(v2Files map[string]bool) []string {
	var seedNodes []string
	for rel := range v2Files {
		for _, span := range g.FileDecls[rel] {
			seedNodes = append(seedNodes, span.Targets...)
		}
	}
	if len(seedNodes) == 0 {
		return nil
	}
	reached := g.bfsReach(seedNodes)
	var out []string
	for ctorID := range g.Entities {
		if _, ok := reached[ctorID]; ok {
			out = append(out, ctorID)
		}
	}
	slices.Sort(out)
	return out
}

type bfsParent struct {
	prev string
}

func (g *RepoGraph) bfsReach(seeds []string) map[string]bfsParent {
	visited := make(map[string]bfsParent, len(seeds))
	queue := make([]string, 0, len(seeds))
	for _, s := range seeds {
		if s == "" {
			continue
		}
		if _, seen := visited[s]; seen {
			continue
		}
		visited[s] = bfsParent{prev: ""}
		queue = append(queue, s)
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		deps := g.RevEdges[cur]
		if len(deps) == 0 {
			continue
		}
		// Sort neighbors for deterministic shortest trace paths.
		neighbors := make([]string, 0, len(deps))
		for n := range deps {
			neighbors = append(neighbors, n)
		}
		slices.Sort(neighbors)
		for _, next := range neighbors {
			if _, seen := visited[next]; seen {
				continue
			}
			visited[next] = bfsParent{prev: cur}
			queue = append(queue, next)
		}
	}
	return visited
}

func tracePath(visited map[string]bfsParent, target string) []string {
	var rev []string
	cur := target
	for cur != "" {
		rev = append(rev, cur)
		p, ok := visited[cur]
		if !ok {
			break
		}
		cur = p.prev
	}
	slices.Reverse(rev)
	return rev
}
