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
	read := func(string) ([]byte, error) { return content, nil }
	held := map[result]bool{}
	failures := map[string]error{}
	n := testing.AllocsPerRun(50, func() {
		scanFiles(order, readers, nil, read, held, failures)
	})
	if n != 0 || len(held) != 0 {
		t.Fatalf("scanning %d clean files allocates %v times and holds %d claims, want 0 and 0", len(order), n, len(held))
	}
}
