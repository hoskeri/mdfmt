package format

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// File is a single Markdown document visited by Walk.
type File struct {
	// Path is the document's path within the filesystem passed to Walk,
	// relative to the walk root and slash-separated.
	Path string
	// Src is the original document.
	Src []byte
	// Dst is the formatted document.
	Dst []byte
}

// Changed reports whether formatting the document changed it.
func (f File) Changed() bool { return !bytes.Equal(f.Src, f.Dst) }

// WalkFunc is called for every Markdown file visited by Walk. Returning an
// error stops the walk.
type WalkFunc func(File) error

// WalkOptions configures Walk.
type WalkOptions struct {
	// Excludes are glob patterns to skip while walking. A pattern is matched
	// against an entry's base name, and (when it contains a slash) against
	// its slash-separated path relative to the walk root.
	Excludes []string
}

// defaultSkipDirs are conventional dependency directories whose Markdown is
// not the caller's to format.
var defaultSkipDirs = map[string]bool{
	"node_modules": true,
	"vendor":       true,
}

// Walk formats every Markdown file under root in fsys and calls fn for each.
// Walk never writes to fsys; fn decides what to do with the formatted content.
//
// Directory entries whose name begins with a dot, the conventional dependency
// directories node_modules and vendor, and entries matching
// WalkOptions.Excludes are skipped. Hidden files are skipped as well, but a
// root that itself names a hidden or non-Markdown file is still visited.
func (f *Formatter) Walk(fsys fs.FS, root string, opts WalkOptions, fn WalkFunc) error {
	if fn == nil {
		return errors.New("format: nil WalkFunc")
	}
	return fs.WalkDir(fsys, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && skipDir(root, p, d.Name(), opts.Excludes) {
				return fs.SkipDir
			}
			return nil
		}
		if p != root {
			if !isMarkdown(p) || excludedPath(root, p, d.Name(), opts.Excludes) {
				return nil
			}
		}
		src, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		dst, err := f.FormatBytes(src)
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		return fn(File{Path: p, Src: src, Dst: dst})
	})
}

// TreeOptions configures FormatTree.
type TreeOptions struct {
	// Write rewrites changed files in place. When false, only the list of
	// changed paths is returned.
	Write bool
	// Excludes are glob patterns to skip; see WalkOptions.Excludes.
	Excludes []string
}

// FormatTree walks the OS directory tree rooted at root, formats every
// Markdown file, and (when opts.Write is set) rewrites changed files in place.
// It returns the paths that changed, relative to root and slash-separated.
//
// Callers that need the formatted content, or more control over writing, can
// use Walk directly.
func (f *Formatter) FormatTree(root string, opts TreeOptions) ([]string, error) {
	var changed []string
	err := f.Walk(os.DirFS(root), ".", WalkOptions{Excludes: opts.Excludes}, func(file File) error {
		if !file.Changed() {
			return nil
		}
		changed = append(changed, file.Path)
		if !opts.Write {
			return nil
		}
		full := filepath.Join(root, filepath.FromSlash(file.Path))
		info, err := os.Stat(full)
		if err != nil {
			return err
		}
		return os.WriteFile(full, file.Dst, info.Mode().Perm())
	})
	return changed, err
}

// skipDir reports whether a directory discovered during a walk should not be
// descended into.
func skipDir(root, p, name string, excludes []string) bool {
	if isHidden(name) || defaultSkipDirs[name] {
		return true
	}
	return matchAny(name, relPath(root, p), excludes)
}

// excludedPath reports whether a file discovered during a walk should be
// skipped.
func excludedPath(root, p, name string, excludes []string) bool {
	return matchAny(name, relPath(root, p), excludes)
}

// relPath returns p relative to root, falling back to p itself when p is not
// under root. Both are slash-separated fs paths.
func relPath(root, p string) string {
	if root == "." || root == "" {
		return p
	}
	if p == root {
		return "."
	}
	if strings.HasPrefix(p, root+"/") {
		return p[len(root)+1:]
	}
	return p
}

// matchAny reports whether any exclude glob matches either name or rel, the
// entry's slash-separated path relative to the walk root. Patterns containing
// a slash are matched against rel as well as name.
func matchAny(name, rel string, excludes []string) bool {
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

func isHidden(name string) bool {
	return name != "." && strings.HasPrefix(name, ".")
}

func isMarkdown(p string) bool {
	return strings.EqualFold(path.Ext(p), ".md")
}
