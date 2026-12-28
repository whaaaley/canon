package cli

import (
	"bytes"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/whaaaley/canon/src/testtree"
)

func BenchmarkCheck(b *testing.B) {
	b.Run("Self", func(b *testing.B) {
		benchmarkCheck(b, filepath.Join("..", ".."))
	})

	b.Run("Wide", func(b *testing.B) {
		const packages = 20
		const filesPerPackage = 500
		files := make(map[string]string, packages*filesPerPackage+1)
		body := "package sample\n" + strings.Repeat("// Example text without the prohibited token.\n", 40)
		var config strings.Builder
		config.WriteString(header)
		for i := range packages {
			folder := fmt.Sprintf("src/pkg%02d", i)
			config.WriteString(rule(
				fmt.Sprintf("Package %d", i),
				fmt.Sprintf("[%q]", folder+"/*.go"),
				`claims = [{op = "not contains", value = "fmt.Println("}]`,
			))
			for j := range filesPerPackage {
				files[fmt.Sprintf("%s/file%04d.go", folder, j)] = body
			}
		}
		config.WriteString(rule("No debug calls", `["src/**/*.go"]`,
			`claims = [{op = "not contains", value = "debug("}]`))
		files["canon.toml"] = config.String()

		benchmarkCheck(b, testtree.With(b, files))
	})

	b.Run("Code", func(b *testing.B) {
		const packages = 10
		const filesPerPackage = 200
		files := make(map[string]string, packages*filesPerPackage+1)
		body := "package sample\n\nimport \"fmt\"\n\nfunc F(x int) int {\n\tif x > 0 {\n\t\tfmt.Println(\"panic(\", x)\n\t}\n\treturn x + 1\n}\n"
		var config strings.Builder
		config.WriteString(header)
		config.WriteString("\n[patterns.panic-call]\nlanguage = \"go\"\ncode = \"panic($X)\"\nhits = [\"func f() { panic(1) }\"]\nmisses = [\"func f() { recover() }\"]\n")
		config.WriteString("\n[patterns.todo-call]\nregex = '(?i)todo\\('\nhits = [\"TODO(\"]\nmisses = [\"done\"]\n")
		for i := range packages {
			folder := fmt.Sprintf("src/pkg%02d", i)
			config.WriteString(rule(
				fmt.Sprintf("Package %d", i),
				fmt.Sprintf("[%q]", folder+"/*.go"),
				`claims = [{op = "not matches", pattern = "todo-call"}]`,
			))
			for j := range filesPerPackage {
				files[fmt.Sprintf("%s/file%04d.go", folder, j)] = body
			}
		}
		config.WriteString(rule("No panics", `["src/**/*.go"]`,
			`claims = [{op = "not matches", pattern = "panic-call"}]`))
		files["canon.toml"] = config.String()

		benchmarkCheck(b, testtree.With(b, files))
	})

	for _, count := range []int{500, 1000} {
		b.Run(fmt.Sprintf("Project%d", count), func(b *testing.B) {
			files := make(map[string]string, count+1)
			line := "// Example text on the open work that the next reader finds here.\n"
			body := "package sample\n\nimport \"fmt\"\n\n" + strings.Repeat(line, 40) + "\nfunc F(x int) int {\n\tif x > 0 {\n\t\tfmt.Println(\"panic(\", x)\n\t}\n\treturn x + 1\n}\n"
			for i := range count {
				files[fmt.Sprintf("src/pkg%02d/file%04d.go", i%20, i)] = body
			}
			files["canon.toml"] = header +
				"\n[patterns.panic-call]\nlanguage = \"go\"\ncode = \"panic($X)\"\nhits = [\"func f() { panic(1) }\"]\nmisses = [\"func f() { recover() }\"]\n" +
				"\n[patterns.todo]\nregex = '(?i)\\btodo\\b'\nhits = [\"a TODO\"]\nmisses = [\"done\"]\n" +
				rule("No panics", `["src/**/*.go"]`, `claims = [{op = "not matches", pattern = "panic-call"}]`) +
				rule("No open work", `["src/**/*.go"]`, `claims = [{op = "not matches", pattern = "todo"}, {op = "not contains", value = "debug("}]`)

			benchmarkCheck(b, testtree.With(b, files))
		})
	}
}

func benchmarkCheck(b *testing.B, root string) {
	b.Helper()
	args := []string{"check"}
	var output bytes.Buffer
	if code := Run(args, root, &output); code != 0 {
		b.Fatalf("check returned %d:\n%s", code, output.String())
	}

	b.ReportAllocs()
	for b.Loop() {
		if code := Run(args, root, io.Discard); code != 0 {
			b.Fatalf("check returned %d", code)
		}
	}
}
