// Package format implements the mdfmt formatting engine: prose is reflowed to
// a configurable width, tables are aligned, and lists/blockquotes/emphasis are
// normalized. Formatting is idempotent and preserves document semantics.
//
// It is the implementation behind the public github.com/hoskeri/mdfmt API.
package format

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"

	"github.com/hoskeri/mdfmt/pkg/internal/mdrender"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
)

// DefaultWidth is the default prose wrap width.
const DefaultWidth = 80

// DefaultMaxInputBytes is the default maximum size of a single document. It
// bounds memory use and rejects inputs that are almost certainly not
// Markdown.
const DefaultMaxInputBytes = 10 << 20 // 10 MiB

var (
	// ErrTooLarge is returned when an input exceeds the configured size
	// limit. Use errors.Is to test for it.
	ErrTooLarge = errors.New("input too large")

	// ErrNotText is returned when an input does not look like text (it
	// contains a NUL byte or is not valid UTF-8). Formatting arbitrary binary
	// data would silently corrupt it, so it is refused. Use errors.Is to test
	// for it.
	ErrNotText = errors.New("input is not text")
)

// Formatter holds formatting configuration.
type Formatter struct {
	// LineWidth is the target width for reflowing prose. Values <= 0 disable
	// reflow (structural formatting still applies).
	LineWidth int

	// MaxInputBytes bounds the size of a single document in bytes. Zero uses
	// DefaultMaxInputBytes; a negative value disables the limit.
	MaxInputBytes int
}

// New creates a Formatter that reflows prose to lineWidth.
func New(lineWidth int) *Formatter {
	return &Formatter{LineWidth: lineWidth}
}

// Format reads Markdown from r and writes the formatted result to w.
//
// A leading YAML ("---") or TOML ("+++") front matter block is preserved
// verbatim. Everything else is parsed and re-rendered.
func (f *Formatter) Format(r io.Reader, w io.Writer) error {
	src, err := f.readInput(r)
	if err != nil {
		return err
	}

	fm, body, hasFM := splitFrontMatter(src)
	out, err := f.formatBody(body)
	if err != nil {
		return err
	}

	var buf bytes.Buffer
	if hasFM {
		buf.Write(fm)
		if !bytes.HasSuffix(fm, []byte("\n")) {
			buf.WriteByte('\n')
		}
		if len(bytes.TrimSpace(out)) > 0 {
			buf.WriteByte('\n')
		}
	}
	buf.Write(out)

	if _, err := w.Write(buf.Bytes()); err != nil {
		return fmt.Errorf("write error: %w", err)
	}
	return nil
}

// FormatBytes formats src and returns the result. It is a convenience
// wrapper around Format for callers that already hold the document in memory.
func (f *Formatter) FormatBytes(src []byte) ([]byte, error) {
	var buf bytes.Buffer
	if err := f.Format(bytes.NewReader(src), &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// readInput reads a document from r, enforcing the size limit and rejecting
// inputs that do not look like text.
func (f *Formatter) readInput(r io.Reader) ([]byte, error) {
	limit := f.MaxInputBytes
	if limit == 0 {
		limit = DefaultMaxInputBytes
	}
	var reader io.Reader = r
	// limit+1 lets us detect an over-limit input without reading it all. Skip
	// the extra byte for absurdly large limits where +1 could overflow.
	if limit > 0 && limit < 1<<62 {
		reader = io.LimitReader(r, int64(limit)+1)
	}
	src, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("read error: %w", err)
	}
	if limit > 0 && len(src) > limit {
		return nil, fmt.Errorf("%w: limit is %d bytes", ErrTooLarge, limit)
	}
	if err := checkText(src); err != nil {
		return nil, err
	}
	return src, nil
}

// checkText rejects inputs that are not plausibly UTF-8 text. A NUL byte is
// the classic binary marker; invalid UTF-8 catches most other non-text data.
func checkText(src []byte) error {
	if bytes.IndexByte(src, 0) >= 0 {
		return fmt.Errorf("%w: contains a NUL byte", ErrNotText)
	}
	if !utf8.Valid(src) {
		return fmt.Errorf("%w: not valid UTF-8", ErrNotText)
	}
	return nil
}

func (f *Formatter) formatBody(src []byte) ([]byte, error) {
	if len(bytes.TrimSpace(src)) == 0 {
		return nil, nil
	}

	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(parser.WithAttribute()),
		goldmark.WithRenderer(mdrender.NewRenderer(
			mdrender.WithLineWidth(f.LineWidth),
		)),
	)

	var buf bytes.Buffer
	if err := md.Convert(src, &buf); err != nil {
		return nil, fmt.Errorf("format: %w", err)
	}
	return buf.Bytes(), nil
}
