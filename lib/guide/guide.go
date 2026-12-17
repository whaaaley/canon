package guide

import (
	"fmt"
	"io"
)

type Block struct {
	Hint  string
	Skill string
	Next  string
}

func (b Block) Write(w io.Writer) {
	line(w, "hint", b.Hint)
	line(w, "skill", b.Skill)
	line(w, "next", b.Next)
}

func (b Block) Exit(w io.Writer, code Exit) int {
	b.Write(w)
	return int(code)
}

func Refuse(w io.Writer, message string, b Block) int {
	fmt.Fprintln(w, message)
	return b.Exit(w, Refused)
}

func Count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func line(w io.Writer, label, text string) {
	if text != "" {
		io.WriteString(w, label)
		io.WriteString(w, ": ")
		io.WriteString(w, text)
		io.WriteString(w, "\n")
	}
}
