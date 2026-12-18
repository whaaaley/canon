package check

import (
	"fmt"
	"testing"

	"github.com/whaaaley/canon/src/engine/text"
)

func TestScanFilesDoesNotAllocate(t *testing.T) {
	var claims []*text.Claim
	for _, c := range [][2]string{{"not contains", "panic("}, {"not matches", `fmt\.Print(ln|f)?\(`}, {"not matches", "(?i)todo"}} {
		claim, err := text.Compile(text.Op(c[0]), c[1])
		if err != nil {
			t.Fatal(err)
		}
		claims = append(claims, claim)
	}
	var order []string
	readers := map[string][]*text.Claim{}
	for i := range 100 {
		p := fmt.Sprintf("src/f%d.go", i)
		order = append(order, p)
		readers[p] = claims
	}
	content := []byte("package f\n\nfunc F() int {\n\treturn 1\n}\n")
	s := &scan{order: order, readers: readers, first: make([]int, len(order)+1)}
	for i, p := range order {
		s.first[i+1] = s.first[i] + len(readers[p])
	}
	s.holds = make([]bool, s.first[len(order)])
	w := scanner{s, ReadFunc(func(string) ([]byte, error) { return content, nil })}
	held := 0
	n := testing.AllocsPerRun(50, func() {
		for i := range order {
			if w.Do(i) != nil {
				t.Fatal("read failed")
			}
		}
	})
	for _, h := range s.holds {
		if h {
			held++
		}
	}
	if n != 0 || held != 0 {
		t.Fatalf("scanning %d clean files allocates %v times and holds %d claims, want 0 and 0", len(order), n, held)
	}
}

type ReadFunc func(path string) ([]byte, error)

func (f ReadFunc) Read(path string) ([]byte, error) { return f(path) }

func (ReadFunc) Close() {}

func (f ReadFunc) Open() (Reader, error) { return f, nil }
