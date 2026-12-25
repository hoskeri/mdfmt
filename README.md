# mdfmt

`mdfmt` is a deterministic Markdown formatter that makes documents
human-readable: it reflows prose to a line width, aligns tables, and normalizes
lists, blockquotes, emphasis, and code.

It is designed to be **safe to run repeatedly**: formatting is idempotent and
does not change a document's meaning.

## Usage

```
mdfmt [FLAGS] [PATH...]
```

* Reads stdin and writes the formatted result to stdout when no path is given.
* Walks each path recursively and formats `*.md` files. A file named directly is
  formatted regardless of extension.
* `--width N` — target prose width (default 80; `0` disables reflow).
* `-l, --list` — list files whose formatting differs; does not write.
* `-w, --write` — rewrite files in place instead of printing to stdout (not
  allowed with stdin).
* `--check` — exit with status 1 if any file needs reformatting; does not write.
  This is the conventional CI mode and is quiet unless combined with `-l` or `--diff`.
* `--diff` — print a unified diff for each file that needs reformatting.
* `--exclude GLOB` — skip matching paths while walking a directory. Matches the
  base name, or the path relative to the walk root when the pattern contains a `/`.
  Repeatable.
* `--max-size BYTES` — refuse inputs larger than this (default 10 MiB; a
  negative value disables the limit).
* `-l`, `-w`, `--check`, and `--diff` may be combined, and `-h`/`--help` prints
  usage.

By default the formatted document is written to stdout, even when it is
unchanged; this makes `mdfmt` safe to use as an editor's `formatprg`. The
listing and writing modes mirror `gofmt`. While walking a directory, hidden
directories and the conventional dependency directories `node_modules` and `vendor`
are skipped.

```
mdfmt README.md
mdfmt --width 100 -w docs/
mdfmt -l .                     # list files that need formatting
mdfmt --check --diff .         # CI: show what would change, fail if any
```

## What it does

* Reflows paragraph, list-item, and blockquote prose to the configured width,
  using display-width accounting (CJK/emoji aware).
* Aligns and pads GFM tables by column width.
* Normalizes headings, list markers/indentation, ordered numbering, task lists,
  blockquotes, thematic breaks, emphasis, and code fences.
* Inlines reference links and images; drops the now-dead definitions.
* Preserves a leading YAML (`---`) or TOML (`+++`) front matter block verbatim.
* Leaves code blocks, raw HTML, link destinations, and tables untouched by
  reflow.
* Bounds memory by refusing inputs above `MaxInputBytes` (default 10 MiB) and
  inputs that do not look like text (a NUL byte or invalid UTF-8).

## Guarantees

* **Idempotent.** `format(format(x)) == format(x)`.
* **Semantics preserving.** The rendered meaning is unchanged for the GFM
  feature set. This is checked by rendering input and output to HTML and
  comparing (see `pkg/format/format_test.go`).
* **No dropped content.** Constructs the renderer does not understand cause a
  returned error rather than silent data loss.
* **Bounded input.** Documents larger than `Formatter.MaxInputBytes` and
  non-text data are rejected with `ErrTooLarge` and `ErrNotText` rather than
  read into memory or silently corrupted.

Known limitations are tracked in [docs/UPSTREAM.md](docs/UPSTREAM.md).

## Using as a library

```go
f := mdfmt.New(mdfmt.DefaultWidth)

// Format bytes.
out, err := f.FormatBytes(src)

// Walk a filesystem, skipping hidden files, node_modules/vendor, and any
// excluded globs. Walk never writes; the callback receives the formatted
// bytes.
err = f.Walk(os.DirFS("docs"), ".", mdfmt.WalkOptions{}, func(file mdfmt.File) error {
    if file.Changed() {
        fmt.Println(file.Path)
    }
    return nil
})

// Or format an OS tree, optionally rewriting changed files in place.
changed, err := f.FormatTree("docs", mdfmt.TreeOptions{Write: true})
```

## Architecture

* `mdfmt.go` — stable public interface (`Formatter`, `New`, `DefaultWidth`, `Walk`, `FormatTree`,
  and their option/file types).
* `pkg/format` — formatting engine: front matter split → goldmark parse →
  Markdown render. `format.go` holds the pipeline; `frontmatter.go` handles
  YAML/TOML front matter detection and verbatim preservation; `tree.go` provides `FormatBytes`, `Walk`,
  and `FormatTree`.
* `pkg/internal/mdrender` — forked and extended Markdown renderer. Derived from [`Kunde21/markdownfmt/v3`](https://github.com/Kunde21/markdownfmt)
  (MIT); see `pkg/internal/mdrender/LICENSE`.
* `cmd/mdfmt` — command-line interface.

The renderer sits on a goldmark parser (GFM extensions) and adds a width-aware
reflow writer plus the fixes listed in `docs/UPSTREAM.md`.

## Development

```
go test ./...
go vet ./...
```
