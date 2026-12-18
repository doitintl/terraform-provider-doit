// Package skillcheck validates repository-local agent documentation offline.
package skillcheck

import (
	"bytes"
	"io/fs"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"gopkg.in/yaml.v3"
)

const skills = ".agents/skills"

func TestSkills(t *testing.T) {
	checkSkills(os.DirFS("../.."), t.Errorf)
}

type reportFunc func(string, ...any)

var indexRow = regexp.MustCompile("^\\|\\s*`([^`]+)`\\s*\\|")

func checkSkills(repo fs.FS, report reportFunc) {
	readme := skills + "/README.md"
	data, err := fs.ReadFile(repo, readme)
	if err != nil {
		report("%v", err)
		return
	}
	index := map[string]int{}
	for i, line := range strings.Split(string(data), "\n") {
		if m := indexRow.FindStringSubmatch(line); m != nil {
			if index[m[1]] != 0 {
				report("%s:%d: duplicate skill %q", readme, i+1, m[1])
			}
			index[m[1]] = i + 1
		}
	}
	err = fs.WalkDir(repo, skills, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path.Dir(file) == skills {
				if index[entry.Name()] == 0 {
					report("%s: missing skill %q", readme, entry.Name())
				}
				delete(index, entry.Name())
				checkName(repo, file, report)
			}
			return nil
		}
		if path.Ext(file) == ".md" {
			src, err := fs.ReadFile(repo, file)
			if err != nil {
				return err
			}
			checkReferences(repo, file, src, report)
		}
		return nil
	})
	if err != nil {
		report("%v", err)
	}
	for name, line := range index {
		report("%s:%d: unknown skill %q", readme, line, name)
	}
}

func checkName(repo fs.FS, dir string, report reportFunc) {
	file := dir + "/SKILL.md"
	data, err := fs.ReadFile(repo, file)
	if err != nil {
		report("%v", err)
		return
	}
	s := strings.ReplaceAll(string(data), "\r\n", "\n")
	body, start := strings.CutPrefix(s, "---\n")
	header, _, end := strings.Cut(body, "\n---\n")
	var meta struct{ Name string }
	if !start || !end {
		report("%s:1: missing YAML frontmatter", file)
	} else if err := yaml.Unmarshal([]byte(header), &meta); err != nil {
		report("%s:1: %v", file, err)
	} else if meta.Name != path.Base(dir) {
		report("%s:2: name %q must match %q", file, meta.Name, path.Base(dir))
	}
}

// Markdown links are always document-relative. In prose and examples, check
// concrete file names and repository directories, including glob patterns.
var fileRef = regexp.MustCompile(`(?:[\w.$*/<>{}-]+\.(?:go|md|ya?ml|json|sh|tf|toml|mod|sum|nix|lock|tfrc|txt|xml|log|py|ts|js|html|csv|tmpl)|\.envrc(?:\.\w+)?|\.gitignore|GNUmakefile)\b`)
var repoPath = regexp.MustCompile(`^(?:\./)?(?:\.agents|\.claude|\.github|internal|tools|scripts|OpenAPI|templates|examples|docs)/[\w./*-]*$`)

func checkReferences(repo fs.FS, file string, src []byte, report reportFunc) {
	doc := goldmark.DefaultParser().Parse(text.NewReader(src))
	lineAt := func(offset int) int { return 1 + bytes.Count(src[:offset], []byte("\n")) }
	scan := func(segment text.Segment) {
		s := string(segment.Value(src))
		refs := fileRef.FindAllString(s, -1)
		// Directory arguments also occur in shell commands such as
		// "go test ./tools/skillcheck/..." and "cd tools/linters".
		for word := range strings.FieldsSeq(s) {
			word = strings.Trim(word, "\"'(),")
			if repoPath.MatchString(word) && !fileRef.MatchString(word) {
				refs = append(refs, strings.TrimSuffix(word, "..."))
			}
		}
		for _, ref := range refs {
			if !exampleOnly(ref) && !exists(repo, file, ref) {
				report("%s:%d: missing repository path %q", file, lineAt(segment.Start), ref)
			}
		}
	}
	err := ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Link, *ast.Image:
			var dest string
			if link, ok := v.(*ast.Link); ok {
				dest = string(link.Destination)
			} else {
				dest = string(v.(*ast.Image).Destination)
			}
			u, err := url.Parse(dest)
			if err == nil && !u.IsAbs() && u.Host == "" && u.Path != "" {
				_, err = fs.Stat(repo, path.Join(path.Dir(file), u.Path))
			}
			if err != nil {
				block := n.Parent()
				for block.Type() == ast.TypeInline {
					block = block.Parent()
				}
				line := 1
				if block.Lines().Len() > 0 {
					line = lineAt(block.Lines().At(0).Start)
				}
				report("%s:%d: broken link %q: %v", file, line, dest, err)
			}
			return ast.WalkSkipChildren, nil
		case *ast.Text:
			scan(v.Segment)
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			for i := 0; i < n.Lines().Len(); i++ {
				scan(n.Lines().At(i))
			}
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		report("%s: %v", file, err)
	}
}

func exampleOnly(ref string) bool {
	// Templates, suffixes, module paths and scratch files.
	if strings.ContainsAny(ref, "<>$") || strings.HasPrefix(ref, "/") ||
		strings.HasPrefix(ref, "github.com/") || strings.HasPrefix(ref, "raw.githubusercontent.com/") {
		return true
	}
	switch ref {
	case "_test.go", "_internal_test.go", "_gen.go", "_resource.go", "_data_source.go":
		return true
	case "*_validators.go": // explicitly forbidden spelling
		return true
	case ".envrc.local", ".envrc.onboarding", "test-results.xml": // ignored
		return true
	case "external-api-v2.yaml", "external-api-v2-full.yaml", "ruleset-v1.yaml": // release assets
		return true
	}
	return false
}

func exists(repo fs.FS, file, ref string) bool {
	dirs := []string{".", "internal/provider", path.Dir(file)}
	if strings.HasPrefix(ref, "../") {
		dirs = []string{path.Dir(file)}
	} else if !strings.Contains(ref, "/") {
		dirs = append(dirs, ".github/workflows", "tools/linters", "OpenAPI/1_tfplugingen-openapi", "OpenAPI/2_tfplugingen-framework", "internal/provider/models")
	}
	for _, dir := range dirs {
		name := path.Join(dir, ref)
		if strings.Contains(name, "*") {
			if matches, err := fs.Glob(repo, name); err == nil && len(matches) > 0 {
				return true
			}
		} else if info, err := fs.Stat(repo, name); err == nil && (!strings.HasSuffix(ref, "/") || info.IsDir()) {
			return true
		}
	}
	return false
}
