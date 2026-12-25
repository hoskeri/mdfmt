package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoskeri/mdfmt"
)

const dirty = "#  Heading\n\n*  a\n*  b\n"

func formatted(t *testing.T, in string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := mdfmt.New(80).Format(strings.NewReader(in), &buf); err != nil {
		t.Fatalf("Format(%q) error: %v", in, err)
	}
	return buf.String()
}

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func call(args []string, stdin string) (code int, stdout, stderr string) {
	var out, errBuf bytes.Buffer
	code = run(args, strings.NewReader(stdin), &out, &errBuf)
	return code, out.String(), errBuf.String()
}

func TestList(t *testing.T) {
	dir := t.TempDir()
	dirtyPath := writeFile(t, dir, "dirty.md", dirty)
	cleanPath := writeFile(t, dir, "clean.md", formatted(t, dirty))

	code, stdout, stderr := call([]string{"-l", dir}, "")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if stdout != dirtyPath+"\n" {
		t.Fatalf("stdout = %q, want %q", stdout, dirtyPath+"\n")
	}

	// Listing must not modify the file.
	got, err := os.ReadFile(dirtyPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != dirty {
		t.Fatalf("dirty.md was modified: %q", got)
	}
	if _, err := os.Stat(cleanPath); err != nil {
		t.Fatal(err)
	}
}

func TestListCleanProducesNoOutput(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "clean.md", formatted(t, dirty))

	code, stdout, stderr := call([]string{"-l", dir}, "")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "doc.md", dirty)

	code, stdout, stderr := call([]string{"-w", path}, "")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := formatted(t, dirty); string(got) != want {
		t.Fatalf("file = %q, want %q", got, want)
	}
}

func TestListAndWrite(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "doc.md", dirty)

	code, stdout, stderr := call([]string{"-l", "-w", path}, "")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if stdout != path+"\n" {
		t.Fatalf("stdout = %q, want %q", stdout, path+"\n")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := formatted(t, dirty); string(got) != want {
		t.Fatalf("file = %q, want %q", got, want)
	}
}

func TestDefaultWritesToStdout(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "doc.md", dirty)

	code, stdout, stderr := call([]string{path}, "")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if want := formatted(t, dirty); stdout != want {
		t.Fatalf("stdout = %q, want %q", stdout, want)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != dirty {
		t.Fatalf("file was modified: %q", got)
	}
}

func TestWriteStdinRejected(t *testing.T) {
	code, _, stderr := call([]string{"-w"}, dirty)
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(stderr, "cannot use -w with standard input") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestListStdin(t *testing.T) {
	code, stdout, stderr := call([]string{"-l"}, dirty)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if stdout != "<standard input>\n" {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestStdinDefault(t *testing.T) {
	code, stdout, stderr := call(nil, dirty)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if want := formatted(t, dirty); stdout != want {
		t.Fatalf("stdout = %q, want %q", stdout, want)
	}
}

func TestExplicitNonMarkdownFileIsProcessed(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "notes.txt", dirty)

	code, stdout, stderr := call([]string{path}, "")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if want := formatted(t, dirty); stdout != want {
		t.Fatalf("stdout = %q, want %q", stdout, want)
	}
}

func TestUnknownFlag(t *testing.T) {
	code, _, stderr := call([]string{"--bogus"}, "")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if stderr == "" {
		t.Fatal("expected an error message on stderr")
	}
}

func TestWidthFlag(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "doc.md", "one two three four five six seven eight nine ten\n")

	code, stdout, stderr := call([]string{"--width", "12", path}, "")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	var buf bytes.Buffer
	if err := mdfmt.New(12).Format(strings.NewReader("one two three four five six seven eight nine ten\n"), &buf); err != nil {
		t.Fatal(err)
	}
	if stdout != buf.String() {
		t.Fatalf("stdout = %q, want %q", stdout, buf.String())
	}
}

func TestStdinCleanStillOutputs(t *testing.T) {
	// Editors call mdfmt as formatprg; an already-formatted buffer must still
	// be echoed, not replaced with nothing.
	clean := formatted(t, dirty)
	code, stdout, stderr := call(nil, clean)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if stdout != clean {
		t.Fatalf("stdout = %q, want %q", stdout, clean)
	}
}

func TestDefaultCleanFileStillOutputs(t *testing.T) {
	dir := t.TempDir()
	clean := formatted(t, dirty)
	path := writeFile(t, dir, "clean.md", clean)

	code, stdout, stderr := call([]string{path}, "")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if stdout != clean {
		t.Fatalf("stdout = %q, want %q", stdout, clean)
	}
}

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	dirtyPath := writeFile(t, dir, "dirty.md", dirty)

	code, stdout, stderr := call([]string{"--check", dir}, "")
	if code != 1 {
		t.Fatalf("exit = %d, want 1 (stderr: %s)", code, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
	// --check must not modify the file.
	if got, err := os.ReadFile(dirtyPath); err != nil || string(got) != dirty {
		t.Fatalf("dirty.md was modified: %q (err %v)", got, err)
	}

	// A tree that is already formatted passes.
	cleanDir := t.TempDir()
	writeFile(t, cleanDir, "clean.md", formatted(t, dirty))
	if code, _, stderr := call([]string{"--check", cleanDir}, ""); code != 0 {
		t.Fatalf("clean exit = %d, want 0 (stderr: %s)", code, stderr)
	}
}

func TestCheckWithList(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "dirty.md", dirty)

	code, stdout, stderr := call([]string{"--check", "-l", dir}, "")
	if code != 1 {
		t.Fatalf("exit = %d, want 1 (stderr: %s)", code, stderr)
	}
	if stdout != path+"\n" {
		t.Fatalf("stdout = %q, want %q", stdout, path+"\n")
	}
}

func TestCheckStdin(t *testing.T) {
	if code, _, _ := call([]string{"--check"}, dirty); code != 1 {
		t.Fatalf("dirty exit = %d, want 1", code)
	}
	if code, _, _ := call([]string{"--check"}, formatted(t, dirty)); code != 0 {
		t.Fatalf("clean exit = %d, want 0", code)
	}
}

func TestDiff(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "dirty.md", dirty)

	code, stdout, stderr := call([]string{"--diff", path}, "")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	for _, want := range []string{
		"--- " + path,
		"+++ " + path,
		"@@",
		"-#  Heading",
		"+# Heading",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("diff missing %q:\n%s", want, stdout)
		}
	}
}

func TestDefaultsSkipDependencyDirs(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "top.md", dirty)
	nm := filepath.Join(dir, "node_modules")
	if err := os.MkdirAll(nm, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, nm, "dep.md", dirty)

	code, stdout, stderr := call([]string{"-l", dir}, "")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if strings.Contains(stdout, "node_modules") {
		t.Fatalf("node_modules was walked: %q", stdout)
	}
}

func TestExclude(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "keep.md", dirty)
	writeFile(t, dir, "skip.md", dirty)

	code, stdout, stderr := call([]string{"-l", "--exclude", "skip.md", dir}, "")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if !strings.Contains(stdout, "keep.md") {
		t.Fatalf("keep.md missing from %q", stdout)
	}
	if strings.Contains(stdout, "skip.md") {
		t.Fatalf("skip.md was not excluded: %q", stdout)
	}
}

func TestMaxSize(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "doc.md", dirty)

	code, _, stderr := call([]string{"--max-size", "4", path}, "")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(stderr, "too large") {
		t.Fatalf("stderr = %q, want a size-limit error", stderr)
	}
}

func TestBinaryInputRejected(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "doc.md", "text\x00binary\n")

	code, _, stderr := call([]string{path}, "")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(stderr, "not text") {
		t.Fatalf("stderr = %q, want a not-text error", stderr)
	}
}
