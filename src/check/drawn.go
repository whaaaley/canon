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

func treeProblems(active []rules.Rule, governed [][]string, paths, links []string, hasFolder func(string) (bool, error), open func() (Reader, error)) ([]string, error) {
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
			var unread error
			folder := func(p string) bool {
				if there.dirs[p] {
					return true
				}
				found, err := hasFolder(placeholder.ReplaceAllString(p, "*"))
				if err != nil {
					unread = err
				}
				return found
			}
			missing, left := compareTree(drawnPaths(string(content[found[0][2]:found[0][3]]), folder), there, links, folder, rule.Tree.Omit)
			if unread != nil {
				problems = append(problems, prefix+": cannot read: "+unread.Error())
			}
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

func drawnPaths(text string, folder func(string) bool) []string {
	type level struct {
		path  string
		depth int
	}
	var above []level
	var drawn []string
	file := -1
	for line := range strings.Lines(text) {
		entry := strings.TrimLeft(line, " \t\u00a0│├└─")
		name, _, _ := strings.Cut(strings.TrimSpace(entry), " ")
		if name == "" {
			continue
		}
		before := line[:len(line)-len(entry)]
		depth := utf8.RuneCountInString(before)
		if file >= 0 && depth > file && !strings.ContainsAny(before, "├└") {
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
		slash := strings.HasSuffix(name, "/")
		if slash {
			drawn = append(drawn, full+"/")
		} else {
			drawn = append(drawn, full)
		}
		above = append(above, level{full, depth})
		if !slash && !strings.ContainsAny(name, "*<") && !folder(full) {
			file = depth
		}
	}
	return drawn
}

func compareTree(drawn []string, there fileTree, links []string, folder func(string) bool, omit []*path.Template) (missing, left []string) {
	listed, opened := map[string]bool{}, map[string]bool{".": true}
	folderOrLink := func(p string) bool { return folder(p) || slices.Contains(links, p) }
	for _, name := range drawn {
		general := placeholder.ReplaceAllString(strings.TrimSuffix(name, "/"), "*")
		found := false
		for _, p := range there.named(general) {
			right := folderOrLink(p) || !strings.HasSuffix(name, "/")
			found = found || right
			listed[p] = listed[p] || right || p == general
		}
		if !found && !folder(general) {
			missing = append(missing, name)
		}
		for part := gopath.Dir(general); !opened[part]; part = gopath.Dir(part) {
			if !strings.Contains(part, "*") {
				opened[part] = true
				continue
			}
			for _, p := range there.named(part) {
				listed[p] = listed[p] || folderOrLink(p)
			}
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

func (there fileTree) named(general string) []string {
	if !strings.Contains(general, "*") {
		if there.exists(general) {
			return []string{general}
		}
		return nil
	}
	pattern, err := path.Parse(general)
	if err != nil {
		return nil
	}
	var names []string
	for _, p := range there.all {
		if pattern.Matches(p) {
			names = append(names, p)
		}
	}
	return names
}

func omitted(p string, omit []*path.Template) bool {
	for ; p != "."; p = gopath.Dir(p) {
		if path.AnyMatches(omit, p) {
			return true
		}
	}
	return false
}
