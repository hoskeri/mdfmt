# mdfmt

`mdfmt` is a deterministic Markdown formatter that makes documents
human-readable: it reflows prose to a line width, aligns tables, and
normalizes lists, blockquotes, emphasis, and code.

It is designed to be **safe to run repeatedly**: formatting is idempotent and
does not change a document's meaning.

## Usage

```
mdfmt [FLAGS] [PATH...]
```

* Reads stdin and writes the formatted result to stdout when no path is
  given.
* Walks each path recursively and formats `*.md` files. A file named directly
  is formatted regardless of extension.
* `--width N` — target prose width (default 80; `0` disables reflow).
* `-l, --list` — list files whose formatting differs; does not write.
* `-w, --write` — rewrite files in place instead of printing to stdout (not
  allowed with stdin).
* `-l` and `-w` may be combined, and `-h`/`--help` prints usage.

By default the formatted document is written to stdout. The modes mirror
`gofmt`.

```
mdfmt README.md
mdfmt --width 100 -w docs/
mdfmt -l .            # list files that need formatting
```

## What it does

* Reflows paragraph, list-item, and blockquote prose to the configured width,
  using display-width accounting (CJK/emoji aware).
* Aligns and pads GFM tables by column width.
* Normalizes headings, list markers/indentation, ordered numbering, task
  lists, blockquotes, thematic breaks, emphasis, and code fences.
* Inlines reference links and images; drops the now-dead definitions.
* Preserves a leading YAML (`---`) or TOML (`+++`) front matter block verbatim.
* Leaves code blocks, raw HTML, link destinations, and tables untouched by
  reflow.

## Guarantees

* **Idempotent.** `format(format(x)) == format(x)`.
* **Semantics preserving.** The rendered meaning is unchanged for the GFM
  feature set. This is checked by rendering input and output to HTML and
  comparing (see `pkg/format/format_test.go`).
* **No dropped content.** Constructs the renderer does not understand cause a
  returned error rather than silent data loss.

Known limitations are tracked in [docs/UPSTREAM.md](docs/UPSTREAM.md).

## Architecture

* `mdfmt.go` — stable public interface (`Formatter`, `New`, `DefaultWidth`).
* `pkg/format` — formatting engine: front matter split → goldmark parse →
  Markdown render. `format.go` holds the pipeline; `frontmatter.go` handles
  YAML/TOML front matter detection and verbatim preservation.
* `pkg/internal/mdrender` — forked and extended Markdown renderer. Derived from
  [`Kunde21/markdownfmt/v3`](https://github.com/Kunde21/markdownfmt) (MIT); see
  `pkg/internal/mdrender/LICENSE`.
* `cmd/mdfmt` — command-line interface.

The renderer sits on a goldmark parser (GFM extensions) and adds a
width-aware reflow writer plus the fixes listed in `docs/UPSTREAM.md`.

## Development

```
go test ./...
go vet ./...
```
