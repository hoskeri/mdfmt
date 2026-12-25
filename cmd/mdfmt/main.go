package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/hoskeri/mdfmt"
	"github.com/spf13/pflag"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// options holds the resolved command-line mode.
type options struct {
	list     bool
	write    bool
	check    bool
	diff     bool
	excludes []string
}

// run executes mdfmt with the given arguments and streams, returning a process
// exit code. It follows gofmt's mode conventions: by default the formatted
// result is written to stdout, -l lists files that differ, and -w rewrites
// files in place. The modes may be combined.
//
// --check additionally makes the process exit with status 1 when any file
// would change, which is the conventional CI mode. --diff prints a unified
// diff for each changed file.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := pflag.NewFlagSet("mdfmt", pflag.ContinueOnError)
	fs.SetOutput(stderr)

	width := fs.Int("width", 80, "Line width limit for word wrapping paragraphs (0 disables reflow)")
	maxSize := fs.Int("max-size", mdfmt.DefaultMaxInputBytes, "maximum input size in bytes; a negative value disables the limit")
	list := fs.BoolP("list", "l", false, "list files whose formatting differs from mdfmt's")
	write := fs.BoolP("write", "w", false, "write result to (source) file instead of stdout")
	check := fs.Bool("check", false, "exit with status 1 if any file needs reformatting; does not write")
	diffFlag := fs.Bool("diff", false, "print a unified diff for each file that needs reformatting")
	exclude := fs.StringArray("exclude", nil, "glob to skip during directory walks; matches the base name or the path relative to the walk root (repeatable)")

	fs.Usage = func() {
		fmt.Fprintf(stderr, "usage: mdfmt [flags] [path ...]\n\nFlags:\n")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if err == pflag.ErrHelp {
			return 0
		}
		fmt.Fprintln(stderr, err)
		return 2
	}

	opts := options{
		list:     *list,
		write:    *write,
		check:    *check,
		diff:     *diffFlag,
		excludes: *exclude,
	}
	formatter := mdfmt.New(*width)
	formatter.MaxInputBytes = *maxSize
	paths := fs.Args()

	if len(paths) == 0 {
		if opts.write {
			fmt.Fprintln(stderr, "error: cannot use -w with standard input")
			return 2
		}
		changed, err := process("<standard input>", stdin, formatter, opts, stdout)
		if err != nil {
			fmt.Fprintf(stderr, "mdfmt: %v\n", err)
			return 2
		}
		if opts.check && changed {
			return 1
		}
		return 0
	}

	exit := 0
	changedAny := false
	for _, target := range paths {
		root := target
		err := filepath.WalkDir(target, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if skipDir(root, p, d.Name(), opts.excludes) {
					return filepath.SkipDir
				}
				return nil
			}
			// Explicit file arguments are always processed; files discovered
			// while walking a directory must be Markdown and not excluded.
			if p != target && !isMarkdown(p) {
				return nil
			}
			if p != target && excludedPath(root, p, d.Name(), opts.excludes) {
				return nil
			}
			changed, err := process(p, nil, formatter, opts, stdout)
			if err != nil {
				return err
			}
			if changed {
				changedAny = true
			}
			return nil
		})
		if err != nil {
			fmt.Fprintf(stderr, "mdfmt: %v\n", err)
			exit = 2
		}
	}
	if exit != 0 {
		return exit
	}
	if opts.check && changedAny {
		return 1
	}
	return 0
}

// process formats a single document, reading from filename unless in is
// non-nil. It reports whether the formatted result differs from the input.
//
// Depending on opts it may list the filename, print a unified diff, rewrite
// the file in place, or (only when none of those modes is active and check is
// unset) write the formatted document to out. The formatted document is
// written even when it is unchanged, so stdout mirrors gofmt and is safe to
// use from an editor's formatprg.
func process(filename string, in io.Reader, formatter *mdfmt.Formatter, opts options, out io.Writer) (bool, error) {
	var src []byte
	var perm os.FileMode

	if in == nil {
		info, err := os.Stat(filename)
		if err != nil {
			return false, err
		}
		perm = info.Mode().Perm()
		if src, err = os.ReadFile(filename); err != nil {
			return false, err
		}
	} else {
		var err error
		if src, err = io.ReadAll(in); err != nil {
			return false, err
		}
	}

	var buf bytes.Buffer
	if err := formatter.Format(bytes.NewReader(src), &buf); err != nil {
		return false, err
	}
	formatted := buf.Bytes()
	changed := !bytes.Equal(src, formatted)

	if opts.list && changed {
		fmt.Fprintln(out, filename)
	}
	if opts.diff && changed {
		if _, err := out.Write(unifiedDiff(filename, src, filename, formatted)); err != nil {
			return changed, err
		}
	}
	if opts.write && changed {
		return changed, os.WriteFile(filename, formatted, perm)
	}
	if !opts.list && !opts.check && !opts.write && !opts.diff {
		if _, err := out.Write(formatted); err != nil {
			return changed, err
		}
	}
	return changed, nil
}

func isHidden(name string) bool {
	return name != "." && strings.HasPrefix(name, ".")
}

func isMarkdown(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".md")
}

// defaultSkipDirs are conventional dependency directories whose Markdown is
// not the user's to format.
var defaultSkipDirs = map[string]bool{
	"node_modules": true,
	"vendor":       true,
}

// skipDir reports whether a directory discovered during a walk should not be
// descended into.
func skipDir(root, p, name string, excludes []string) bool {
	if isHidden(name) || defaultSkipDirs[name] {
		return true
	}
	return matchAny(root, p, name, excludes)
}

// excludedPath reports whether a file discovered during a walk should be
// skipped.
func excludedPath(root, p, name string, excludes []string) bool {
	return matchAny(root, p, name, excludes)
}

// matchAny reports whether any exclude glob matches either the entry's base
// name or its slash-separated path relative to the walk root. Patterns
// containing a slash are matched against the relative path; all patterns are
// also matched against the base name.
func matchAny(root, p, name string, excludes []string) bool {
	if len(excludes) == 0 {
		return false
	}
	rel := name
	if r, err := filepath.Rel(root, p); err == nil {
		rel = filepath.ToSlash(r)
	}
	for _, pattern := range excludes {
		if ok, _ := path.Match(pattern, name); ok {
			return true
		}
		if strings.ContainsRune(pattern, '/') {
			if ok, _ := path.Match(pattern, rel); ok {
				return true
			}
		}
	}
	return false
}
