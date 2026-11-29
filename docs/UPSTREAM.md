# Upstream bug log

`pkg/internal/mdrender` is forked from
[`github.com/Kunde21/markdownfmt/v3`](https://github.com/Kunde21/markdownfmt)
(v3.1.0, MIT). This file tracks concrete bugs found in that version while
validating mdfmt against a 4000-file real-world Markdown corpus. Each entry
has a minimal input and the corrected output; they are good candidates for
upstream pull requests.

Legend: **fixed locally** = the behavior is corrected in
`pkg/internal/mdrender`; **open** = still differs and is documented as a known
limitation.

## 1. Code spans corrupt content (fixed locally)

Fence length is not computed from the content, and internal whitespace is
collapsed by `writeClean`.

```
in : a `` b ` c `` d
out: a `b ` c` d          # content lost
in : a `x  y` b
out: a `x y` b            # spaces collapsed
```

Fix: gather the raw span content, emit a fence one longer than the longest
backtick run, preserve whitespace, and space-pad content that begins/ends with
a backtick or with spaces (CommonMark strips one surrounding space otherwise).

## 2. Fenced code blocks terminate early (fixed locally)

A fixed ```` ``` ```` fence is used even when the code content itself contains a
fence, e.g. an indented example documenting a fenced block.

```
in :     ```go
         x
         ```
out: ```go        # closing fence of the example is read as the real one
     x
     ```
```

Fix: choose a fence at least three backticks and longer than any backtick run
in the content.

## 3. Ordered lists starting at 0 become 1 (fixed locally)

```go
cnt := 1
if parList.Start != 0 { cnt = parList.Start }   // 0 is indistinguishable from "unset"
```

`Start` is authoritative for ordered lists: goldmark sets it from the marker
(so `1.` -> 1, `0.` -> 0).

```
in : 0. zero
out: 1. zero   # wrong
```

## 4. Table cells do not escape `|` (fixed locally)

GFM requires literal pipes in cells to be escaped even inside code spans.
markdownfmt writes the rendered cell verbatim, so a pipe splits the cell and
the table becomes malformed on the next parse.

```
in : | option | type |
     |---|---|
     | `[][]byte \| []string` | x |
out: | option | type |
     |---|---|
     | `[][]byte | []string` | x |   # extra column
```

Fix: escape unescaped `|` in every rendered cell.

## 5. `LinkReferenceDefinition` is an unknown node (fixed locally)

With a goldmark new enough to emit `*ast.LinkReferenceDefinition`, the
renderer's `default` branch aborts with
`detected unexpected tree type LinkReferenceDefinition`. Because callers often
fall back to the source, the failure can be silent. Reference links are already
inlined by the `Link`/`Image` cases, so the definition should be dropped.

## 6. Tight-list block separation (fixed locally)

Two related problems:

* A paragraph (`TextBlock`) following a fenced code block inside a tight list
  item received no separator, gluing the closing fence and the text
  (` ```See more. `).
* Blocks inside a tight list item were separated with a blank line, making the
  list loose and adding `<p>` wrappers.

Fix: include `TextBlock` in block separation and emit a single newline (not a
blank line) between blocks of a tight list item.

## 7. Autolinks are not round-trip stable (fixed locally)

Stripping the angle brackets relies on GFM linkify re-creating the link, which
does not always happen:

* `<a@b.com>` -> `a@b.com` (bare email is not re-linkified).
* `<mailto:a@b.com>` -> `mailto:a@b.com` (scheme-less on reparse).
* Scheme-less `www.example.com` must stay bare, because `<www.example.com>` is
  not a valid autolink.

Fix: bracket email autolinks and URLs whose label contains `:`; leave
scheme-less linkify URLs bare.

## 8. Nested emphasis flips strong/em order (fixed locally)

`**_x_**` parses as `<strong><em>x</em></strong>`, but concatenating the
tokens yields `***x***`, which reparses as `<em><strong>x</strong></em>`.

Fix: inside another emphasis node, use `_`/`__` delimiters so the nesting order
is unambiguous.

## Open / known limitations

These remain and are documented rather than fixed:

* **GFM linkify is context-sensitive around emphasis.** `__...a@b.com__.`
  is plain text, but normalizing the delimiters to `**...a@b.com**.` lets
  linkify turn the address into a link on the next run. Affects 2/4000 files.
* **Empty table cells get column alignment styles** that the original lacked,
  because padding short rows to the full column count changes the HTML
  (`<td style="text-align:left"></td>` vs `<td></td>`). Cosmetic.
* **A space before `<br>`** is dropped when a hard break is rewritten as a
  trailing backslash. Visually identical; the HTML string differs.
* **HTML attribute order** for heading attributes is normalized (`id` first),
  which differs from goldmark's source order. HTML attributes are unordered.
* **Front matter** is not understood by the renderer; mdfmt preserves it
  verbatim outside the parse/render pipeline.
