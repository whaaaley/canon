package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	gopath "path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/whaaaley/canon/lib/guide"
	"github.com/whaaaley/canon/lib/safe"
	"github.com/whaaaley/canon/src/check"
	"github.com/whaaaley/canon/src/engine/path"
	"github.com/whaaaley/canon/src/files"
	"github.com/whaaaley/canon/src/rules"
)

const fileLimit = 8 << 20

const usage = "usage: canon check [--skip <title>]... | canon show <path>... | canon uncovered | canon --version | canon help"

type recordingWriter struct {
	w   io.Writer
	err error
}

func (r *recordingWriter) Write(p []byte) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	n, err := r.w.Write(p)
	r.err = err
	return n, err
}

func Run(args []string, dir string, stdout io.Writer) int {
	out := &recordingWriter{w: stdout}
	code := runCommand(args, dir, out)
	if out.err != nil {
		return int(guide.Refused)
	}
	return code
}

func runCommand(args []string, dir string, stdout io.Writer) int {
	if len(args) == 1 && (args[0] == "help" || args[0] == "--help") {
		fmt.Fprint(stdout, page)
		return guide.Block{Hint: "canon takes check, show with paths, uncovered, --version, or help", Next: "run canon check"}.Exit(stdout, guide.OK)
	}
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-v") {
		fmt.Fprintln(stdout, "canon", version())
		return guide.Block{Hint: "go install github.com/whaaaley/canon@latest installs the newest release", Next: "run canon check"}.Exit(stdout, guide.OK)
	}
	if len(args) > 1 && args[0] == "show" {
		return runShow(dir, args[1:], stdout)
	}
	if len(args) == 1 && args[0] == "uncovered" {
		return runUncovered(dir, stdout)
	}
	left, ok := skipsOf(args)
	if !ok {
		return refusal(stdout, usage, "canon takes check, show with paths, uncovered, --version, or help", "run canon check")
	}
	file, problems, err := rules.Load(dir)
	if code, refused := loadRefusal(stdout, err); refused {
		return code
	}
	var whyByName map[string]rules.Rule
	if len(problems) == 0 {
		for _, title := range left {
			var found bool
			if file, found = file.Without(title); !found {
				return refusal(stdout, "canon: --skip "+strconv.Quote(title)+" names no rule", "--skip takes the title of one rule, once", "run canon show <path> for the titles of a file's rules")
			}
		}
		var warnings []string
		git, err := gitIgnoreOf(dir, file)
		if err != nil {
			return refusal(stdout, "canon: "+err.Error(), "canon could not read .gitignore", "fix what the line above names, then run canon check again")
		}
		paths, links, err := files.List(dir, file.Ignore, git)
		if err != nil {
			return refusal(stdout, "canon: "+err.Error(), "canon could not list the project's files", "fix what the line above names, then run canon check again")
		}
		problems, warnings, err = check.Run(file, paths, links, func(p string) (bool, error) { return files.HasFolder(dir, p, git) }, func() (check.Reader, error) {
			return newGovernedReader(dir)
		})
		var crash *safe.Panic
		if errors.As(err, &crash) {
			return refusal(stdout, "canon: "+err.Error(), "canon failed while checking the files, which is a bug in canon", "report the line above at https://github.com/whaaaley/canon/issues")
		}
		if err != nil {
			return refusal(stdout, "canon: "+err.Error(), "canon could not open the project's folder", "fix what the line above names, then run canon check again")
		}
		for _, warning := range warnings {
			fmt.Fprintln(stdout, warning)
		}
		whyByName = map[string]rules.Rule{}
		for _, rule := range file.Rules {
			whyByName[rule.Name] = rule
		}
	}
	for _, problem := range problems {
		printProblem(stdout, problem, whyByName)
	}
	if whyByName == nil {
		left = nil
	}
	for _, title := range left {
		fmt.Fprintln(stdout, "left out for this run: "+strconv.Quote(title))
	}
	if len(problems) > 0 {
		return guide.Block{Hint: guide.Count(len(problems), "problem", "problems"), Next: "fix each problem printed above, then run canon check again"}.Exit(stdout, guide.Problems)
	}
	if len(left) > 0 {
		return guide.Block{Hint: "no problems, with " + guide.Count(len(left), "rule", "rules") + " left out", Next: "run canon check without --skip before calling the work done"}.Exit(stdout, guide.OK)
	}
	return guide.Block{Hint: "no problems", Next: "add each new rule to canon.toml, then run canon check again"}.Exit(stdout, guide.OK)
}

func skipsOf(args []string) ([]string, bool) {
	if len(args)%2 == 0 || args[0] != "check" {
		return nil, false
	}
	var titles []string
	for i := 1; i < len(args); i += 2 {
		if args[i] != "--skip" {
			return nil, false
		}
		titles = append(titles, args[i+1])
	}
	return titles, true
}

func loadRefusal(stdout io.Writer, err error) (int, bool) {
	if err == nil {
		return 0, false
	}
	message := "canon: " + err.Error()
	if refused, ok := errors.AsType[rules.Refusal](err); ok {
		message = refused.Message
	}
	return refusal(stdout, message, "canon could not read the rules", "fix what the line above names, then run canon check again"), true
}

func runShow(dir string, paths []string, stdout io.Writer) int {
	cleaned := make([]string, len(paths))
	for i, p := range paths {
		cleaned[i] = gopath.Clean(filepath.ToSlash(p))
	}
	file, problems, err := rules.Load(dir)
	if code, refused := loadRefusal(stdout, err); refused {
		return code
	}
	if len(problems) > 0 {
		return refusal(stdout, "canon: "+problems[0], "show needs a rules file with no schema problems", "fix what the line above names, then run canon show again")
	}
	count := 0
	for _, rule := range file.Rules {
		if path.Governs(rule.Paths, cleaned) {
			fmt.Fprintln(stdout, rule.Name)
			printWhy(stdout, label("why", rule), rule.Why)
			for _, skip := range rule.Skips {
				printWhy(stdout, "skipped for "+strings.Join(skip.Paths, ", "), skip.Why)
			}
			for _, rejected := range rule.Rejected {
				printWhy(stdout, "rejected "+strconv.Quote(rejected.Option), rejected.Why)
			}
			count++
		}
	}
	next := "follow each rule printed above, then run canon check"
	switch count {
	case 0:
		return guide.Block{Hint: "no matching rules", Next: "run canon check after editing"}.Exit(stdout, guide.OK)
	case 1:
		next = "follow the rule printed above, then run canon check"
	}
	return guide.Block{Hint: guide.Count(count, "matching rule", "matching rules"), Next: next}.Exit(stdout, guide.OK)
}

func refusal(stdout io.Writer, message, hint, next string) int {
	return guide.Refuse(stdout, message, guide.Block{Hint: hint, Next: next})
}

func label(text string, rule rules.Rule) string {
	if rule.File == "" {
		return text
	}
	return text + " (" + rule.File + ")"
}

func printProblem(stdout io.Writer, problem string, whyByName map[string]rules.Rule) {
	fmt.Fprintln(stdout, problem)
	if len(whyByName) == 0 {
		return
	}
	if rest, isConflict := strings.CutPrefix(problem, "Conflict: "); isConflict {
		for _, name := range conflictRuleNames(rest) {
			printWhy(stdout, label(name, whyByName[name]), whyByName[name].Why)
		}
		return
	}
	if name, rest, ok := leadingQuote(problem); ok && strings.HasPrefix(rest, ": ") {
		printWhy(stdout, label("why", whyByName[name]), whyByName[name].Why)
	}
}

func printWhy(stdout io.Writer, label, why string) {
	trimmed := strings.TrimSpace(why)
	if trimmed == "" {
		return
	}
	lines := strings.Split(trimmed, "\n")
	fmt.Fprintf(stdout, "  %s: %s\n", label, lines[0])
	for _, line := range lines[1:] {
		if line == "" {
			fmt.Fprintln(stdout)
			continue
		}
		fmt.Fprintf(stdout, "  %s\n", line)
	}
}

func conflictRuleNames(s string) []string {
	var names []string
	for {
		name, rest, ok := leadingQuote(s)
		if !ok {
			return names
		}
		names = append(names, name)
		next, found := strings.CutPrefix(rest, ", ")
		if !found {
			next, found = strings.CutPrefix(rest, " and ")
		}
		if !found {
			return names
		}
		s = next
	}
}

func leadingQuote(s string) (quoted, rest string, ok bool) {
	quoted, err := strconv.QuotedPrefix(s)
	return quoted, s[len(quoted):], err == nil
}

func gitIgnoreOf(dir string, file rules.File) (*files.GitIgnore, error) {
	if !file.GitIgnore {
		return nil, nil
	}
	reader, err := newGovernedReader(dir)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	var git *files.GitIgnore
	for _, name := range []string{".git/info/exclude", ".gitignore"} {
		content, err := reader.Read(name)
		if name == ".git/info/exclude" && err != nil {
			content, err = linkedExclude(dir, reader, err)
		}
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if git == nil {
			git = files.ParseGitIgnore(content)
		} else {
			git.Parse(content)
		}
	}
	return git, nil
}

func linkedExclude(dir string, reader *governedReader, failed error) ([]byte, error) {
	pointer, err := reader.Read(".git")
	if err != nil {
		return nil, failed
	}
	gitDir, found := strings.CutPrefix(strings.TrimRight(string(pointer), "\r\n"), "gitdir: ")
	if !found {
		return nil, failed
	}
	if gitDir == "" {
		return nil, errors.New(".git names no git directory")
	}
	gitDir = beside(dir, gitDir)
	common, err := readIn(gitDir, "commondir")
	if err == nil {
		gitDir = beside(gitDir, strings.TrimRight(string(common), "\r\n"))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return readIn(gitDir, "info/exclude")
}

func readIn(root, name string) ([]byte, error) {
	reader, err := newGovernedReader(root)
	if err != nil {
		return nil, fmt.Errorf("git directory %s: %v", root, err)
	}
	defer reader.Close()
	return reader.Read(name)
}

func beside(dir, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(dir, path)
}

func sameFile(dir, a, b string) bool {
	if a == b || !strings.EqualFold(a, b) {
		return a == b
	}
	first, errA := os.Lstat(filepath.Join(dir, a))
	second, errB := os.Lstat(filepath.Join(dir, b))
	return errA == nil && errB == nil && os.SameFile(first, second)
}

func runUncovered(dir string, stdout io.Writer) int {
	file, problems, err := rules.Load(dir)
	if code, refused := loadRefusal(stdout, err); refused {
		return code
	}
	if len(problems) > 0 {
		return refusal(stdout, "canon: "+problems[0], "uncovered needs a rules file with no schema problems", "fix what the line above names, then run canon uncovered again")
	}
	git, err := gitIgnoreOf(dir, file)
	if err != nil {
		return refusal(stdout, "canon: "+err.Error(), "canon could not read .gitignore", "fix what the line above names, then run canon uncovered again")
	}
	paths, _, err := files.List(dir, file.Ignore, git)
	if err != nil {
		return refusal(stdout, "canon: "+err.Error(), "canon could not list the project's files", "fix what the line above names, then run canon uncovered again")
	}
	slices.Sort(paths)
	type scope struct{ kept, removed []*path.Template }
	scopes := make([]scope, len(file.Rules))
	for i, rule := range file.Rules {
		scopes[i].kept, scopes[i].removed, _ = path.Split(rule.Scope())
	}
	count := 0
	for _, p := range paths {
		if p == "canon.toml" || strings.HasPrefix(p, ".canon/") || slices.ContainsFunc(file.Uses, func(used string) bool { return sameFile(dir, used, p) }) {
			continue
		}
		if !slices.ContainsFunc(scopes, func(s scope) bool { return path.AnyMatches(s.kept, p) && !path.AnyMatches(s.removed, p) }) {
			fmt.Fprintln(stdout, p)
			count++
		}
	}
	fmt.Fprintln(stdout, guide.Count(count, "file", "files")+" no rule governs")
	if count == 0 {
		return guide.Block{Hint: "a rule governs every file", Next: "run canon uncovered again once files are added or rules change"}.Exit(stdout, guide.OK)
	}
	return guide.Block{Hint: "each file above is one to cover with a rule or delete", Next: "add a rule for each file that belongs, delete the rest, then run canon uncovered again"}.Exit(stdout, guide.OK)
}
