# lintmd

`lintmd` is a deterministic Markdown formatter that makes documents
human-readable: it reflows prose to a line width, aligns tables, and
normalizes lists, blockquotes, emphasis, and code.

It is designed to be **safe to run repeatedly**: formatting is idempotent and
does not change a document's meaning.

## Usage

```
lintmd [FLAGS] [PATH...]
```

* Reads stdin and writes stdout when no path is given.
* Walks each path recursively and formats `*.md` files.
* `-w, --width N` — target prose width (default 80; `0` disables reflow).
* `-i, --in-place` — rewrite files in place (not allowed with stdin).

```
lintmd README.md
lintmd -w 100 -i docs/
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
  comparing (see `lintmd_test.go`).
* **No dropped content.** Constructs the renderer does not understand cause a
  returned error rather than silent data loss.

Known limitations are tracked in [docs/UPSTREAM.md](docs/UPSTREAM.md).

## Architecture

* `lintmd.go` — public `Formatter` API and pipeline (front matter split →
  goldmark parse → Markdown render).
* `frontmatter.go` — YAML/TOML front matter detection and verbatim preservation.
* `internal/mdrender` — forked and extended Markdown renderer. Derived from
  [`Kunde21/markdownfmt/v3`](https://github.com/Kunde21/markdownfmt) (MIT); see
  `internal/mdrender/LICENSE`.
* `cmd/lintmd` — command-line interface.

The renderer sits on a goldmark parser (GFM extensions) and adds a
width-aware reflow writer plus the fixes listed in `docs/UPSTREAM.md`.

## Development

```
go test ./...
go vet ./...
```
