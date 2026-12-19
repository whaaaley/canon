package main

var sharedChecks = []check{
	{forbid, "**/*.go", "panic("},
	{forbid, "**/*.go", "fmt.Print("},
	{forbid, "**/*.go", "TODO"},
	{forbid, "**/*.go", "FIXME"},
	{forbid, "**/*.md", "lorem ipsum"},
	{forbidPattern, "**/*.go", `[\t(,] ?([Kk]ind|[Oo]p|[Ss]cope|[Ss]ide)(, \w+)* string\b`},
	{forbidPattern, "**/*.go", `\b([Kk]ind|[Oo]p|[Ss]cope|[Ss]ide) ?[!=]= ?"`},
	{require, "**/*.go", "package main"},
	{require, "**/*.md", "## License"},
}

var codeChecks = []check{
	{forbidCode, "**/*.go", "panic($$$A)"},
	{forbidCode, "**/*.go", "$P.Fatal($$$A)"},
	{forbidCode, "**/*.go", "fmt.Print($$$A)"},
}

var codeSamples = map[string][2]string{
	"panic($$$A)":     {"func f() { panic(1) }", "func f() { recover() }"},
	"$P.Fatal($$$A)":  {"func f() { log.Fatal(1) }", "func f() { log.Print(1) }"},
	"fmt.Print($$$A)": {"func f() { fmt.Print(1) }", "func f() { fmt.Println(1) }"},
}

var patternSamples = map[string][2]string{
	`[\t(,] ?([Kk]ind|[Oo]p|[Ss]cope|[Ss]ide)(, \w+)* string\b`: {"func f(kind string) {}\n", "func f(kind Kind) {}\n"},
	`\b([Kk]ind|[Oo]p|[Ss]cope|[Ss]ide) ?[!=]= ?"`:              {"if kind == \"dir\" {\n", "if kind == Dir {\n"},
}
