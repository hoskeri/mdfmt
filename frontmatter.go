package lintmd

import "bytes"

// splitFrontMatter separates a leading YAML ("---") or TOML ("+++") front
// matter block from the document body.
//
// It returns fm, which includes both delimiter lines and their trailing
// newline, and body, which points at the remainder of the document. ok is
// false when src does not begin with a complete front matter block; in that
// case body is src.
//
// YAML blocks may also be closed with "...".
func splitFrontMatter(src []byte) (fm, body []byte, ok bool) {
	delim, rest, ok := openingDelimiter(src)
	if !ok {
		return nil, src, false
	}

	pos := len(src) - len(rest)
	for pos < len(src) {
		lineEnd := bytes.IndexByte(src[pos:], '\n')
		var line []byte
		if lineEnd < 0 {
			line = src[pos:]
		} else {
			line = src[pos : pos+lineEnd]
		}

		if isClosingDelimiter(line, delim) {
			end := pos + len(line)
			if lineEnd >= 0 {
				end++
			}
			return src[:end], src[end:], true
		}

		if lineEnd < 0 {
			break
		}
		pos += lineEnd + 1
	}
	return nil, src, false
}

// openingDelimiter reports whether src starts with a front matter delimiter and
// returns the document remainder beginning after that first line.
func openingDelimiter(src []byte) (delim string, rest []byte, ok bool) {
	for _, d := range []string{"---", "+++"} {
		prefix := []byte(d + "\n")
		if bytes.HasPrefix(src, prefix) {
			return d, src[len(prefix):], true
		}
		prefix = []byte(d + "\r\n")
		if bytes.HasPrefix(src, prefix) {
			return d, src[len(prefix):], true
		}
	}
	return "", nil, false
}

// isClosingDelimiter reports whether line closes a block opened with delim.
// Trailing whitespace and a trailing carriage return are tolerated. YAML
// blocks may be closed by "...".
func isClosingDelimiter(line []byte, delim string) bool {
	line = bytes.TrimRight(line, "\r")
	line = bytes.TrimRight(line, " \t")
	switch delim {
	case "---":
		return bytes.Equal(line, []byte("---")) || bytes.Equal(line, []byte("..."))
	case "+++":
		return bytes.Equal(line, []byte("+++"))
	}
	return false
}
