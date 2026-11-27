package mdrender

import (
	"bytes"
	"io"

	"github.com/mattn/go-runewidth"
)

// mdWriter is the renderer's output writer. It combines two concerns:
//
//  1. Indentation: every physical line is prefixed with the indentation pushed
//     by the enclosing block context (blockquotes, list items). This is the
//     behavior of the original markdownfmt lineIndentWriter.
//
//  2. Width-aware prose reflow: printable runs of text are buffered up to the
//     next break opportunity (a space) and emitted greedily so that lines do
//     not exceed the configured width. Wrapping is suppressed inside
//     constructs where a newline would change meaning (code spans, raw HTML,
//     link destinations, tables, headings, code blocks).
//
// Indentation and reflow share one loop because a wrapped continuation line
// must receive the same indentation as the first line.
type mdWriter struct {
	out io.Writer

	id indentation

	// firstWrite holds bytes that must be prepended to the next content
	// written. It backs AddIndentOnFirstWrite/DelIndentOnFirstWrite, which the
	// renderer uses for lazy inline delimiters such as "[", "![", "**".
	firstWrite []byte

	// atLineStart reports whether the next byte written begins a physical line
	// and therefore needs indentation.
	atLineStart bool

	// width is the target line width. Zero or negative disables reflow.
	width int

	// Reflow state.
	word            []byte // pending word not yet flushed
	space           bool   // a break opportunity precedes the pending word
	col             int    // visible column of the current physical line
	noWrap          int    // >0 while inside an unbreakable construct
	emitted         bool   // whether any real content has been written
	protectNextLine bool   // escape a block marker opening the next line
	noBreakNext     bool   // keep the next word on this line (after raw HTML)
}

func newMDWriter(w io.Writer, width int) *mdWriter {
	return &mdWriter{out: w, atLineStart: true, width: width}
}

func (l *mdWriter) PushIndent(indent []byte) {
	// A buffered word belongs to the previous scope; emit it before the
	// indentation stack changes.
	_ = l.flushWord()
	l.id.Push(indent)
}

func (l *mdWriter) PopIndent() {
	_ = l.flushWord()
	l.id.Pop()
}

func (l *mdWriter) AddIndentOnFirstWrite(add []byte) {
	l.firstWrite = append(l.firstWrite, add...)
}

func (l *mdWriter) DelIndentOnFirstWrite(del []byte) {
	if len(del) > len(l.firstWrite) {
		return
	}
	l.firstWrite = l.firstWrite[:len(l.firstWrite)-len(del)]
}

func (l *mdWriter) WasIndentOnFirstWriteWritten() bool {
	return len(l.firstWrite) == 0
}

// PushNoWrap disables reflow until the matching PopNoWrap. Calls must be
// balanced.
func (l *mdWriter) PushNoWrap() { l.noWrap++ }

func (l *mdWriter) PopNoWrap() {
	if l.noWrap > 0 {
		l.noWrap--
	}
}

// Flush emits any buffered word. It must be called once the whole document has
// been rendered.
func (l *mdWriter) Flush() error {
	return l.flushWord()
}

// TrimTrailingSpace drops a pending inter-word space, without breaking the
// preceding word. It is used before emitting a hard line break so the break is
// not turned into trailing whitespace.
func (l *mdWriter) TrimTrailingSpace() {
	// When a word is pending, l.space is the separator *before* it and must be
	// kept; the word will be flushed with that separator. Only a trailing
	// space after an already-flushed word can be dropped.
	if len(l.word) == 0 {
		l.space = false
	}
}

// Emitted reports whether any real block content has been written. It is used
// to avoid emitting leading blank lines before the first renderable block
// (e.g. when a document starts with link reference definitions).
func (l *mdWriter) Emitted() bool { return l.emitted }

func (l *mdWriter) indentWidth() int {
	return len(l.id.Indent()) + len(l.id.Whitespace())
}

// Write accepts rendered markdown bytes, reflowing them when a width is set.
func (l *mdWriter) Write(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	n := len(b)

	// No reflow in effect: pass through, still tracking indentation.
	if l.width <= 0 || l.noWrap > 0 {
		if err := l.flushWord(); err != nil {
			return 0, err
		}
		// A break opportunity preceding an unbreakable construct (code span,
		// raw HTML, link destination) is always emitted as a space: starting a
		// line with such a token can change its meaning (an HTML comment or a
		// fence becomes block-level). Accept the overflow rather than risk that.
		if l.space {
			if err := l.writeIndented(spaceChar); err != nil {
				return 0, err
			}
			l.space = false
		}
		// The lazy inline prefix (e.g. "[" or "**") belongs to this content,
		// after any separating space.
		if len(l.firstWrite) > 0 {
			if err := l.writeIndented(l.firstWrite); err != nil {
				return 0, err
			}
			l.firstWrite = l.firstWrite[:0]
		}
		if len(bytes.Trim(b, " \n")) > 0 {
			l.emitted = true
		}
		if err := l.writeIndented(b); err != nil {
			return 0, err
		}
		return n, nil
	}

	for len(b) > 0 {
		i := bytes.IndexAny(b, " \n")
		if i < 0 {
			l.appendWord(b)
			break
		}
		if i > 0 {
			l.appendWord(b[:i])
		}
		// The pending word is complete. Emit it now, resolving the break
		// opportunity that preceded it.
		if err := l.flushWord(); err != nil {
			return 0, err
		}
		if b[i] == ' ' {
			l.space = true
			b = b[i+1:]
			continue
		}
		// Newline: a hard line break or block boundary. Never wrap a trailing
		// space onto the next line.
		l.space = false
		if err := l.writeIndented([]byte{'\n'}); err != nil {
			return 0, err
		}
		b = b[i+1:]
	}
	return n, nil
}

// ProtectNextLine requests that a leading block-marker token on the next
// physical line be backslash-escaped, so paragraph text after a hard break is
// not reinterpreted as a list/heading/blockquote on the next run.
func (l *mdWriter) ProtectNextLine() { l.protectNextLine = true }

// ClearProtectNextLine cancels a pending ProtectNextLine, e.g. when a block
// boundary is reached before any inline content follows the hard break.
func (l *mdWriter) ClearProtectNextLine() { l.protectNextLine = false }

// NoBreakNext keeps the next word on the current line. It is used after inline
// raw HTML: a line consisting only of an HTML tag would be reparsed as an HTML
// block and could swallow following lines.
func (l *mdWriter) NoBreakNext() { l.noBreakNext = true }

func (l *mdWriter) appendWord(b []byte) {
	if len(b) == 0 {
		return
	}
	if len(l.word) == 0 && l.protectNextLine && l.atLineStart {
		b = escapeLeadingBlockMarker(b)
		l.protectNextLine = false
	}
	if len(l.firstWrite) > 0 {
		l.word = append(l.word, l.firstWrite...)
		l.firstWrite = l.firstWrite[:0]
	}
	l.word = append(l.word, b...)
	l.emitted = true
}

// flushWord emits the pending word, converting the preceding break opportunity
// into either a space or a newline.
func (l *mdWriter) flushWord() error {
	if len(l.word) == 0 {
		// A break opportunity with no following word is not emitted here;
		// the caller decides whether to keep or drop it (e.g. a newline drops
		// a trailing space, while entering a no-wrap construct must keep it).
		return nil
	}
	wordWidth := runewidth.StringWidth(string(l.word))
	if l.space {
		// Break when appending the word would overflow, but never break at the
		// very start of a line, and never leave a line starting with a token
		// that would be reinterpreted as block syntax. A pending NoBreakNext
		// (raw HTML on this line) also forces the space.
		if l.col > l.indentWidth() &&
			!l.noBreakNext &&
			l.col+1+wordWidth > l.width &&
			!isBlockMarkerToken(l.word) {
			if err := l.writeIndented([]byte{'\n'}); err != nil {
				return err
			}
		} else {
			if err := l.writeIndented([]byte{' '}); err != nil {
				return err
			}
		}
		l.space = false
	}
	l.noBreakNext = false
	if err := l.writeIndented(l.word); err != nil {
		return err
	}
	l.word = l.word[:0]
	l.emitted = true
	return nil
}

// writeIndented writes raw bytes, inserting indentation at physical line
// starts and tracking the visible column.
func (l *mdWriter) writeIndented(b []byte) error {
	writtenFromB := 0

	for i, c := range b {
		if l.atLineStart {
			if _, err := l.out.Write(l.id.Indent()); err != nil {
				return err
			}
			l.col = len(l.id.Indent())
		}

		if c == '\n' {
			if _, err := l.out.Write(b[writtenFromB : i+1]); err != nil {
				return err
			}
			writtenFromB = i + 1
			l.atLineStart = true
			l.col = 0
			continue
		}

		if l.atLineStart {
			if ws := l.id.Whitespace(); len(ws) > 0 {
				if _, err := l.out.Write(ws); err != nil {
					return err
				}
				l.col += len(ws)
			}
		}
		l.atLineStart = false
	}

	if writtenFromB >= len(b) {
		return nil
	}

	if _, err := l.out.Write(b[writtenFromB:]); err != nil {
		return err
	}
	l.col += runewidth.StringWidth(string(b[writtenFromB:]))
	return nil
}

// isBlockMarkerToken reports whether emitting w at the start of a line could
// turn that line into block-level markdown (heading, list, blockquote,
// thematic/setext rule). When true we keep the token on the current line
// instead of breaking, preserving the paragraph's meaning.
func isBlockMarkerToken(w []byte) bool {
	s := string(w)
	if s == "" {
		return false
	}

	// Heading: one to six '#'.
	if isAll(s, '#') {
		return len(s) <= 6
	}
	// Setext underline / thematic break: all '=' or all '-'.
	if isAll(s, '=') || isAll(s, '-') {
		return true
	}
	// Thematic break from '*' or '_' (three or more).
	if (isAll(s, '*') || isAll(s, '_')) && len(s) >= 3 {
		return true
	}
	// Bullet marker.
	if s == "-" || s == "+" || s == "*" {
		return true
	}
	// Blockquote marker. A '>' need not be followed by a space to open a
	// blockquote, so guard any token that begins with one.
	if s[0] == '>' {
		return true
	}
	// Ordered list marker: up to nine digits followed by '.' or ')'.
	if len(s) >= 2 && (s[len(s)-1] == '.' || s[len(s)-1] == ')') {
		if digits := s[:len(s)-1]; len(digits) <= 9 && isDigits(digits) {
			return true
		}
	}
	return false
}

// escapeLeadingBlockMarker backslash-escapes a token that would otherwise be
// parsed as block syntax at the start of a line. The escaped form renders
// identically.
func escapeLeadingBlockMarker(b []byte) []byte {
	if !isBlockMarkerToken(b) {
		return b
	}
	// Ordered list marker: escape the trailing '.' or ')'.
	if len(b) >= 2 {
		last := b[len(b)-1]
		if (last == '.' || last == ')') && isDigits(string(b[:len(b)-1])) {
			out := make([]byte, 0, len(b)+1)
			out = append(out, b[:len(b)-1]...)
			out = append(out, '\\', last)
			return out
		}
	}
	out := make([]byte, 0, len(b)+1)
	out = append(out, '\\')
	return append(out, b...)
}

func isAll(s string, c byte) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] != c {
			return false
		}
	}
	return true
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
