package guide

import (
	"io"
	"strings"
	"testing"
)

func TestBlock(t *testing.T) {
	t.Run("writes the lines it has, in order hint, skill, next", func(t *testing.T) {
		var out strings.Builder
		Block{Next: "run it again", Hint: "2 problems"}.Write(&out)
		if got := out.String(); got != "hint: 2 problems\nnext: run it again\n" {
			t.Fatalf("got %q", got)
		}
		out.Reset()
		Block{Hint: "h", Skill: "read the skill", Next: "n"}.Write(&out)
		if got := out.String(); got != "hint: h\nskill: read the skill\nnext: n\n" {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("returns the exit code after the block", func(t *testing.T) {
		var out strings.Builder
		if code := (Block{Hint: "no problems"}).Exit(&out, OK); code != 0 || out.String() != "hint: no problems\n" {
			t.Fatalf("code %d, out %q", code, out.String())
		}
	})
}

func TestRefuse(t *testing.T) {
	var out strings.Builder
	code := Refuse(&out, "tool: no config", Block{Hint: "tool needs a config", Next: "write one"})
	if code != 2 || out.String() != "tool: no config\nhint: tool needs a config\nnext: write one\n" {
		t.Fatalf("code %d, out %q", code, out.String())
	}
}

func TestCount(t *testing.T) {
	if got := Count(1, "problem", "problems"); got != "1 problem" {
		t.Fatalf("got %q", got)
	}
	if got := Count(3, "problem", "problems"); got != "3 problems" {
		t.Fatalf("got %q", got)
	}
}

func TestWriteDoesNotAllocate(t *testing.T) {
	block := Block{Hint: "no problems", Skill: "read the skill", Next: "run it again"}
	if n := testing.AllocsPerRun(100, func() { block.Write(io.Discard) }); n != 0 {
		t.Fatalf("Write allocates %v times per block, want 0", n)
	}
}
