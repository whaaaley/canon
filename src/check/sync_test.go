package check

import (
	"errors"
	"fmt"
	"github.com/whaaaley/canon/src/engine/text"
	"slices"
	"strings"
	"testing"

	"github.com/whaaaley/canon/src/rules"
)

func TestSyncReportsReadErrorsAndStalePatterns(t *testing.T) {
	pattern := rules.SyncPattern{Item: text.MustCompileFinder("(?m)^(.+)$")}
	rule := rules.Rule{
		Name:  `"Docs agree"`,
		Paths: []string{"docs.txt", "missing.txt"},
		Sync:  []rules.Sync{{Path: "source.txt", Source: pattern, Target: pattern, Relation: "equal"}},
	}
	read := func(p string) ([]byte, error) {
		if p == "source.txt" {
			return nil, errors.New("failed to open")
		}
		return []byte("untested"), nil
	}
	problems, warnings, _ := Run(rules.File{Rules: []rules.Rule{rule}}, []string{"docs.txt", "source.txt"}, ReadFunc(read).Open)
	want := []string{
		`"Docs agree": missing.txt matches no file`,
		`"Docs agree": source.txt: cannot read: failed to open`,
	}
	if !slices.Equal(problems, want) || len(warnings) != 0 {
		t.Fatalf("problems = %q, warnings = %q, want %q and no warnings", problems, warnings, want)
	}
}

func TestSyncReusesReadsAndPreservesCaptures(t *testing.T) {
	pattern := rules.SyncPattern{Item: text.MustCompileFinder("(?m)^(.+)$")}
	rule := rules.Rule{
		Name:   `"Docs agree"`,
		Paths:  []string{"docs/**"},
		Claims: []rules.Claim{{Op: "not contains", Value: "wrong"}},
		Sync:   []rules.Sync{{Path: "docs/source", Source: pattern, Target: pattern, Relation: "equal"}},
	}
	files := rules.File{Rules: []rules.Rule{rule}}
	paths := []string{"docs/a\nb", "docs/ok", "docs/source"}
	contents := map[string]string{"docs/a\nb": "wrong", "docs/ok": "expected", "docs/source": "expected"}
	var buffer []byte
	var reads []string
	read := func(p string) ([]byte, error) {
		reads = append(reads, p)
		buffer = append(buffer[:0], contents[p]...)
		return buffer, nil
	}

	problems, warnings, _ := Run(files, paths, ReadFunc(read).Open)
	want := []string{
		`"Docs agree": not contains "wrong" is held by "docs/a\nb"`,
		`"Docs agree": "docs/a\nb" differs from docs/source: missing "expected"; extra "wrong"`,
	}
	if !slices.Equal(problems, want) || len(warnings) != 0 {
		t.Fatalf("problems = %q, warnings = %q, want %q and no warnings", problems, warnings, want)
	}
	if !slices.Equal(reads, paths) {
		t.Fatalf("reads = %q, want %q", reads, paths)
	}

	files.Rules[0].If = []string{"enabled"}
	reads = nil
	problems, warnings, _ = Run(files, paths, ReadFunc(read).Open)
	if len(problems)+len(warnings)+len(reads) != 0 {
		t.Fatalf("closed gate produced problems %q, warnings %q, reads %q", problems, warnings, reads)
	}
}

func TestSyncBoundsDiagnosticPreviews(t *testing.T) {
	values := map[string]struct{}{}
	for i := range 10 {
		values[fmt.Sprintf("%02d%s", i, strings.Repeat("a", 90))] = struct{}{}
	}
	difference := syncDifference(values, nil)
	if !strings.HasPrefix(difference, `"00`+strings.Repeat("a", 78)+`"...`) ||
		!strings.HasSuffix(difference, "(2 more)") || strings.Contains(difference, `"08`) {
		t.Fatalf("unexpected preview: %s", difference)
	}
}
