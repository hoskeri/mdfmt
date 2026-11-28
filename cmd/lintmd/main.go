package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/hoskeri/lintmd"
	"github.com/spf13/pflag"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run executes lintmd with the given arguments and streams, returning a process
// exit code. It follows gofmt's mode conventions: by default the formatted
// result is written to stdout, -l lists files that differ, and -w rewrites
// files in place. The two modes may be combined.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := pflag.NewFlagSet("lintmd", pflag.ContinueOnError)
	fs.SetOutput(stderr)

	width := fs.Int("width", 80, "Line width limit for word wrapping paragraphs (0 disables reflow)")
	list := fs.BoolP("list", "l", false, "list files whose formatting differs from lintmd's")
	write := fs.BoolP("write", "w", false, "write result to (source) file instead of stdout")

	fs.Usage = func() {
		fmt.Fprintf(stderr, "usage: lintmd [flags] [path ...]\n\nFlags:\n")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if err == pflag.ErrHelp {
			return 0
		}
		fmt.Fprintln(stderr, err)
		return 2
	}

	formatter := lintmd.New(*width)
	paths := fs.Args()

	if len(paths) == 0 {
		if *write {
			fmt.Fprintln(stderr, "error: cannot use -w with standard input")
			return 2
		}
		if err := process("<standard input>", stdin, formatter, *list, false, stdout); err != nil {
			fmt.Fprintf(stderr, "lintmd: %v\n", err)
			return 2
		}
		return 0
	}

	exit := 0
	for _, target := range paths {
		err := filepath.WalkDir(target, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if isHidden(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			// Explicit file arguments are always processed; files discovered
			// while walking a directory must be Markdown.
			if path != target && !isMarkdown(path) {
				return nil
			}
			return process(path, nil, formatter, *list, *write, stdout)
		})
		if err != nil {
			fmt.Fprintf(stderr, "lintmd: %v\n", err)
			exit = 2
		}
	}
	return exit
}

// process formats a single document, reading from filename unless in is
// non-nil. When list is set the file's name is printed if its formatting
// differs; when write is set the file is rewritten in place. If neither is set
// the formatted document is written to out.
func process(filename string, in io.Reader, formatter *lintmd.Formatter, list, write bool, out io.Writer) error {
	var src []byte
	var perm os.FileMode

	if in == nil {
		info, err := os.Stat(filename)
		if err != nil {
			return err
		}
		perm = info.Mode().Perm()
		if src, err = os.ReadFile(filename); err != nil {
			return err
		}
	} else {
		var err error
		if src, err = io.ReadAll(in); err != nil {
			return err
		}
	}

	var buf bytes.Buffer
	if err := formatter.Format(bytes.NewReader(src), &buf); err != nil {
		return err
	}
	formatted := buf.Bytes()

	if bytes.Equal(src, formatted) {
		return nil
	}

	if list {
		fmt.Fprintln(out, filename)
	}
	if write {
		return os.WriteFile(filename, formatted, perm)
	}
	if !list {
		_, err := out.Write(formatted)
		return err
	}
	return nil
}

func isHidden(name string) bool {
	return name != "." && strings.HasPrefix(name, ".")
}

func isMarkdown(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".md")
}
