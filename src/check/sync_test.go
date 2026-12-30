package check

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/whaaaley/canon/lib/prefilter"
	"github.com/whaaaley/canon/src/rules"
)

func TestSyncReportsReadErrorsAndStalePatterns(t *testing.T) {
	pattern := rules.SyncPattern{Item: mustCompile("(?m)^(.+)$")}
	rule := rules.Rule{
		Name:  `"Docs agree"`,
		Paths: []string{"docs.txt", "missing.txt"},
		Sync:  []rules.Sync{{Path: "source.txt", Source: pattern, Target: pattern, Relation: rules.RelationEqual}},
	}
	read := func(p string) ([]byte, error) {
		if p == "source.txt" {
			return nil, errors.New("failed to open")
		}
		return []byte("untested"), nil
	}
	problems, warnings, _ := Run(rules.File{Rules: []rules.Rule{rule}}, []string{"docs.txt", "source.txt"}, nil, noFolder, ReadFunc(read).Open)
	want := []string{
		`"Docs agree": missing.txt matches no file`,
		`source.txt: cannot read: failed to open`,
	}
	if !slices.Equal(problems, want) || len(warnings) != 0 {
		t.Fatalf("problems = %q, warnings = %q, want %q and no warnings", problems, warnings, want)
	}
}

func TestSyncReusesReadsAndPreservesCaptures(t *testing.T) {
	pattern := rules.SyncPattern{Item: mustCompile("(?m)^(.+)$")}
	rule := rules.Rule{
		Name:   `"Docs agree"`,
		Paths:  []string{"docs/**"},
		Claims: []rules.Claim{{Op: "not contains", Value: "wrong"}},
		Sync:   []rules.Sync{{Path: "docs/source", Source: pattern, Target: pattern, Relation: rules.RelationEqual}},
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

	problems, warnings, _ := Run(files, paths, nil, noFolder, ReadFunc(read).Open)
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
	problems, warnings, _ = Run(files, paths, nil, noFolder, ReadFunc(read).Open)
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

func TestExtractSyncReportsEachProblem(t *testing.T) {
	item := mustCompile(`(?m)^(\w+)$`)
	optional := mustCompile(`(?m)^(x)?\w+$`)
	within := mustCompile(`(?s)<(.*?)>`)
	optionalWithin := mustCompile(`(?s)<(x)?.*?>`)
	many := strings.Repeat("a\n", syncMatchLimit+1)
	manyRegions := strings.Repeat("<a>", syncMatchLimit+1)
	cases := []struct {
		content string
		pattern rules.SyncPattern
		side    syncSide
		want    string
	}{
		{"a", rules.SyncPattern{Item: item, Within: within}, sideSource, "source_within matched no region"},
		{manyRegions, rules.SyncPattern{Item: item, Within: within}, sideTarget, fmt.Sprintf("target_within matched more than %d regions", syncMatchLimit)},
		{"<a>", rules.SyncPattern{Item: item, Within: optionalWithin}, sideSource, "source_within capture did not participate"},
		{many, rules.SyncPattern{Item: item}, sideTarget, fmt.Sprintf("target matched more than %d items", syncMatchLimit)},
		{"a", rules.SyncPattern{Item: optional}, sideSource, "source capture did not participate"},
		{"", rules.SyncPattern{Item: item}, sideSource, "source matched no item"},
	}
	for _, c := range cases {
		if got := extractSync([]byte(c.content), c.pattern, c.side).problem; got != c.want {
			t.Errorf("extractSync(%.20q) problem = %q, want %q", c.content, got, c.want)
		}
	}
	got := extractSync([]byte("<a\nb>\nc"), rules.SyncPattern{Item: item, Within: within}, sideTarget)
	if got.problem != "" || len(got.values) != 2 {
		t.Errorf("extractSync within = %+v, want the two items inside the region", got)
	}
}

func TestSyncDifferenceCutsLongValuesOnARuneBoundary(t *testing.T) {
	value := strings.Repeat("a", 79) + "é"
	got := syncDifference(map[string]struct{}{value: {}}, nil)
	want := strconv.Quote(strings.Repeat("a", 79)) + "..."
	if got != want {
		t.Fatalf("syncDifference = %s, want %s", got, want)
	}
}

func TestSyncReportsAnUnreadableTargetOnce(t *testing.T) {
	pattern := rules.SyncPattern{Item: mustCompile("(?m)^(.+)$")}
	rule := rules.Rule{
		Name:   `"Docs agree"`,
		Paths:  []string{"docs.txt"},
		Claims: []rules.Claim{{Op: "not contains", Value: "x"}},
		Sync:   []rules.Sync{{Path: "source.txt", Source: pattern, Target: pattern, Relation: rules.RelationEqual}},
	}
	read := func(p string) ([]byte, error) {
		if p == "docs.txt" {
			return nil, errors.New("failed to open")
		}
		return []byte("v"), nil
	}
	problems, _, _ := Run(rules.File{Rules: []rules.Rule{rule}}, []string{"docs.txt", "source.txt"}, nil, noFolder, ReadFunc(read).Open)
	want := []string{`docs.txt: cannot read: failed to open`}
	if !slices.Equal(problems, want) {
		t.Fatalf("problems = %q, want %q", problems, want)
	}
}

func TestSyncComparesASourceThatIsAlsoATarget(t *testing.T) {
	rule := rules.Rule{
		Name:  `"Docs agree"`,
		Paths: []string{"*.txt"},
		Sync: []rules.Sync{{
			Path:     "source.txt",
			Source:   rules.SyncPattern{Item: mustCompile("(?m)^s(.)$")},
			Target:   rules.SyncPattern{Item: mustCompile("(?m)^(.)$")},
			Relation: rules.RelationEqual,
		}},
	}
	contents := map[string]string{"docs.txt": "v", "source.txt": "sv"}
	var reads []string
	read := func(p string) ([]byte, error) {
		reads = append(reads, p)
		return []byte(contents[p]), nil
	}
	problems, _, _ := Run(rules.File{Rules: []rules.Rule{rule}}, []string{"docs.txt", "source.txt"}, nil, noFolder, ReadFunc(read).Open)
	want := []string{`"Docs agree": source.txt differs from source.txt: missing "v"`}
	if !slices.Equal(problems, want) || !slices.Equal(slices.Sorted(slices.Values(reads)), []string{"docs.txt", "source.txt"}) {
		t.Fatalf("problems = %q, reads = %q, want %q and each file read once", problems, reads, want)
	}
}

func mustCompile(pattern string) *prefilter.Regexp {
	r, err := prefilter.Compile(pattern)
	if err != nil {
		panic(err)
	}
	return r
}
