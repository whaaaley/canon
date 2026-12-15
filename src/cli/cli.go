package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"

	"github.com/whaaaley/canon/src/check"
	"github.com/whaaaley/canon/src/engine/path"
	"github.com/whaaaley/canon/src/files"
	"github.com/whaaaley/canon/src/rules"
)

const fileLimit = 8 << 20

const usage = "usage: canon check | canon show <path>... | canon help"

func Run(args []string, dir string, stdout io.Writer) int {
	if len(args) == 1 && (args[0] == "help" || args[0] == "--help") {
		fmt.Fprint(stdout, page)
		fmt.Fprintln(stdout, "hint: canon takes check, show with paths, or help")
		fmt.Fprintln(stdout, "next: run canon check")
		return 0
	}
	if len(args) > 1 && args[0] == "show" {
		return runShow(dir, args[1:], stdout)
	}
	if len(args) != 1 || args[0] != "check" {
		return refusal(stdout, usage, "canon takes check, show with paths, or help", "run canon check")
	}
	file, problems, err := rules.Load(dir)
	if code, refused := loadRefusal(stdout, err); refused {
		return code
	}
	var whyByName map[string]string
	if len(problems) == 0 {
		paths, err := files.List(dir, file.Ignore)
		var rootDir *os.File
		if err == nil {
			rootDir, err = os.Open(dir)
		}
		if err != nil {
			return refusal(stdout, "canon: "+err.Error(), "canon could not list the project's files", "fix what the line above names, then run canon check again")
		}
		defer rootDir.Close()
		var warnings []string
		var buffer bytes.Buffer
		problems, warnings = check.Run(file, paths, func(path string) ([]byte, error) {
			return readGovernedAt(int(rootDir.Fd()), path, &buffer)
		})
		for _, warning := range warnings {
			fmt.Fprintln(stdout, warning)
		}
		whyByName = map[string]string{}
		for _, rule := range file.Rules {
			whyByName[rule.Name] = rule.Why
		}
	}
	for _, problem := range problems {
		printProblem(stdout, problem, whyByName)
	}
	if len(problems) > 0 {
		word := "problems"
		if len(problems) == 1 {
			word = "problem"
		}
		fmt.Fprintf(stdout, "hint: %d %s\n", len(problems), word)
		fmt.Fprintln(stdout, "next: fix each problem printed above, then run canon check again")
		return 1
	}
	fmt.Fprintln(stdout, "hint: no problems")
	fmt.Fprintln(stdout, "next: add each new rule to canon.toml, then run canon check again")
	return 0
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
	file, problems, err := rules.Load(dir)
	if code, refused := loadRefusal(stdout, err); refused {
		return code
	}
	if len(problems) > 0 {
		return refusal(stdout, "canon: "+problems[0], "show needs a rules file with no schema problems", "fix what the line above names, then run canon show again")
	}
	count := 0
	for _, rule := range file.Rules {
		if path.Governs(rule.Paths, paths) {
			fmt.Fprintln(stdout, rule.Name)
			printWhy(stdout, "why", rule.Why)
			for _, rejected := range rule.Rejected {
				printWhy(stdout, "rejected "+strconv.Quote(rejected.Option), rejected.Why)
			}
			count++
		}
	}
	switch count {
	case 0:
		fmt.Fprintln(stdout, "hint: no matching rules")
		fmt.Fprintln(stdout, "next: run canon check after editing")
	case 1:
		fmt.Fprintln(stdout, "hint: 1 matching rule")
		fmt.Fprintln(stdout, "next: follow the rule printed above, then run canon check")
	default:
		fmt.Fprintf(stdout, "hint: %d matching rules\n", count)
		fmt.Fprintln(stdout, "next: follow each rule printed above, then run canon check")
	}
	return 0
}

// Reads regular files below rootFD without following symlinks. The returned bytes are valid until the buffer is reused.
func readGovernedAt(rootFD int, path string, buffer *bytes.Buffer) ([]byte, error) {
	file, err := openNoFollowAt(rootFD, path)
	if err != nil {
		return nil, bare(err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, bare(err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	buffer.Reset()
	buffer.Grow(int(min(info.Size(), fileLimit)) + 1 + bytes.MinRead)
	if _, err := buffer.ReadFrom(io.LimitReader(file, fileLimit+1)); err != nil {
		return nil, bare(err)
	}
	if buffer.Len() > fileLimit {
		return nil, errors.New("larger than the file limit")
	}
	return buffer.Bytes(), nil
}

// Opens each folder and then the file with O_NOFOLLOW from the one before, so no symlink anywhere in path is followed, and O_NONBLOCK, so a FIFO swapped in opens without waiting for a writer.
func openNoFollowAt(rootFD int, path string) (*os.File, error) {
	parentFD := rootFD
	owned := false
	rest := path
	for {
		part := rest
		last := true
		if slash := strings.IndexByte(rest, '/'); slash >= 0 {
			part = rest[:slash]
			rest = rest[slash+1:]
			last = false
		}
		flags := syscall.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC | syscall.O_NONBLOCK
		if !last {
			flags |= syscall.O_DIRECTORY
		}
		fd, err := syscall.Openat(parentFD, part, flags, 0)
		if owned {
			syscall.Close(parentFD)
		}
		if err != nil {
			return nil, err
		}
		if last {
			return os.NewFile(uintptr(fd), part), nil
		}
		parentFD = fd
		owned = true
	}
}

// Drops the path an os.PathError carries, since check prints the path itself in quoted form.
func bare(err error) error {
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	return err
}

func refusal(stdout io.Writer, message, hint, next string) int {
	fmt.Fprintln(stdout, message)
	fmt.Fprintln(stdout, "hint: "+hint)
	fmt.Fprintln(stdout, "next: "+next)
	return 2
}

func printProblem(stdout io.Writer, problem string, whyByName map[string]string) {
	fmt.Fprintln(stdout, problem)
	if len(whyByName) == 0 {
		return
	}
	if rest, isConflict := strings.CutPrefix(problem, "Conflict: "); isConflict {
		for _, name := range conflictRuleNames(rest) {
			printWhy(stdout, name, whyByName[name])
		}
		return
	}
	if name, rest, ok := leadingQuote(problem); ok && strings.HasPrefix(rest, ": ") {
		printWhy(stdout, "why", whyByName[name])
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

// Splits off a leading rule name, which strconv.Quote wrote.
func leadingQuote(s string) (quoted, rest string, ok bool) {
	quoted, err := strconv.QuotedPrefix(s)
	return quoted, s[len(quoted):], err == nil
}
