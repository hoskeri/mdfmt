package mdrender

import (
	"bytes"
	"fmt"
	"go/format"
	"io"
	"strconv"
	"unicode/utf8"
	"unsafe"

	"github.com/yuin/goldmark/ast"
	extAST "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
)

var (
	newLineChar        = []byte{'\n'}
	spaceChar          = []byte{' '}
	strikeThroughChars = []byte("~~")
	// Use "***" rather than "---" so a thematic break immediately after the
	// document start can never be mistaken for YAML front matter.
	thematicBreakChars      = []byte("***")
	blockquoteChars         = []byte{'>', ' '}
	tableHeaderColChar      = []byte{'-'}
	tableHeaderAlignColChar = []byte{':'}
	heading1UnderlineChar   = []byte{'='}
	heading2UnderlineChar   = []byte{'-'}
	fourSpacesChars         = bytes.Repeat([]byte{' '}, 4)
)

// Ensure compatibility with Goldmark parser.
var _ renderer.Renderer = &Renderer{}

// Renderer allows to render markdown AST into markdown bytes in consistent format.
// Render is reusable across Renders, it holds configuration only.
type Renderer struct {
	underlineHeadings bool
	softWraps         bool
	lineWidth         int
	emphToken         []byte
	strongToken       []byte // if nil, use emphToken*2
	listIndentStyle   ListIndentStyle

	// language name => format function
	formatters map[string]func([]byte) []byte
}

// AddOptions pulls Markdown renderer specific options from the given list,
// and applies them to the renderer.
func (mr *Renderer) AddOptions(opts ...renderer.Option) {
	mdopts := make([]Option, 0, len(opts))
	for _, o := range opts {
		if mo, ok := o.(Option); ok {
			mdopts = append(mdopts, mo)
		}
	}
	mr.AddMarkdownOptions(mdopts...)
}

// AddMarkdownOptions modifies the Renderer with the given options.
func (mr *Renderer) AddMarkdownOptions(opts ...Option) {
	for _, o := range opts {
		o.apply(mr)
	}
}

// Option customizes the behavior of the markdown renderer.
type Option interface {
	renderer.Option

	apply(r *Renderer)
}

type optionFunc func(*Renderer)

func (f optionFunc) SetConfig(*renderer.Config) {}

func (f optionFunc) apply(r *Renderer) {
	f(r)
}

// WithUnderlineHeadings configures the renderer to use
// Setext-style headers (=== and ---).
func WithUnderlineHeadings() Option {
	return optionFunc(func(r *Renderer) {
		r.underlineHeadings = true
	})
}

// WithSoftWraps allows you to wrap lines even on soft line breaks.
func WithSoftWraps() Option {
	return optionFunc(func(r *Renderer) {
		r.softWraps = true
	})
}

// WithLineWidth sets the target width for reflowing prose. A value <= 0
// disables reflow. Reflow never applies to code, HTML, link destinations,
// tables, or headings.
func WithLineWidth(width int) Option {
	return optionFunc(func(r *Renderer) {
		r.lineWidth = width
	})
}

// WithEmphasisToken specifies the character used to wrap emphasised text.
// Per the CommonMark spec, valid values are '*' and '_'.
//
// Defaults to '*'.
func WithEmphasisToken(c rune) Option {
	return optionFunc(func(r *Renderer) {
		buf := make([]byte, 4) // enough to encode any utf8 rune
		n := utf8.EncodeRune(buf, c)
		r.emphToken = buf[:n]
	})
}

// WithStrongToken specifies the string used to wrap bold text.
// Per the CommonMark spec, valid values are '**' and '__'.
//
// Defaults to repeating the emphasis token twice.
// See [WithEmphasisToken] for how to change that.
func WithStrongToken(s string) Option {
	return optionFunc(func(r *Renderer) {
		r.strongToken = []byte(s)
	})
}

// ListIndentStyle specifies how items nested inside lists
// should be indented.
type ListIndentStyle int

const (
	// ListIndentAligned specifies that items inside a list item
	// should be aligned to the content in the first item.
	//
	//	- First paragraph.
	//
	//	  Second paragraph aligned with the first.
	//
	// This applies to ordered lists too.
	//
	//	1. First paragraph.
	//
	//	   Second paragraph aligned with the first.
	//
	//	...
	//
	//	10. Contents.
	//
	//	    Long lists indent content further.
	//
	// This is the default.
	ListIndentAligned ListIndentStyle = iota

	// ListIndentUniform specifies that items inside a list item
	// should be aligned uniformly with 4 spaces.
	//
	// For example:
	//
	//	- First paragraph.
	//
	//	    Second paragraph indented 4 spaces.
	//
	// For ordered lists:
	//
	//	1. First paragraph.
	//
	//	    Second paragraph indented 4 spaces.
	//
	//	...
	//
	//	10. Contents.
	//
	//	    Always indented 4 spaces.
	ListIndentUniform
)

// WithListIndentStyle specifies how contents nested under a list item
// should be indented.
//
// Defaults to [ListIndentAligned].
func WithListIndentStyle(style ListIndentStyle) Option {
	return optionFunc(func(r *Renderer) {
		r.listIndentStyle = style
	})
}

// CodeFormatter reformats code samples found in the document,
// matching them by name.
type CodeFormatter struct {
	// Name of the language.
	Name string

	// Aliases for the language, if any.
	Aliases []string

	// Function to format the code snippet.
	// In case of errors, format functions should typically return
	// the original string unchanged.
	Format func([]byte) []byte
}

// GoCodeFormatter is a [CodeFormatter] that reformats Go source code inside
// fenced code blocks tagged with 'go' or 'Go'.
//
//	```go
//	func main() {
//	}
//	```
//
// Supply it to the renderer with [WithCodeFormatters].
var GoCodeFormatter = CodeFormatter{
	Name:    "go",
	Aliases: []string{"Go"},
	Format:  formatGo,
}

func formatGo(src []byte) []byte {
	gofmt, err := format.Source(src)
	if err != nil {
		// We don't handle gofmt errors.
		// If code is not compilable we just
		// don't format it without any warning.
		return src
	}
	return gofmt
}

// WithCodeFormatters changes the functions used to reformat code blocks found
// in the original file.
//
//	formatters := []markdown.CodeFormatter{
//		markdown.GoCodeFormatter,
//		// ...
//	}
//	r := NewRenderer()
//	r.AddMarkdownOptions(WithCodeFormatters(formatters...))
//
// Defaults to empty.
func WithCodeFormatters(fs ...CodeFormatter) Option {
	return optionFunc(func(r *Renderer) {
		formatters := make(map[string]func([]byte) []byte, len(fs))
		for _, f := range fs {
			formatters[f.Name] = f.Format
			for _, alias := range f.Aliases {
				formatters[alias] = f.Format
			}
		}
		r.formatters = formatters
	})
}

// NewRenderer builds a new Markdown renderer with default settings.
// To use this with goldmark.Markdown, use the goldmark.WithRenderer option.
//
//	r := markdown.NewRenderer()
//	md := goldmark.New(goldmark.WithRenderer(r))
//	md.Convert(src, w)
//
// Alternatively, you can call [Renderer.Render] directly.
//
//	r := markdown.NewRenderer()
//	r.Render(w, src, node)
//
// Use [Renderer.AddMarkdownOptions] to customize the output of the renderer.
func NewRenderer(opts ...Option) *Renderer {
	r := &Renderer{
		emphToken: []byte{'*'},
		// Leave strongToken as nil by default.
		// At render time, we'll use what was specified,
		// or repeat emphToken twice to get the strong token.
	}
	r.AddMarkdownOptions(opts...)
	return r
}

// render represents a single markdown rendering operation.
type render struct {
	mr *Renderer

	emphToken   []byte
	strongToken []byte

	w      *mdWriter
	source []byte
}

func (mr *Renderer) newRender(w io.Writer, source []byte) *render {
	return mr.newRenderWidth(w, source, mr.lineWidth)
}

// newSubRender builds a renderer for nested content (headings, table cells)
// whose output is buffered and measured rather than reflowed.
func (mr *Renderer) newSubRender(w io.Writer, source []byte) *render {
	return mr.newRenderWidth(w, source, 0)
}

func (mr *Renderer) newRenderWidth(w io.Writer, source []byte, width int) *render {
	strongToken := mr.strongToken
	if len(strongToken) == 0 {
		strongToken = bytes.Repeat(mr.emphToken, 2)
	}

	return &render{
		mr:          mr,
		w:           newMDWriter(w, width),
		source:      source,
		strongToken: strongToken,
		emphToken:   mr.emphToken,
	}
}

// Render renders the given AST node to the given writer,
// given the original source from which the node was parsed.
//
// NOTE: This is the entry point used by Goldmark.
func (mr *Renderer) Render(w io.Writer, source []byte, node ast.Node) error {
	r := mr.newRender(w, source)
	// Perform DFS.
	if err := ast.Walk(node, r.renderNode); err != nil {
		return err
	}
	return r.w.Flush()
}

func (r *render) renderNode(node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering && node.PreviousSibling() != nil && r.w.Emitted() {
		// Any hard-break protection applies only to inline content within the
		// same paragraph; a block boundary cancels it.
		if node.Type() == ast.TypeBlock {
			r.w.ClearProtectNextLine()
		}
		switch node.(type) {
		// All Block types (except few) usually have 2x new lines before itself when they are non-first siblings.
		// In a tight list item a single newline is enough; a blank line there
		// would make the list loose and add <p> wrappers.
		case *ast.Paragraph, *ast.TextBlock, *ast.Heading, *ast.FencedCodeBlock,
			*ast.CodeBlock, *ast.ThematicBreak, *extAST.Table,
			*ast.Blockquote:
			_, _ = r.w.Write(newLineChar)
			if !inTightListItem(node) {
				_, _ = r.w.Write(newLineChar)
			}
		case *ast.List, *ast.HTMLBlock:
			_, _ = r.w.Write(newLineChar)
			if node.HasBlankPreviousLines() {
				_, _ = r.w.Write(newLineChar)
			}
		case *ast.ListItem:
			// TODO(bwplotka): Handle tight/loose rule explicitly.
			// See: https://github.github.com/gfm/#loose
			if node.HasBlankPreviousLines() {
				_, _ = r.w.Write(newLineChar)
			}
		}
	}

	switch tnode := node.(type) {
	case *ast.Document:
		if entering {
			break
		}

		_, _ = r.w.Write(newLineChar)

	// Spans, meaning no newlines before or after.
	case *ast.Text:
		if entering {
			text := tnode.Segment.Value(r.source)
			_ = writeClean(r.w, text)
			break
		}

		// A hard break must be re-emitted explicitly: a bare newline is only a
		// soft break. A trailing backslash is the least fragile marker (trailing
		// spaces would be trimmed as whitespace).
		if tnode.HardLineBreak() {
			r.w.TrimTrailingSpace()
			_, _ = r.w.Write([]byte("\\\n"))
			r.w.ProtectNextLine()
			break
		}

		if tnode.SoftLineBreak() {
			char := spaceChar
			if r.mr.softWraps {
				char = newLineChar
			}
			_, _ = r.w.Write(char)
		}
	case *ast.String:
		if entering {
			_, _ = r.w.Write(tnode.Value)
		}
	case *ast.AutoLink:
		if entering {
			// Email autolinks and URLs with an explicit scheme (http:, mailto:)
			// need the angle-bracket form to round-trip; a bare address/URL is
			// not re-linkified consistently. Scheme-less linkify URLs such as
			// "www.example.com" must stay bare, since "<www.example.com>" is not
			// a valid autolink.
			label := tnode.Label(r.source)
			if tnode.AutoLinkType == ast.AutoLinkEmail || bytes.ContainsRune(label, ':') {
				_, _ = r.w.Write([]byte{'<'})
				_, _ = r.w.Write(label)
				_, _ = r.w.Write([]byte{'>'})
			} else {
				_, _ = r.w.Write(label)
			}
		}
	case *extAST.TaskCheckBox:
		if !entering {
			break
		}
		if tnode.IsChecked {
			_, _ = r.w.Write([]byte("[X] "))
			break
		}
		_, _ = r.w.Write([]byte("[ ] "))
	case *ast.CodeSpan:
		if !entering {
			break
		}
		// Emit a fence longer than any run of backticks in the content so
		// the span round-trips even when it contains backticks, and preserve
		// internal whitespace verbatim.
		content := codeSpanContent(tnode, r.source)
		fence := backtickFence(content)
		r.w.PushNoWrap()
		_, _ = r.w.Write(fence)
		if codeSpanNeedsSpacePad(content) {
			_, _ = r.w.Write(spaceChar)
			_, _ = r.w.Write(content)
			_, _ = r.w.Write(spaceChar)
		} else {
			_, _ = r.w.Write(content)
		}
		_, _ = r.w.Write(fence)
		r.w.PopNoWrap()
		return ast.WalkSkipChildren, nil
	case *extAST.Strikethrough:
		return r.wrapNonEmptyContentWith(strikeThroughChars, entering), nil
	case *ast.Emphasis:
		var emWrapper []byte
		_, nested := node.Parent().(*ast.Emphasis)
		if nested {
			// Inside another emphasis, use underscore delimiters so the nesting
			// order survives a round trip ("***x***" flips strong/em nesting).
			switch tnode.Level {
			case 1:
				emWrapper = []byte("_")
			case 2:
				emWrapper = []byte("__")
			default:
				emWrapper = bytes.Repeat([]byte("_"), tnode.Level)
			}
		} else {
			switch tnode.Level {
			case 1:
				emWrapper = r.emphToken
			case 2:
				emWrapper = r.strongToken
			default:
				emWrapper = bytes.Repeat(r.emphToken, tnode.Level)
			}
		}
		return r.wrapNonEmptyContentWith(emWrapper, entering), nil
	case *ast.Link:
		if entering {
			r.w.AddIndentOnFirstWrite([]byte("["))
			break
		}

		r.w.PushNoWrap()
		_, _ = fmt.Fprintf(r.w, "](%s", tnode.Destination)
		if len(tnode.Title) > 0 {
			_, _ = fmt.Fprintf(r.w, ` "%s"`, tnode.Title)
		}
		_, _ = r.w.Write([]byte{')'})
		r.w.PopNoWrap()
	case *ast.Image:
		if entering {
			r.w.AddIndentOnFirstWrite([]byte("!["))
			break
		}

		r.w.PushNoWrap()
		_, _ = fmt.Fprintf(r.w, "](%s", tnode.Destination)
		if len(tnode.Title) > 0 {
			_, _ = fmt.Fprintf(r.w, ` "%s"`, tnode.Title)
		}
		_, _ = r.w.Write([]byte{')'})
		r.w.PopNoWrap()
	case *ast.RawHTML:
		if !entering {
			break
		}

		r.w.PushNoWrap()
		for i := 0; i < tnode.Segments.Len(); i++ {
			segment := tnode.Segments.At(i)
			_, _ = r.w.Write(segment.Value(r.source))
		}
		r.w.PopNoWrap()
		r.w.NoBreakNext()
		return ast.WalkSkipChildren, nil

	// Blocks.
	case *ast.Paragraph, *ast.TextBlock:
		// The first block of a task list item starts with its checkbox; add
		// the checkbox width to the indent so soft-wrapped continuation lines
		// align with the item text rather than the marker. This extra indent
		// is only applied to the first block: a later block indented that far
		// after a blank line would be parsed as an indented code block.
		extra := 0
		if r.mr.listIndentStyle == ListIndentAligned {
			extra = taskCheckBoxIndent(tnode)
		}
		if entering {
			if extra > 0 {
				r.w.PushIndent(bytes.Repeat(spaceChar, extra))
			}
		} else if extra > 0 {
			r.w.PopIndent()
		}
	case *ast.List, *extAST.TableCell:
		// Things that has no content, just children elements, go there.
		break
	case *ast.LinkReferenceDefinition:
		// Reference links are inlined by the Link/Image cases, so the
		// definition itself is redundant and must not be emitted.
		break
	case *ast.Heading:
		if !entering {
			break
		}

		// Render it straight away. No nested headings are supported and we expect
		// headings to have limited content, so limit WALK. Headings are never
		// reflowed.
		r.w.PushNoWrap()
		err := r.renderHeading(tnode)
		r.w.PopNoWrap()
		if err != nil {
			return ast.WalkStop, fmt.Errorf("rendering heading: %w", err)
		}
		return ast.WalkSkipChildren, nil
	case *ast.HTMLBlock:
		if !entering {
			break
		}

		var segments []text.Segment
		for i := 0; i < node.Lines().Len(); i++ {
			segments = append(segments, node.Lines().At(i))
		}

		if tnode.ClosureLine.Len() != 0 {
			segments = append(segments, tnode.ClosureLine)
		}
		r.w.PushNoWrap()
		for i, s := range segments {
			o := s.Value(r.source)
			if i == len(segments)-1 {
				o = bytes.TrimSuffix(o, []byte("\n"))
			}
			_, _ = r.w.Write(o)
		}
		r.w.PopNoWrap()
		return ast.WalkSkipChildren, nil
	case *ast.CodeBlock, *ast.FencedCodeBlock:
		if !entering {
			break
		}

		codeBuf := bytes.Buffer{}
		for i := 0; i < tnode.Lines().Len(); i++ {
			line := tnode.Lines().At(i)
			_, _ = codeBuf.Write(line.Value(r.source))
		}

		var info []byte
		var lang []byte
		if fencedNode, isFenced := node.(*ast.FencedCodeBlock); isFenced && fencedNode.Info != nil {
			info = fencedNode.Info.Text(r.source)
			lang = info
			for _, elt := range bytes.Fields(info) {
				elt = bytes.TrimSpace(bytes.TrimLeft(elt, ". "))
				if len(elt) == 0 {
					continue
				}
				lang = elt
				break
			}
		}

		if formatCode, ok := r.mr.formatters[noAllocString(lang)]; ok {
			code := formatCode(codeBuf.Bytes())
			if !bytes.HasSuffix(code, newLineChar) {
				// Ensure code sample ends with a newline.
				code = append(code, newLineChar...)
			}
			codeBuf.Reset()
			_, _ = codeBuf.Write(code)
		}

		// Use a fence longer than any backtick run in the content so the block
		// cannot be terminated early (e.g. an indented example that itself
		// contains a fenced block).
		fence := codeFence(codeBuf.Bytes())
		r.w.PushNoWrap()
		_, _ = r.w.Write(fence)
		_, _ = r.w.Write(info)
		_, _ = r.w.Write(newLineChar)
		_, _ = r.w.Write(codeBuf.Bytes())
		_, _ = r.w.Write(fence)
		r.w.PopNoWrap()
		return ast.WalkSkipChildren, nil
	case *ast.ThematicBreak:
		if !entering {
			break
		}

		_, _ = r.w.Write(thematicBreakChars)
	case *ast.Blockquote:
		if entering {
			r.w.PushIndent(blockquoteChars)
			if node.Parent() != nil && node.Parent().Kind() == ast.KindListItem &&
				node.PreviousSibling() == nil {
				_, _ = r.w.Write(blockquoteChars)
			}
		} else {
			r.w.PopIndent()
		}

	case *ast.ListItem:
		if entering {
			liMarker := listItemMarkerChars(tnode)
			_, _ = r.w.Write(liMarker)
			if r.mr.listIndentStyle == ListIndentUniform &&
				// We can use 4 spaces for indentation only if
				// that would still qualify as part of the list
				// item text. e.g., given "123. foo",
				// for content to be part of that list item,
				// it must be indented 5 spaces.
				//
				//	123. foo
				//
				//	     bar
				len(liMarker) <= len(fourSpacesChars) {
				r.w.PushIndent(fourSpacesChars)
			} else {
				r.w.PushIndent(bytes.Repeat(spaceChar, len(liMarker)))
			}
		} else {
			if tnode.NextSibling() != nil && tnode.NextSibling().Kind() == ast.KindListItem {
				// Newline after list item.
				_, _ = r.w.Write(newLineChar)
			}
			r.w.PopIndent()
		}

	case *extAST.Table:
		if !entering {
			break
		}

		// Render it straight away. No nested tables are supported and we expect
		// tables to have limited content, so limit WALK. Tables are never
		// reflowed.
		r.w.PushNoWrap()
		err := r.renderTable(tnode)
		r.w.PopNoWrap()
		if err != nil {
			return ast.WalkStop, fmt.Errorf("rendering table: %w", err)
		}
		return ast.WalkSkipChildren, nil
	case *extAST.TableRow, *extAST.TableHeader:
		return ast.WalkStop, fmt.Errorf("%v element detected, but table should be rendered in renderTable instead", tnode.Kind())
	default:
		return ast.WalkStop, fmt.Errorf("detected unexpected tree type %v", tnode.Kind())
	}
	return ast.WalkContinue, nil
}

func (r *render) wrapNonEmptyContentWith(b []byte, entering bool) ast.WalkStatus {
	if entering {
		r.w.AddIndentOnFirstWrite(b)
		return ast.WalkContinue
	}

	if r.w.WasIndentOnFirstWriteWritten() {
		_, _ = r.w.Write(b)
		return ast.WalkContinue
	}
	r.w.DelIndentOnFirstWrite(b)
	return ast.WalkContinue
}

// inTightListItem reports whether node is a direct child of a list item that
// belongs to a tight list, where sibling blocks are separated by a single
// newline rather than a blank line.
func inTightListItem(node ast.Node) bool {
	li, ok := node.Parent().(*ast.ListItem)
	if !ok {
		return false
	}
	list, ok := li.Parent().(*ast.List)
	return ok && list.IsTight
}

// taskCheckBoxIndent returns the rendered width of the GFM task list
// checkbox when node is the first block of the list item that owns it, and 0
// otherwise. The checkbox is written after the list marker, so adding its
// width to the marker width aligns continuation lines with the item text.
func taskCheckBoxIndent(node ast.Node) int {
	li, ok := node.Parent().(*ast.ListItem)
	if !ok || li.FirstChild() != node || node.FirstChild() == nil {
		return 0
	}
	if _, ok := node.FirstChild().(*extAST.TaskCheckBox); ok {
		return len("[ ] ")
	}
	return 0
}

func listItemMarkerChars(tnode *ast.ListItem) []byte {
	parList := tnode.Parent().(*ast.List)
	if parList.IsOrdered() {
		// Start is authoritative for ordered lists, including a start of 0.
		cnt := parList.Start
		s := tnode.PreviousSibling()
		for s != nil {
			cnt++
			s = s.PreviousSibling()
		}
		return append(strconv.AppendInt(nil, int64(cnt), 10), parList.Marker, ' ')
	}
	return []byte{parList.Marker, spaceChar[0]}
}

func noAllocString(buf []byte) string {
	return *(*string)(unsafe.Pointer(&buf))
}

// writeClean writes the given byte slice to the writer
// replacing consecutive spaces, newlines, and tabs
// with single spaces.
func writeClean(w io.Writer, bs []byte) error {
	// This works by scanning the byte slice,
	// and writing sub-slices of bs
	// as we see and skip blank sections.

	var (
		// Start of the current sub-slice to be written.
		startIdx int
		// Normalized last character we saw:
		// for whitespace, this is ' ',
		// for everything else, it's left as-is.
		p byte
	)

	for idx, q := range bs {
		if q == '\n' || q == '\r' || q == '\t' {
			q = ' '
		}

		if q == ' ' {
			if p != ' ' {
				// Going from non-blank to blank.
				// Write the current sub-slice and the blank.
				if _, err := w.Write(bs[startIdx:idx]); err != nil {
					return err
				}
				if _, err := w.Write(spaceChar); err != nil {
					return err
				}
			}
			startIdx = idx + 1
		} else if p == ' ' {
			// Going from blank to non-blank.
			// Start a new sub-slice.
			startIdx = idx
		}
		p = q
	}

	_, err := w.Write(bs[startIdx:])
	return err
}

// codeSpanNeedsSpacePad reports whether a code span's content must be padded
// with surrounding spaces to survive CommonMark's normalization, which strips
// one leading and trailing space when both are present. This covers content
// that begins or ends with a backtick (where the fence must be separated) and
// content that itself begins and ends with a space.
func codeSpanNeedsSpacePad(content []byte) bool {
	if len(content) == 0 {
		return false
	}
	if content[0] == '`' || content[len(content)-1] == '`' {
		return true
	}
	if content[0] != ' ' || content[len(content)-1] != ' ' {
		return false
	}
	// All-space content is not stripped, so it does not need padding.
	for _, b := range content {
		if b != ' ' {
			return true
		}
	}
	return false
}

// codeFence returns a backtick fence at least three characters long and one
// longer than the longest run of backticks in content.
func codeFence(content []byte) []byte {
	n := 3
	run := 0
	for _, b := range content {
		if b == '`' {
			run++
			if run+1 > n {
				n = run + 1
			}
		} else {
			run = 0
		}
	}
	return bytes.Repeat([]byte{'`'}, n)
}

// codeSpanContent returns the raw text contained in a code span.
func codeSpanContent(node *ast.CodeSpan, source []byte) []byte {
	var buf bytes.Buffer
	for c := node.FirstChild(); c != nil; c = c.NextSibling() {
		switch n := c.(type) {
		case *ast.Text:
			buf.Write(n.Segment.Value(source))
		case *ast.String:
			buf.Write(n.Value)
		default:
			buf.Write(c.Text(source))
		}
	}
	return buf.Bytes()
}

// backtickFence returns a backtick fence one longer than the longest run of
// backticks in content, so the content is not terminated early.
func backtickFence(content []byte) []byte {
	longest, run := 0, 0
	for _, b := range content {
		if b == '`' {
			run++
			if run > longest {
				longest = run
			}
		} else {
			run = 0
		}
	}
	return bytes.Repeat([]byte{'`'}, longest+1)
}
