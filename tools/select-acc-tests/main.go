// select-acc-tests maps a git diff to the affected Terraform provider
// acceptance test prefixes using declaration-level Go AST analysis.
//
// Usage:
//
//	go run ./tools/select-acc-tests -base origin/main -format github-output
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	repoDir := flag.String("repo", ".", "Path to repository root")
	base := flag.String("base", "origin/main", "Base git ref or SHA")
	head := flag.String("head", "", "Head git ref or SHA (empty diffs merge-base against working tree + untracked files)")
	twoDot := flag.Bool("two-dot", false, "Use two-dot diff (<base>..<head>) instead of three-dot (<base>...<head>)")
	diffFile := flag.String("diff-file", "", "Optional path to a precomputed unified diff (-U0) instead of running git")
	threshold := flag.Float64("threshold", 0.50, "Escalate to full suite when affected test ratio exceeds this fraction")
	format := flag.String("format", "text", "Output format: text | json | github-output")
	summaryFile := flag.String("summary-file", "", "Optional file path (e.g. $GITHUB_STEP_SUMMARY or /dev/stderr) to append Markdown rationale")
	flag.Parse()

	absRepo, err := filepath.Abs(*repoDir)
	if err != nil {
		log.Fatalf("resolving repo path: %v", err)
	}

	graph, err := buildRepoGraph(absRepo)
	if err != nil {
		log.Fatalf("building repo graph: %v", err)
	}

	var res *SelectionResult
	var diffs []FileDiff
	var diffErr error

	if *diffFile != "" {
		// #nosec G304 -- user-specified diff file path from CLI flag.
		raw, readErr := os.ReadFile(*diffFile)
		if readErr != nil {
			diffErr = readErr
		} else {
			diffs, diffErr = parseUnifiedDiff(string(raw))
		}
	} else {
		diffs, diffErr = loadGitDiff(absRepo, *base, *head, *twoDot)
	}

	if diffErr != nil {
		res = &SelectionResult{
			Mode:             ModeFull,
			Regex:            "^TestAcc",
			Count:            graph.TotalMainTests,
			Total:            graph.TotalMainTests,
			AffectedPrefixes: []string{},
			OnboardingClouds: []string{},
			FullReasons:      []string{fmt.Sprintf("diff parsing/loading failed: %v", diffErr)},
		}
	} else {
		res = selectAcceptanceTests(graph, diffs, SelectOptions{Threshold: *threshold})
	}

	if *summaryFile != "" {
		if err := appendSummary(*summaryFile, formatMarkdownSummary(res)); err != nil {
			log.Fatalf("writing summary to %s: %v", *summaryFile, err)
		}
	}

	if err := writeOutput(os.Stdout, *format, res); err != nil {
		log.Fatalf("writing output: %v", err)
	}
}

func appendSummary(path, content string) error {
	// #nosec G304 -- summary path is provided by CLI flag (e.g. $GITHUB_STEP_SUMMARY or /dev/stderr).
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(content); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func writeOutput(w *os.File, format string, res *SelectionResult) error {
	cloudsJSON, err := json.Marshal(res.OnboardingClouds)
	if err != nil {
		return err
	}

	switch format {
	case "github-output":
		_, err = fmt.Fprintf(w, "mode=%s\nregex=%s\ncount=%d\ntotal=%d\nonboarding_clouds=%s\n",
			res.Mode, res.Regex, res.Count, res.Total, string(cloudsJSON))
		return err
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(res)
	case "text":
		_, err = fmt.Fprintf(w, "mode=%s count=%d/%d regex=%q onboarding_clouds=%s\n",
			res.Mode, res.Count, res.Total, res.Regex, string(cloudsJSON))
		if err != nil {
			return err
		}
		if len(res.FullReasons) > 0 {
			_, err = fmt.Fprintf(w, "full_reasons=%s\n", strings.Join(res.FullReasons, "; "))
			return err
		}
		return nil
	default:
		return fmt.Errorf("unknown output format %q (expected text, json, or github-output)", format)
	}
}
