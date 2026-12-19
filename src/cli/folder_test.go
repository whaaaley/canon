package cli

import (
	"strings"
	"testing"
)

func TestFolderNamesEachRulesFile(t *testing.T) {
	files := map[string]string{
		".canon/canon.toml": header,
		".canon/docs.toml":  "version = 4\n" + rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "zzz" }]`),
		"src/a.go":          "package a\n",
	}

	code, out := run(t, files, "check")
	if code != 1 || !strings.Contains(out, "\"Rule one\": ") || !strings.Contains(out, "  why (.canon/docs.toml): reason\n") {
		t.Fatalf("check exit %d:\n%s", code, out)
	}

	code, out = run(t, files, "show", "src/a.go")
	if code != 0 || !strings.Contains(out, "\"Rule one\"\n  why (.canon/docs.toml): reason\n") {
		t.Fatalf("show exit %d:\n%s", code, out)
	}
}

func TestFolderAndFileTogetherRefuse(t *testing.T) {
	code, out := run(t, map[string]string{"canon.toml": header, ".canon/canon.toml": header}, "check")
	if code == 0 || !strings.Contains(out, "canon: canon.toml and .canon/ both exist; keep one\n") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
}
