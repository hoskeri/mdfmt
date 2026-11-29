// Package format implements the mdfmt formatting engine: prose is reflowed to
// a configurable width, tables are aligned, and lists/blockquotes/emphasis are
// normalized. Formatting is idempotent and preserves document semantics.
//
// It is the implementation behind the public github.com/hoskeri/mdfmt API.
package format

import (
	"bytes"
	"fmt"
	"io"

	"github.com/hoskeri/mdfmt/pkg/internal/mdrender"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
)

// DefaultWidth is the default prose wrap width.
const DefaultWidth = 80

// Formatter holds formatting configuration.
type Formatter struct {
	// LineWidth is the target width for reflowing prose. Values <= 0 disable
	// reflow (structural formatting still applies).
	LineWidth int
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
	src, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("read error: %w", err)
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
