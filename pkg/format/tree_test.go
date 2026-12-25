package format

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"
)

func TestWalkFormatsMarkdown(t *testing.T) {
	fsys := fstest.MapFS{
		"a.md":              {Data: []byte("#  a\n")},
		"sub/b.md":          {Data: []byte("#  b\n")},
		"sub/c.txt":         {Data: []byte("#  c\n")},
		".hidden/d.md":      {Data: []byte("#  d\n")},
		"node_modules/e.md": {Data: []byte("#  e\n")},
		"vendor/f.md":       {Data: []byte("#  f\n")},
	}

	var got []string
	err := New(80).Walk(fsys, ".", WalkOptions{}, func(file File) error {
		if !file.Changed() {
			t.Errorf("%s: expected a change, got unchanged", file.Path)
		}
		if string(file.Dst) != "# "+string(file.Src[3:]) {
			t.Errorf("%s: Dst = %q", file.Path, file.Dst)
		}
		got = append(got, file.Path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.md", "sub/b.md"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("visited %v, want %v", got, want)
	}
}

func TestWalkExcludes(t *testing.T) {
	fsys := fstest.MapFS{
		"keep.md":      {Data: []byte("#  keep\n")},
		"skip.md":      {Data: []byte("#  skip\n")},
		"docs/drop.md": {Data: []byte("#  drop\n")},
		"docs/keep.md": {Data: []byte("#  keep\n")},
	}

	var got []string
	err := New(80).Walk(fsys, ".", WalkOptions{Excludes: []string{"skip.md", "docs/drop.md"}}, func(file File) error {
		got = append(got, file.Path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"docs/keep.md", "keep.md"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("visited %v, want %v", got, want)
	}
}

func TestWalkDoesNotWrite(t *testing.T) {
	fsys := fstest.MapFS{"a.md": {Data: []byte("#  a\n")}}
	if err := New(80).Walk(fsys, ".", WalkOptions{}, func(File) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if got := string(fsys["a.md"].Data); got != "#  a\n" {
		t.Fatalf("Walk modified the filesystem: %q", got)
	}
}

func TestFormatTreeWrite(t *testing.T) {
	dir := t.TempDir()
	mustWrite := func(name, data string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("a.md", "#  a\n")
	mustWrite("clean.md", "# clean\n")
	mustWrite("node_modules/dep.md", "#  dep\n")

	changed, err := New(80).FormatTree(dir, TreeOptions{Write: true})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.md"}; !reflect.DeepEqual(changed, want) {
		t.Fatalf("changed = %v, want %v", changed, want)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "a.md")); string(got) != "# a\n" {
		t.Fatalf("a.md = %q, want formatted", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "node_modules/dep.md")); string(got) != "#  dep\n" {
		t.Fatalf("node_modules/dep.md was modified: %q", got)
	}
}

func TestFormatTreeNoWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.md")
	if err := os.WriteFile(path, []byte("#  a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := New(80).FormatTree(dir, TreeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.md"}; !reflect.DeepEqual(changed, want) {
		t.Fatalf("changed = %v, want %v", changed, want)
	}
	if got, _ := os.ReadFile(path); string(got) != "#  a\n" {
		t.Fatalf("a.md was modified without Write: %q", got)
	}
}
