package format

import (
	"errors"
	"strings"
	"testing"
)

// These tests pin down specific bugs found while validating against a large
// corpus. Each was a real loss or corruption of document structure.

func TestRegressionOrderedListStartZero(t *testing.T) {
	got := mustFormat(t, "0. zero\n1. one\n", 80)
	want := "0. zero\n1. one\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRegressionNestedEmphasisOrder(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		// strong(em) must not round-trip to em(strong).
		{"**_bold italic_**\n", "**_bold italic_**\n"},
		// em(strong) must not round-trip to strong(em).
		{"***both***\n", "*__both__*\n"},
	}
	for _, tt := range tests {
		got := mustFormat(t, tt.in, 80)
		if got != tt.want {
			t.Errorf("format(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestRegressionTableCellPipes(t *testing.T) {
	in := "| option | type |\n|---|---|\n| `[][]byte \\| []string` | `*regexp.Regexp` |\n"
	got := mustFormat(t, in, 120)
	if !strings.Contains(got, "`[][]byte \\| []string`") {
		t.Errorf("table cell pipe was not escaped:\n%s", got)
	}
	if twice := mustFormat(t, got, 120); twice != got {
		t.Errorf("table not idempotent:\nonce:  %q\ntwice: %q", got, twice)
	}
}

func TestRegressionCodeSpans(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"internal backtick", "a `` b ` c `` d\n", "a ``b ` c`` d\n"},
		{"preserve internal spaces", "a `x  y` b\n", "a `x  y` b\n"},
		{"outer spaces round-trip", "- must render as `  —     ` here\n", "- must render as `  —     ` here\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mustFormat(t, tt.in, 80)
			if got != tt.want {
				t.Errorf("format(%q) = %q, want %q", tt.in, got, tt.want)
			}
			if twice := mustFormat(t, got, 80); twice != got {
				t.Errorf("not idempotent: once %q twice %q", got, twice)
			}
		})
	}
}

func TestRegressionCodeFenceLength(t *testing.T) {
	// A fenced block containing a shorter fence must use a longer fence.
	in := "````\n```go\nx\n```\n````\n"
	got := mustFormat(t, in, 80)
	if twice := mustFormat(t, got, 80); twice != got {
		t.Errorf("fence not idempotent:\nonce:  %q\ntwice: %q", got, twice)
	}
}

func TestRegressionAutolinks(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"<a@b.com>\n", "<a@b.com>\n"},
		{"<mailto:a@b.com>\n", "<mailto:a@b.com>\n"},
		{"<https://example.com/x>\n", "<https://example.com/x>\n"},
		{"see www.example.com now\n", "see www.example.com now\n"},
	}
	for _, tt := range tests {
		got := mustFormat(t, tt.in, 80)
		if got != tt.want {
			t.Errorf("format(%q) = %q, want %q", tt.in, got, tt.want)
		}
		if twice := mustFormat(t, got, 80); twice != got {
			t.Errorf("not idempotent for %q: once %q twice %q", tt.in, got, twice)
		}
	}
}

func TestRegressionHardBreakBeforeBlockMarker(t *testing.T) {
	// A tab-indented, dash-prefixed line is paragraph text, not a list. After
	// a hard break it must be escaped so it does not become a list.
	in := "aaa bbb  \n\t- ccc ddd\n"
	got := mustFormat(t, in, 80)
	want := "aaa bbb\\\n\\- ccc ddd\n"
	if got != want {
		t.Errorf("format(%q) = %q, want %q", in, got, want)
	}
	if twice := mustFormat(t, got, 80); twice != got {
		t.Errorf("not idempotent: once %q twice %q", got, twice)
	}
}

func TestRegressionHardBreakBeforeListBlock(t *testing.T) {
	// The protection must not leak into a following real list.
	in := "> [!NOTE]  \n> text\n> - one\n> - two\n"
	got := mustFormat(t, in, 80)
	if !strings.Contains(got, "> - one\n") {
		t.Errorf("real list item was escaped:\n%s", got)
	}
}

func TestRegressionInlineHTMLTurnsBlock(t *testing.T) {
	// Breaking right after inline HTML would put the tag alone on a line and
	// reparse it as an HTML block, swallowing the text.
	in := "<img src=\"logo.png\" align=\"right\"/> This is a sentence that is long enough to wrap at a narrow width.\n"
	got := mustFormat(t, in, 40)
	if strings.Contains(got, "/>\n") {
		t.Errorf("wrapped immediately after inline HTML:\n%s", got)
	}
}

func TestRegressionLinkReferenceDefinitionsAtStart(t *testing.T) {
	in := "[a]: https://example.com\n[b]: https://example.org\n\n# Heading\n\nText.\n"
	got := mustFormat(t, in, 80)
	if strings.HasPrefix(got, "\n") {
		t.Errorf("leading blank lines before first block:\n%q", got)
	}
	if strings.Contains(got, "[a]:") || strings.Contains(got, "[b]:") {
		t.Errorf("dead link reference definitions were not inlined/dropped:\n%s", got)
	}
}

func TestRegressionInputLimits(t *testing.T) {
	f := New(80)
	f.MaxInputBytes = 8

	var out strings.Builder
	if err := f.Format(strings.NewReader("# A heading that is far too large\n"), &out); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
	if out.Len() != 0 {
		t.Fatalf("wrote %q on error", out.String())
	}

	f.MaxInputBytes = -1
	out.Reset()
	if err := f.Format(strings.NewReader("# A heading\n"), &out); err != nil {
		t.Fatalf("unlimited Format error: %v", err)
	}
}

func TestRegressionNonTextInput(t *testing.T) {
	f := New(80)
	for name, in := range map[string]string{
		"nul byte":      "text\x00more\n",
		"invalid utf-8": "caf\xe9\n",
	} {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			if err := f.Format(strings.NewReader(in), &out); !errors.Is(err, ErrNotText) {
				t.Fatalf("err = %v, want ErrNotText", err)
			}
		})
	}
}

func TestRegressionTaskListItemIndent(t *testing.T) {
	// Wrapped lines of the first block must align with the item text that
	// follows the GFM checkbox, not with the marker ("[ " column). A later
	// paragraph stays at the marker column, since indenting it to the text
	// column would turn it into an indented code block.
	in := "- [ ] A task item whose first paragraph is long enough to wrap onto a second line here.\n\n  A later paragraph in the same item stays at the marker column.\n"
	want := "- [ ] A task item whose first paragraph is long enough to wrap onto a second\n      line here.\n\n  A later paragraph in the same item stays at the marker column.\n"
	got := mustFormat(t, in, 80)
	if got != want {
		t.Errorf("format(%q) = %q, want %q", in, got, want)
	}
	if twice := mustFormat(t, got, 80); twice != got {
		t.Errorf("not idempotent: once %q twice %q", got, twice)
	}
}

func TestRegressionTightListBlocks(t *testing.T) {
	// These must stay tight (no blank line, no <p>) and separate blocks.
	tests := []string{
		"- item\n  - sub\n    ```go\n    x\n    ```\n    See more.\n",
		"- outer\n  > a quote\n",
	}
	for _, in := range tests {
		got := mustFormat(t, in, 80)
		if twice := mustFormat(t, got, 80); twice != got {
			t.Errorf("not idempotent for %q:\nonce:  %q\ntwice: %q", in, got, twice)
		}
	}
}
