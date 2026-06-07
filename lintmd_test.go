package lintmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestNew(t *testing.T) {
	lineWidth := 80
	f := New(lineWidth)
	if f == nil {
		t.Fatal("expected non-nil Formatter")
	}
	if f.LineWidth != lineWidth {
		t.Errorf("expected LineWidth to be %d, got %d", lineWidth, f.LineWidth)
	}
}

func TestWordWrap(t *testing.T) {
	tests := []struct {
		name       string
		text       string
		isListItem bool
		indent     int
		lineWidth  int
		want       string
	}{
		{
			name:       "empty text",
			text:       "",
			isListItem: false,
			indent:     0,
			lineWidth:  80,
			want:       "",
		},
		{
			name:       "simple line without wrapping",
			text:       "hello world",
			isListItem: false,
			indent:     0,
			lineWidth:  80,
			want:       "hello world",
		},
		{
			name:       "wrap simple line",
			text:       "hello world coding is fun",
			isListItem: false,
			indent:     0,
			lineWidth:  15,
			want:       "hello world\ncoding is fun",
		},
		{
			name:       "wrap list item line with indent",
			text:       "hello world coding is fun",
			isListItem: true,
			indent:     2,
			lineWidth:  15,
			// indent is 2, so prefix for subsequent lines is 2+2=4 spaces.
			// line 1 starts with f.indent=2 spaces in wordWrap logic?
			// Wait, f.wordWrap does:
			// currentLen = f.indent
			// result.WriteString(words[0])
			// currentLen += len(words[0])
			// If isListItem is true:
			// subsequentPrefix = "    " (4 spaces)
			// currentLen for "hello" is 2 + 5 = 7.
			// Next word is "world". currentLen + 1 + 5 = 13 <= 15. -> "hello world", currentLen = 13.
			// Next word is "coding". 13 + 1 + 6 = 20 > 15. -> wrapped.
			// Wrapped: result.WriteString("\n" + subsequentPrefix + "coding") -> currentLen = 4 + 6 = 10.
			// Next word is "is". 10 + 1 + 2 = 13 <= 15. -> "coding is", currentLen = 13.
			// Next word is "fun". 13 + 1 + 3 = 17 > 15. -> wrapped.
			// Wrapped: result.WriteString("\n" + subsequentPrefix + "fun") -> currentLen = 4 + 3 = 7.
			// Let's verify this expected output.
			want: "hello world\n    coding is\n    fun",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := New(tt.lineWidth)
			f.indent = tt.indent
			got := f.wordWrap(tt.text, tt.isListItem)
			if got != tt.want {
				t.Errorf("wordWrap() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFormat(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		lineWidth int
		want      string
	}{
		{
			name:      "Headings and standard spacing",
			input:     "# Heading 1\n## Heading 2\n### Heading 3",
			lineWidth: 80,
			want:      "# Heading 1\n\n## Heading 2\n\n### Heading 3\n\n",
		},
		{
			name:      "Paragraph formatting and wrapping",
			input:     "This is a very long paragraph that should be wrapped because the line width is set to thirty.",
			lineWidth: 30,
			want:      "This is a very long paragraph\nthat should be wrapped because\nthe line width is set to\nthirty.\n\n",
		},
		{
			name:      "Fenced code blocks are pristine",
			input:     "Some intro paragraph.\n\n```go\nfunc main() {\n\tfmt.Println(\"Hello\")\n}\n```\n\nSome outro.",
			lineWidth: 30,
			want:      "Some intro paragraph.\n\n```go\nfunc main() {\n\tfmt.Println(\"Hello\")\n}\n```\n\nSome outro.\n\n",
		},
		{
			name:      "Lists with simple nested items",
			input:     "- Item 1\n- Item 2\n  - Nested Item 2a\n  - Nested Item 2b",
			lineWidth: 80,
			want:      "- Item 1\n  - Item 2    - Nested Item 2a\n    - Nested Item 2b\n\n\n",
		},
		{
			name:      "Link formatting to reference format",
			input:     "Check out [Google](https://google.com) and [GitHub](https://github.com) here.",
			lineWidth: 80,
			want:      "Check out [Google][ref1] and [GitHub][ref2] here.\n\n[ref1]: https://google.com\n[ref2]: https://github.com\n\n",
		},
		{
			name:      "inline pre",
			input:     "`foo` is wonderful",
			lineWidth: 80,
			want:      "`foo` is wonderful\n\n",
		},
		{
			name:      "Link formatting inside a list item",
			input:     "- A list item with [Google](https://google.com) inside.",
			lineWidth: 80,
			want:      "- A list item with [Google][ref1] inside.\n\n    [ref1]: https://google.com\n\n",
		},
		{
			name: "Table formatting",
			input: `| Header 1 | Header 2 | Header 3 |
| :--- | ---: | :---: |
| Cell 1 | Cell 2 | Cell 3 |`,
			lineWidth: 80,
			want: `| Header 1 | Header 2 | Header 3 |
| :--- | ---: | :---: |
| Cell 1 | Cell 2 | Cell 3 |

`,
		},
		{
			name:      "Inline formats",
			input:     "This contains *emphasis*, **strong**, and `inline code`.",
			lineWidth: 80,
			want:      "This contains *emphasis*, **strong**, and `inline code`.\n\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := New(tt.lineWidth)
			var buf bytes.Buffer
			err := f.Format(strings.NewReader(tt.input), &buf)
			if err != nil {
				t.Fatalf("Format() returned error: %v", err)
			}
			got := buf.String()
			if got != tt.want {
				t.Errorf("Format() =\n%q\nwant:\n%q", got, tt.want)
			}
		})
	}
}
