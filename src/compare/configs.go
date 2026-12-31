package main

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type check struct {
	kind checkKind
	glob string
	text string
}

type textFile struct{ path, text string }

func canonConfig(rules []check) ([]textFile, error) {
	lines := []string{"version = 4", `ignore = [".git/**"]`, "uses = []", "", "[keys]"}
	var patterns []string
	for i, c := range rules {
		lines = append(lines, "", "[[rule]]", fmt.Sprintf("title = %q", "check "+strconv.Itoa(i+1)), fmt.Sprintf("paths = [%q]", c.glob), `why = "shared check"`)
		switch c.kind {
		case forbid:
			lines = append(lines, fmt.Sprintf(`claims = [{ op = "not contains", value = %q }]`, c.text))
		case forbidPattern:
			name := "pattern-" + strconv.Itoa(len(patterns)/5+1)
			lines = append(lines, fmt.Sprintf(`claims = [{ op = "not matches", pattern = %q }]`, name))
			samples := patternSamples[c.text]
			patterns = append(patterns, "", "[patterns."+name+"]", fmt.Sprintf("regex = %q", c.text), fmt.Sprintf("hits = [%q]", samples[0]), fmt.Sprintf("misses = [%q]", samples[1]))
		case forbidCode:
			name := "code-" + strconv.Itoa(i+1)
			lines = append(lines, fmt.Sprintf(`claims = [{ op = "not matches", pattern = %q }]`, name))
			samples := codeSamples[c.text]
			patterns = append(patterns, "", "[patterns."+name+"]", `language = "go"`, fmt.Sprintf("code = %q", c.text), fmt.Sprintf("hits = [%q]", samples[0]), fmt.Sprintf("misses = [%q]", samples[1]))
		case require:
			lines = append(lines, fmt.Sprintf(`claims = [{ op = "contains", value = %q, each = true }]`, c.text))
		}
	}
	lines = append(lines, patterns...)
	return []textFile{{"canon.toml", strings.Join(lines, "\n") + "\n"}}, nil
}

func alintConfig(rules []check) ([]textFile, error) {
	lines := []string{"version: 1", "rules:"}
	for i, c := range rules {
		lines = append(lines, fmt.Sprintf("  - id: check-%d", i+1), "    level: error")
		switch c.kind {
		case forbid:
			lines = append(lines, "    kind: file_content_forbidden", fmt.Sprintf("    paths: %q", c.glob), fmt.Sprintf("    pattern: %q", regexp.QuoteMeta(c.text)))
		case forbidPattern:
			lines = append(lines, "    kind: file_content_forbidden", fmt.Sprintf("    paths: %q", c.glob), fmt.Sprintf("    pattern: %q", c.text))
		case require:
			lines = append(lines, "    kind: file_content_matches", fmt.Sprintf("    paths: %q", c.glob), fmt.Sprintf("    pattern: %q", regexp.QuoteMeta(c.text)))
		case forbidCode:
			return nil, errors.New("alint has no code checks")
		}
	}
	return []textFile{{".alint.yml", strings.Join(lines, "\n") + "\n"}}, nil
}

func astGrepConfig(rules []check) ([]textFile, error) {
	var lines []string
	for i, c := range rules {
		if c.kind == forbidCode {
			context := "'func f() { " + c.text + " }'"
			lines = append(lines, "---", fmt.Sprintf("id: check-%d", i+1), "language: go", "severity: error", "message: shared check", fmt.Sprintf("files: [%q]", c.glob), "rule:", "  pattern:", "    context: "+context, "    selector: call_expression")
			continue
		}
		pattern := regexp.QuoteMeta(c.text)
		if c.kind == forbidPattern {
			pattern = c.text
		}
		language, root := "go", "source_file"
		if strings.HasSuffix(c.glob, ".md") {
			language, root = "markdown", "document"
		}
		lines = append(lines, "---", fmt.Sprintf("id: check-%d", i+1), "language: "+language, "severity: error", "message: shared check", fmt.Sprintf("files: [%q]", c.glob), "rule:", "  kind: "+root)
		quoted := "'" + strings.ReplaceAll(pattern, "'", "''") + "'"
		if c.kind == require {
			lines = append(lines, "  not:", "    regex: "+quoted)
		} else {
			lines = append(lines, "  regex: "+quoted)
		}
	}
	return []textFile{
		{"sgrules/shared.yml", strings.Join(lines, "\n") + "\n"},
		{"sgconfig.yml", "ruleDirs: [sgrules]\n"},
	}, nil
}
