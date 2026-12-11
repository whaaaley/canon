package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"

	"github.com/whaaaley/decide/src/check"
	"github.com/whaaaley/decide/src/decisions"
	"github.com/whaaaley/decide/src/files"
)

// The most bytes decide check reads from one governed file before it reports the file instead.
const fileLimit = 8 << 20

const usage = "usage: decide check | decide lint | decide decide <id> accept|reject --key <k> | decide help"

// Runs one decide command in dir, writing its output to stdout, and returns the exit code.
func Run(args []string, dir, stateHome string, stdin io.Reader, stdout io.Writer) int {
	if len(args) == 5 && args[0] == "decide" && args[3] == "--key" && (args[2] == "accept" || args[2] == "reject") {
		return runDecide(dir, stateHome, args[1:], stdin, stdout)
	}
	if len(args) == 1 && (args[0] == "help" || args[0] == "--help") {
		fmt.Fprint(stdout, page)
		return 0
	}
	if len(args) != 1 || (args[0] != "check" && args[0] != "lint") {
		return refusal(stdout, usage, "decide takes check, lint, help, or decide with a request id, accept or reject, and --key", "run decide check")
	}
	lint := args[0] == "lint"
	log, problems, text, err := decisions.Load(dir)
	var refused decisions.Refusal
	if errors.As(err, &refused) {
		return refusal(stdout, refused.Message, "decide could not read the log", "fix what the line above names, then run decide check again")
	}
	if err != nil {
		return refusal(stdout, "decide: "+err.Error(), "decide could not read the log", "fix what the line above names, then run decide check again")
	}
	if !lint && (len(problems) == 0 || !strings.HasPrefix(problems[0], decisions.FileName+": ")) {
		current, err := currentValues(text)
		if err != nil {
			return refusal(stdout, "decide: "+err.Error(), "decide could not read the log", "fix what the line above names, then run decide check again")
		}
		var held pinError
		if err := sealed(dir, stateHome, current); errors.As(err, &held) {
			return refusal(stdout, held.message, "the log differs from what the user last accepted", held.next)
		} else if err != nil {
			return refusal(stdout, "decide: "+err.Error(), "decide could not open its state folder", "set XDG_STATE_HOME or HOME to a folder decide can write, then run decide check again")
		}
	}
	var noClaim []string
	checked := len(problems) == 0
	if checked {
		paths, err := files.List(dir, log.Ignore)
		if err != nil {
			return refusal(stdout, "decide: "+err.Error(), "decide could not list the project's files", "fix what the line above names, then run decide check again")
		}
		var warnings []string
		buffer := make([]byte, 32<<10)
		problems, warnings, noClaim = check.Run(log, paths, func(path string) (string, error) {
			return readGoverned(dir, path, buffer)
		})
		for _, warning := range warnings {
			fmt.Fprintln(stdout, warning)
		}
	}
	for _, problem := range problems {
		fmt.Fprintln(stdout, problem)
	}
	if len(problems) > 0 && noClaim == nil && !checked {
		fmt.Fprintln(stdout, "active decisions with no claim: unknown until the problems above are fixed")
	} else {
		listed := "none"
		if len(noClaim) > 0 {
			listed = strings.Join(noClaim, ", ")
		}
		fmt.Fprintf(stdout, "%d active decisions have no claim: %s\n", len(noClaim), listed)
	}
	if lint {
		if len(problems) > 0 {
			fmt.Fprintf(stdout, "hint: the log has %d problems, and lint skips the seal\n", len(problems))
			fmt.Fprintln(stdout, "next: fix each problem printed above, then run decide lint again")
			return 1
		}
		fmt.Fprintln(stdout, "hint: the log is consistent, but lint skips the seal, so only decide check confirms the user accepted this log")
		fmt.Fprintln(stdout, "next: log each new decision in decisions.toml, then run decide lint again")
		return 0
	}
	if len(problems) > 0 {
		fmt.Fprintf(stdout, "hint: the log has %d problems\n", len(problems))
		fmt.Fprintln(stdout, "next: fix each problem printed above, then run decide check again")
		return 1
	}
	fmt.Fprintln(stdout, "hint: the log is consistent")
	fmt.Fprintln(stdout, "next: log each new decision in decisions.toml, then run decide check again")
	return 0
}

// Reads at most fileLimit bytes of a regular file under root through buffer, refusing a symlink at any step of the path, so a link swapped in after listing is never followed.
func readGoverned(root, path string, buffer []byte) (string, error) {
	file, err := openNoFollow(root, path)
	if err != nil {
		return "", bare(err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", bare(err)
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("not a regular file")
	}
	// The text is read straight into a string sized from the file's own size, so each file is copied once rather than grown in steps and copied again.
	size := min(info.Size(), fileLimit) + 1
	var text strings.Builder
	text.Grow(int(size))
	if _, err := io.CopyBuffer(&text, io.LimitReader(file, fileLimit+1), buffer); err != nil {
		return "", bare(err)
	}
	if text.Len() > fileLimit {
		return "", errors.New("larger than the file limit")
	}
	return text.String(), nil
}

// Opens each folder and then the file with O_NOFOLLOW from the one before, so no symlink anywhere in path is followed, and O_NONBLOCK, so a FIFO swapped in opens without waiting for a writer.
func openNoFollow(root, path string) (*os.File, error) {
	dir, err := os.Open(root)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(path, "/")
	for i, part := range parts {
		flags := syscall.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC | syscall.O_NONBLOCK
		if i < len(parts)-1 {
			flags |= syscall.O_DIRECTORY
		}
		fd, err := syscall.Openat(int(dir.Fd()), part, flags, 0)
		dir.Close()
		if err != nil {
			return nil, err
		}
		dir = os.NewFile(uintptr(fd), part)
	}
	return dir, nil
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
