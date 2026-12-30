package check

import (
	gopath "path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/whaaaley/canon/lib/shown"
	"github.com/whaaaley/canon/src/engine/path"
	"github.com/whaaaley/canon/src/rules"
)

var placeholder = regexp.MustCompile(`<[^<>/]+>`)

func treeProblems(active []rules.Rule, governed [][]string, paths, links []string, open func() (Reader, error)) ([]string, error) {
	var problems []string
	var reader Reader
	var there fileTree
	for i, rule := range active {
		if rule.Tree == nil || len(governed[i]) == 0 {
			continue
		}
		if reader == nil {
			var err error
			if reader, err = open(); err != nil {
				return nil, err
			}
			defer reader.Close()
			there = buildTree(slices.Concat(paths, links))
		}
		for _, p := range governed[i] {
			prefix := rule.Name + ": " + shown.Path(p)
			content, err := reader.Read(p)
			if err != nil {
				problems = append(problems, prefix+": cannot read: "+err.Error())
				continue
			}
			found := rule.Tree.Within.FindAllSubmatchIndex(content, 1)
			if len(found) == 0 || found[0][2] < 0 {
				problems = append(problems, prefix+": within matched nothing")
				continue
			}
			missing, left := compareTree(drawnPaths(string(content[found[0][2]:found[0][3]]), there), there, rule.Tree.Omit)
			for _, name := range missing {
				problems = append(problems, prefix+" lists "+shown.Path(name)+", which isn't there")
			}
			for _, name := range left {
				problems = append(problems, prefix+" leaves out "+shown.Path(name))
			}
		}
	}
	return problems, nil
}

func drawnPaths(text string, there fileTree) []string {
	type folder struct {
		path  string
		depth int
	}
	var above []folder
	var drawn []string
	file := -1
	for line := range strings.Lines(text) {
		entry := strings.TrimLeft(line, " \t\u00a0│├└─")
		name, _, _ := strings.Cut(strings.TrimSpace(entry), " ")
		if name == "" {
			continue
		}
		depth := utf8.RuneCountInString(line[:len(line)-len(entry)])
		if file >= 0 && depth > file {
			continue
		}
		file = -1
		for len(above) > 0 && above[len(above)-1].depth >= depth {
			above = above[:len(above)-1]
		}
		parent := ""
		if len(above) > 0 {
			parent = above[len(above)-1].path
		}
		full := gopath.Join(parent, name)
		if full == "." {
			continue
		}
		drawn = append(drawn, full)
		if strings.HasSuffix(name, "/") || there.dirs[full] || strings.ContainsAny(name, "*<") {
			above = append(above, folder{full, depth})
		} else {
			file = depth
		}
	}
	return drawn
}

func compareTree(drawn []string, there fileTree, omit []*path.Template) (missing, left []string) {
	listed, opened := map[string]bool{}, map[string]bool{".": true}
	for _, name := range drawn {
		general := placeholder.ReplaceAllString(name, "*")
		found := false
		for part := general; !opened[part]; part = gopath.Dir(part) {
			if !strings.Contains(part, "*") {
				if part == general {
					found = there.exists(part)
					listed[part] = true
				} else {
					opened[part] = true
				}
				continue
			}
			pattern, err := path.Parse(part)
			for _, p := range there.all {
				if err == nil && pattern.Matches(p) {
					listed[p] = true
					found = found || part == general
				}
			}
		}
		if !found && !opened[general] {
			missing = append(missing, name)
		}
	}
	for _, p := range there.all {
		if listed[p] || opened[p] || !opened[gopath.Dir(p)] || omitted(p, omit) {
			continue
		}
		if there.dirs[p] {
			p += "/"
		}
		left = append(left, p)
	}
	return missing, left
}

func omitted(p string, omit []*path.Template) bool {
	for ; p != "."; p = gopath.Dir(p) {
		if path.AnyMatches(omit, p) {
			return true
		}
	}
	return false
}
