package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"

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
		info, err := os.Stat(target)
		if err != nil {
			fmt.Fprintf(stderr, "mdfmt: %v\n", err)
			exit = 2
			continue
		}
		visit := func(name string, src, dst []byte) {
			changed, err := emit(name, src, dst, opts, stdout)
			if err != nil {
				fmt.Fprintf(stderr, "mdfmt: %v\n", err)
				exit = 2
				return
			}
			if changed {
				changedAny = true
			}
		}
		if !info.IsDir() {
			// An explicit file argument is formatted regardless of extension.
			changed, err := process(target, nil, formatter, opts, stdout)
			if err != nil {
				fmt.Fprintf(stderr, "mdfmt: %v\n", err)
				exit = 2
			} else if changed {
				changedAny = true
			}
			continue
		}
		err = formatter.Walk(os.DirFS(target), ".", mdfmt.WalkOptions{Excludes: opts.excludes}, func(file mdfmt.File) error {
			visit(filepath.Join(target, filepath.FromSlash(file.Path)), file.Src, file.Dst)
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
// non-nil, and applies the active modes. It reports whether the formatted
// result differs from the input.
func process(filename string, in io.Reader, formatter *mdfmt.Formatter, opts options, out io.Writer) (bool, error) {
	var src []byte
	if in == nil {
		var err error
		if src, err = os.ReadFile(filename); err != nil {
			return false, err
		}
	} else {
		var err error
		if src, err = io.ReadAll(in); err != nil {
			return false, err
		}
	}
	dst, err := formatter.FormatBytes(src)
	if err != nil {
		return false, err
	}
	return emit(filename, src, dst, opts, out)
}

// emit applies the active modes to an already-formatted document. When no
// listing, diffing, or writing mode is active (and check is unset) the
// formatted document is written to out, even when unchanged, so stdout
// mirrors gofmt and is safe to use from an editor's formatprg.
func emit(filename string, src, dst []byte, opts options, out io.Writer) (bool, error) {
	changed := !bytes.Equal(src, dst)

	if opts.list && changed {
		fmt.Fprintln(out, filename)
	}
	if opts.diff && changed {
		if _, err := out.Write(unifiedDiff(filename, src, filename, dst)); err != nil {
			return changed, err
		}
	}
	if opts.write && changed {
		info, err := os.Stat(filename)
		if err != nil {
			return changed, err
		}
		return changed, os.WriteFile(filename, dst, info.Mode().Perm())
	}
	if !opts.list && !opts.check && !opts.write && !opts.diff {
		if _, err := out.Write(dst); err != nil {
			return changed, err
		}
	}
	return changed, nil
}
