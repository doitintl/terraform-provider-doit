package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

// DiffStatus represents the change kind of a file in a git diff.
type DiffStatus int

const (
	// StatusModified indicates an existing file was modified.
	StatusModified DiffStatus = iota
	// StatusAdded indicates a new file was added.
	StatusAdded
	// StatusDeleted indicates an existing file was deleted.
	StatusDeleted
)

// DiffHunk represents a single unified diff hunk with zero-context line ranges.
type DiffHunk struct {
	OldStart     int
	OldCount     int
	NewStart     int
	NewCount     int
	AddedLines   []string
	RemovedLines []string
}

// FileDiff holds the parsed diff metadata and hunks for a single file.
type FileDiff struct {
	Path     string
	Status   DiffStatus
	IsBinary bool
	Hunks    []DiffHunk
}

func validateHeadMatchesWorktree(repoDir, head string) error {
	headSHA, err := runGit(repoDir, "rev-parse", "--verify", head+"^{commit}")
	if err != nil {
		return fmt.Errorf("resolving -head %q: %w", head, err)
	}
	curSHA, err := runGit(repoDir, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return fmt.Errorf("resolving checked-out HEAD: %w", err)
	}
	if strings.TrimSpace(headSHA) != strings.TrimSpace(curSHA) {
		return fmt.Errorf("-head %q (%s) does not match checked-out HEAD (%s)", head, strings.TrimSpace(headSHA), strings.TrimSpace(curSHA))
	}
	dirty, err := runGit(repoDir, "-c", "core.quotepath=false", "status", "--porcelain", "--",
		"internal/", "go.mod", "go.sum", "GNUmakefile", ".github/workflows/", "main.go")
	if err != nil {
		return fmt.Errorf("checking working tree status: %w", err)
	}
	if strings.TrimSpace(dirty) != "" {
		return fmt.Errorf("working tree has uncommitted changes while -head %q is set", head)
	}
	return nil
}

func loadGitDiff(repoDir, base, head string, twoDot bool) ([]FileDiff, error) {
	// Generated clients contain many identical lines. The default diff can
	// align an inserted operation with unrelated methods and make every
	// onboarding cloud appear to have changed. Prefer distinctive anchors.
	var diffArgs []string
	if head != "" {
		sep := "..."
		if twoDot {
			sep = ".."
		}
		diffArgs = []string{
			"-C", repoDir, "-c", "core.quotepath=false",
			"diff", "--histogram", "-U0", "--no-renames", "--no-color", "--no-ext-diff", "--src-prefix=a/", "--dst-prefix=b/",
			base + sep + head,
		}
	} else {
		mergeBaseOut, err := runGit(repoDir, "merge-base", base, "HEAD")
		if err != nil {
			return nil, fmt.Errorf("computing merge-base between %q and HEAD: %w", base, err)
		}
		mergeBase := strings.TrimSpace(mergeBaseOut)
		if mergeBase == "" {
			return nil, fmt.Errorf("empty merge-base between %q and HEAD", base)
		}
		diffArgs = []string{
			"-C", repoDir, "-c", "core.quotepath=false",
			"diff", "--histogram", "-U0", "--no-renames", "--no-color", "--no-ext-diff", "--src-prefix=a/", "--dst-prefix=b/",
			mergeBase,
		}
	}

	rawDiff, err := runGitRaw(diffArgs...)
	if err != nil {
		return nil, fmt.Errorf("running git diff: %w", err)
	}

	diffs, err := parseUnifiedDiff(rawDiff)
	if err != nil {
		return nil, err
	}

	if head == "" {
		untrackedOut, err := runGit(repoDir, "-c", "core.quotepath=false", "ls-files", "--others", "--exclude-standard")
		if err != nil {
			return nil, fmt.Errorf("listing untracked files: %w", err)
		}
		seen := make(map[string]bool, len(diffs))
		for _, d := range diffs {
			seen[d.Path] = true
		}
		for line := range strings.SplitSeq(untrackedOut, "\n") {
			p := strings.TrimSpace(line)
			if p == "" || seen[p] {
				continue
			}
			diffs = append(diffs, FileDiff{
				Path:   p,
				Status: StatusAdded,
			})
			seen[p] = true
		}
	}

	return diffs, nil
}

func runGit(repoDir string, args ...string) (string, error) {
	fullArgs := append([]string{"-C", repoDir}, args...)
	return runGitRaw(fullArgs...)
}

func runGitRaw(args ...string) (string, error) {
	// #nosec G204 -- invoking git with controlled CLI/workflow arguments.
	cmd := exec.Command("git", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg != "" {
			return "", fmt.Errorf("%w: %s", err, errMsg)
		}
		return "", err
	}
	return stdout.String(), nil
}

func parseUnifiedDiff(raw string) ([]FileDiff, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	if strings.TrimSpace(normalized) == "" {
		return nil, nil
	}
	normalized = strings.TrimSuffix(normalized, "\n")

	var diffs []FileDiff
	var cur *FileDiff
	var curHunk *DiffHunk
	var remOld, remNew int
	var oldHeaderPath, newHeaderPath string

	flushHunk := func() error {
		if cur != nil && curHunk != nil {
			if remOld != 0 || remNew != 0 {
				return fmt.Errorf("incomplete hunk in %s: remaining old=%d new=%d", cur.Path, remOld, remNew)
			}
			cur.Hunks = append(cur.Hunks, *curHunk)
			curHunk = nil
		}
		remOld = 0
		remNew = 0
		return nil
	}
	flushFile := func() error {
		if err := flushHunk(); err != nil {
			return err
		}
		if cur != nil {
			if cur.Path == "" {
				switch {
				case newHeaderPath != "" && newHeaderPath != "/dev/null":
					cur.Path = newHeaderPath
				case oldHeaderPath != "" && oldHeaderPath != "/dev/null":
					cur.Path = oldHeaderPath
				}
			}
			if cur.Path == "" {
				return fmt.Errorf("diff entry missing file path")
			}
			diffs = append(diffs, *cur)
			cur = nil
		}
		oldHeaderPath = ""
		newHeaderPath = ""
		return nil
	}

	for line := range strings.SplitSeq(normalized, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			if err := flushFile(); err != nil {
				return nil, err
			}
			cur = &FileDiff{Status: StatusModified}
			if p := parseDiffGitFallbackPath(line); p != "" {
				cur.Path = p
			}
			continue
		}

		if curHunk != nil {
			if remOld > 0 || remNew > 0 {
				switch {
				case strings.HasPrefix(line, "+"):
					remNew--
					if remNew < 0 {
						return nil, fmt.Errorf("hunk in %s has extra added line", cur.Path)
					}
					curHunk.AddedLines = append(curHunk.AddedLines, line[1:])
				case strings.HasPrefix(line, "-"):
					remOld--
					if remOld < 0 {
						return nil, fmt.Errorf("hunk in %s has extra removed line", cur.Path)
					}
					curHunk.RemovedLines = append(curHunk.RemovedLines, line[1:])
				case line == `\ No newline at end of file`:
					// Ignore git's no-trailing-newline marker.
				case strings.HasPrefix(line, " "):
					remOld--
					remNew--
					if remOld < 0 || remNew < 0 {
						return nil, fmt.Errorf("hunk in %s has extra context line", cur.Path)
					}
				default:
					return nil, flushHunk()
				}
				continue
			}

			// Hunk line counts reached 0: accept trailing no-newline marker, blank separator, or transition to next hunk/file.
			if line == `\ No newline at end of file` {
				continue
			}
			if !strings.HasPrefix(line, "--- ") && (strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-") || strings.HasPrefix(line, " ")) {
				return nil, fmt.Errorf("hunk in %s has extra body line", cur.Path)
			}
			if err := flushHunk(); err != nil {
				return nil, err
			}
			if line == "" {
				continue
			}
		}

		// Support plain unified diffs (--- / +++) lacking "diff --git" headers.
		if cur == nil || (len(cur.Hunks) > 0 && strings.HasPrefix(line, "--- ")) {
			if strings.HasPrefix(line, "--- ") {
				if err := flushFile(); err != nil {
					return nil, err
				}
				cur = &FileDiff{Status: StatusModified}
			} else {
				continue
			}
		}

		switch {
		case strings.HasPrefix(line, "new file mode "):
			cur.Status = StatusAdded
		case strings.HasPrefix(line, "deleted file mode "):
			cur.Status = StatusDeleted
		case strings.HasPrefix(line, "Binary files ") && strings.HasSuffix(line, " differ"):
			cur.IsBinary = true
		case line == "GIT binary patch":
			cur.IsBinary = true
		case strings.HasPrefix(line, "--- "):
			oldHeaderPath = parsePatchFilePath(strings.TrimPrefix(line, "--- "), "a/")
			if oldHeaderPath == "/dev/null" {
				cur.Status = StatusAdded
			} else if oldHeaderPath != "" {
				cur.Path = oldHeaderPath
			}
		case strings.HasPrefix(line, "+++ "):
			newHeaderPath = parsePatchFilePath(strings.TrimPrefix(line, "+++ "), "b/")
			if newHeaderPath == "/dev/null" {
				cur.Status = StatusDeleted
			} else if newHeaderPath != "" {
				cur.Path = newHeaderPath
			}
		case strings.HasPrefix(line, "@@ "):
			h, err := parseHunkHeader(line)
			if err != nil {
				return nil, err
			}
			curHunk = &h
			remOld, remNew = h.OldCount, h.NewCount
		}
	}
	if err := flushFile(); err != nil {
		return nil, err
	}
	if len(diffs) == 0 {
		return nil, fmt.Errorf("unrecognized non-empty diff input")
	}

	// Ensure deterministic file ordering.
	slices.SortFunc(diffs, func(a, b FileDiff) int {
		return strings.Compare(a.Path, b.Path)
	})
	return diffs, nil
}

func parseDiffGitFallbackPath(line string) string {
	rest := strings.TrimPrefix(line, "diff --git ")
	fields := strings.Fields(rest)
	if len(fields) == 2 {
		p := unquoteGitPath(fields[1])
		return strings.TrimPrefix(p, "b/")
	}
	return ""
}

func parsePatchFilePath(raw, prefix string) string {
	if beforeTab, _, hasTab := strings.Cut(raw, "\t"); hasTab {
		raw = beforeTab
	}
	raw = strings.TrimSpace(raw)
	if raw == "/dev/null" {
		return "/dev/null"
	}
	raw = unquoteGitPath(raw)
	return strings.TrimPrefix(raw, prefix)
}

func unquoteGitPath(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		if unq, err := strconv.Unquote(s); err == nil {
			return unq
		}
	}
	return s
}

func parseHunkHeader(line string) (DiffHunk, error) {
	rest, ok := strings.CutPrefix(line, "@@ ")
	if !ok {
		return DiffHunk{}, fmt.Errorf("invalid hunk header: %q", line)
	}
	coords, _, ok := strings.Cut(rest, " @@")
	if !ok {
		return DiffHunk{}, fmt.Errorf("invalid hunk header (missing closing @@): %q", line)
	}
	parts := strings.Fields(coords)
	if len(parts) != 2 || !strings.HasPrefix(parts[0], "-") || !strings.HasPrefix(parts[1], "+") {
		return DiffHunk{}, fmt.Errorf("invalid hunk coordinates: %q", line)
	}
	oldStart, oldCount, err := parseRangeSpec(parts[0][1:])
	if err != nil {
		return DiffHunk{}, fmt.Errorf("invalid old hunk range in %q: %w", line, err)
	}
	newStart, newCount, err := parseRangeSpec(parts[1][1:])
	if err != nil {
		return DiffHunk{}, fmt.Errorf("invalid new hunk range in %q: %w", line, err)
	}
	return DiffHunk{
		OldStart: oldStart,
		OldCount: oldCount,
		NewStart: newStart,
		NewCount: newCount,
	}, nil
}

func parseRangeSpec(spec string) (start, count int, err error) {
	if s, c, hasComma := strings.Cut(spec, ","); hasComma {
		start, err = strconv.Atoi(s)
		if err != nil {
			return 0, 0, err
		}
		count, err = strconv.Atoi(c)
		if err != nil {
			return 0, 0, err
		}
		return start, count, nil
	}
	start, err = strconv.Atoi(spec)
	if err != nil {
		return 0, 0, err
	}
	return start, 1, nil
}
