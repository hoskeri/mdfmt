package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoskeri/lintmd"
)

const dirty = "#  Heading\n\n*  a\n*  b\n"

func formatted(t *testing.T, in string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := lintmd.New(80).Format(strings.NewReader(in), &buf); err != nil {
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
	if err := lintmd.New(12).Format(strings.NewReader("one two three four five six seven eight nine ten\n"), &buf); err != nil {
		t.Fatal(err)
	}
	if stdout != buf.String() {
		t.Fatalf("stdout = %q, want %q", stdout, buf.String())
	}
}
