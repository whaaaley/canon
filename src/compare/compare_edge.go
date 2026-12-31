package main

import (
	"debug/buildinfo"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var loadavgPath = "/proc/loadavg"

var sysctlLoad = func() ([]byte, error) {
	return exec.Command("sysctl", "-n", "vm.loadavg").Output()
}

var readLoad = func() float64 {
	text, err := os.ReadFile(loadavgPath)
	if err != nil {
		text, err = sysctlLoad()
	}
	if err != nil {
		return 0
	}
	return loadOf(text)
}

var readBuild = buildinfo.ReadFile

func findGNUTime() (string, error) {
	for _, name := range []string{"/usr/bin/time", "gtime"} {
		found, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		if out, err := exec.Command(found, "--version").CombinedOutput(); err == nil && strings.Contains(string(out), "GNU") {
			return found, nil
		}
	}
	return "", errors.New("needs GNU time, as /usr/bin/time on Linux or gtime from Homebrew's gnu-time on macOS")
}

func buildCorpora(scratch, project string) (corpora, error) {
	at := corpora{
		project: filepath.Join(scratch, filepath.Base(project)),
		wide:    filepath.Join(scratch, "wide"),
		skipped: filepath.Join(scratch, "skipped"),
		parsed:  filepath.Join(scratch, "parsed"),
	}
	if err := copyProject(project, at.project); err != nil {
		return at, err
	}
	if err := writeWide(at.wide); err != nil {
		return at, err
	}
	if err := writeCode(at.skipped, "var example = \"text without the prohibited token\""); err != nil {
		return at, err
	}
	return at, writeCode(at.parsed, "var example = \"text naming panic and Fatal and Print\"")
}

func copyProject(project, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	listed, err := exec.Command("git", "-C", project, "ls-files", "-z").Output()
	if err != nil {
		return fmt.Errorf("listing the files of %s: %w", project, err)
	}
	cmd := exec.Command("rsync", "-a", "--from0", "--ignore-missing-args", "--files-from=-", "--exclude=sgconfig.yml", "--exclude=sgrules", "--exclude=.alint.yml", "--exclude=canon.toml", "--exclude=.canon", project+"/", dir+"/")
	cmd.Stdin = strings.NewReader(string(listed))
	if text, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("copying %s: %s", project, text)
	}
	return exec.Command("git", "-C", dir, "init", "-q").Run()
}

func writeWide(dir string) error {
	if err := writeCode(dir, "var example = \"text without the prohibited token\""); err != nil {
		return err
	}
	return writeFiles(dir, []textFile{
		{"main.go", "package main\n"},
		{"go.mod", "module sample\n"},
		{"README.md", "# Sample\n\n## License\n"},
	})
}

func writeCode(dir, line string) error {
	body := codeFile(line)
	for i := range widePackages {
		files := make([]textFile, wideFilesPerPackage)
		for j := range files {
			files[j] = textFile{fmt.Sprintf("src/pkg%02d/file%04d.go", i, j), body}
		}
		if err := writeFiles(dir, files); err != nil {
			return err
		}
	}
	if err := writeFiles(dir, []textFile{{"README.md", "# Sample\n"}}); err != nil {
		return err
	}
	return exec.Command("git", "-C", dir, "init", "-q").Run()
}

func writeFiles(dir string, files []textFile) error {
	for _, file := range files {
		full := filepath.Join(dir, filepath.FromSlash(file.path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(file.text), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func cleanConfigs(dir string) error {
	for _, name := range []string{"canon.toml", ".canon", ".alint.yml", "sgconfig.yml", "sgrules"} {
		if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}

func countFiles(dir string) (int, error) {
	count := 0
	err := filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && entry.Name() == ".git" {
			return filepath.SkipDir
		}
		if entry.Type().IsRegular() {
			count++
		}
		return nil
	})
	return count, err
}

func runIn(dir string, command []string) (text []byte, code int, err error) {
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Dir = dir
	text, err = cmd.CombinedOutput()
	return text, cmd.ProcessState.ExitCode(), err
}

func hyperfine(dir, scratch string, runs int, commands [][]string) ([]byte, error) {
	file := filepath.Join(scratch, "times.json")
	args := []string{"--shell=none", "--output=pipe", "--ignore-failure", "--style=basic", "--warmup=1", "--runs", strconv.Itoa(runs), "--export-json", file}
	for _, command := range commands {
		args = append(args, quoted(command))
	}
	cmd := exec.Command("hyperfine", args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("running hyperfine: %w", err)
	}
	return os.ReadFile(file)
}

func peak(dir, scratch, gnuTime string, command []string) ([]byte, error) {
	file := filepath.Join(scratch, "rss.txt")
	args := append([]string{gnuTime, "-q", "-o", file, "-f", "%M", "--"}, command...)
	if _, code, err := runIn(dir, args); err != nil && code != 1 {
		return nil, err
	}
	return os.ReadFile(file)
}

func versionText(program string) ([]byte, error) {
	return exec.Command(program, "--version").Output()
}

func nameCommit(commit string) ([]byte, error) {
	return exec.Command("git", "describe", "--tags", "--always", commit).Output()
}

func fillCharts(dir string) error {
	text, err := os.ReadFile("results.json")
	if err != nil {
		return err
	}
	out, err := decode(text)
	if err != nil {
		return err
	}
	cpuinfo, err := os.ReadFile("/proc/cpuinfo")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	charts, err := os.ReadFile("charts.json")
	if err != nil {
		return err
	}
	charts, err = fill(charts, out, time.Now().Format(time.DateOnly), processor(string(cpuinfo))+", "+out.Platform+" "+out.Arch)
	if err != nil {
		return err
	}
	if err := os.WriteFile("charts.json", charts, 0o644); err != nil {
		return err
	}
	return writeForStave(dir, out)
}

func writeForStave(dir string, out results) error {
	times, err := timesOf(out)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "times.json"), times, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "peaks.txt"), []byte(peaksOf(out)), 0o644)
}

func checkKeep(dir string) error {
	if _, err := os.Lstat(dir); err == nil {
		return fmt.Errorf("--keep folder %s exists", dir)
	}
	return nil
}

func keepTree(src, dst string) error {
	if err := checkKeep(dst); err != nil {
		return err
	}
	return exec.Command("cp", "-a", src, dst).Run()
}
