package skillcheck

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSkillChecks(t *testing.T) {
	const readme = skills + "/README.md"
	const skill = skills + "/example/SKILL.md"
	const ref = skills + "/example/references/details.md"
	const header = "---\nname: example\n---\n"
	for _, tc := range []struct {
		name, file, content, want string
	}{
		{"links", ref, "[back](../SKILL.md#section) [dir](../../../../tools/) [external](https://example.org/no.md)", ""},
		{"paths", ref, "`helper.go` `internal/provider/helper.go` `tools/check/` `tools/*/check.sh`", ""},
		{"examples", ref, "`<name>_resource.go` `*_validators.go` `_test.go` `github.com/example/module/other.go` `.envrc.local` `/tmp/scratch.tf`", ""},
		{"bad link", ref, "Heading\n\n[wrong](../../tools/)", "details.md:3: broken link"},
		{"broken helper", ref, "See `removed.go`", "details.md:1: missing repository path \"removed.go\""},
		{"broken path", ref, "See internal/provider/old.go", "internal/provider/old.go"},
		{"broken directory", ref, "`tools/old/`", "tools/old/"},
		{"shell directory", ref, "```bash\ngo test ./tools/old/...\n```", "tools/old/"},
		{"missing extensionless file", ref, "`scripts/removed`", "scripts/removed"},
		{"unmatched glob", ref, "`tools/check/old*.sh`", "old*.sh"},
		{"shell example", ref, "```bash\ncat tools/check/old.sh\n```", "details.md:2: missing repository path"},
		{"missing row", readme, "# Empty", "missing skill \"example\""},
		{"extra row", readme, "| `example` | ok |\n| `old` | stale |", "unknown skill \"old\""},
		{"duplicate row", readme, "| `example` | ok |\n| `example` | duplicate |", "duplicate skill"},
		{"name mismatch", skill, "---\nname: old\n---\n", "must match \"example\""},
		{"missing header", skill, "# Example", "missing YAML frontmatter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := fstest.MapFS{
				readme:                        {Data: []byte("| `example` | ok |")},
				skill:                         {Data: []byte(header)},
				ref:                           {},
				"internal/provider/helper.go": {},
				"tools/check/check.sh":        {},
			}
			repo[tc.file].Data = []byte(tc.content)
			var errors []string
			checkSkills(repo, func(format string, args ...any) { errors = append(errors, fmt.Sprintf(format, args...)) })
			if tc.want == "" && len(errors) != 0 || tc.want != "" && (len(errors) != 1 || !strings.Contains(errors[0], tc.want)) {
				t.Errorf("got %v, want %q", errors, tc.want)
			}
		})
	}
}
