package skilldocs

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var goBlock = regexp.MustCompile("(?s)```go\n(.*?)```")

// normalize drops indentation and blank lines, so a block matches the code
// it was copied from at any nesting depth.
func normalize(src string) string {
	var lines []string
	for line := range strings.Lines(src) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// TestSnippetsMatchSkill fails when a ```go block of skills/nsgo-ui is not
// code of this package's tests, which compile against the module and run.
func TestSnippetsMatchSkill(t *testing.T) {
	tests, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var src strings.Builder
	for _, name := range tests {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		src.WriteString("\n" + normalize(string(raw)) + "\n")
	}
	code := src.String()

	blocks := 0
	err = filepath.WalkDir("../../skills/nsgo-ui", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".md" {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range goBlock.FindAllStringSubmatch(string(raw), -1) {
			blocks++
			if !strings.Contains(code, "\n"+normalize(m[1])+"\n") {
				t.Errorf("%s: go block is not in internal/skilldocs tests:\n%s", path, m[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if blocks == 0 {
		t.Fatal("no go blocks found in skills/nsgo-ui")
	}
}
