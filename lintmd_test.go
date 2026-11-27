package lintmd

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
)

func mustFormat(t *testing.T, in string, width int) string {
	t.Helper()
	var out bytes.Buffer
	if err := New(width).Format(strings.NewReader(in), &out); err != nil {
		t.Fatalf("Format(%q) error: %v", in, err)
	}
	return out.String()
}

// corpus exercises the feature set the formatter is expected to preserve.
var corpus = []string{
	"# Heading one\n## Heading two\n### Heading three\n",
	"Title\n=====\n\nSub\n---\n",
	"A paragraph with **bold**, *italic*, `code`, and a [link](https://example.com/x).\n",
	"Nested **bold *and italic* text** here.\n",
	"A [reference][id] link.\n\n[id]: https://example.com \"title\"\n",
	"An image ![alt text](img.png) and ~~strikethrough~~.\n",
	"An autolink <https://example.com/a/b> and email <a@b.com>.\n",
	"A hard break here  \nand a backslash one\\\nand a soft\nbreak.\n",
	"1. First\n2. Second\n   - nested a\n   - nested b\n3. Third\n",
	"3. three\n4. four\n",
	"- [x] done\n- [ ] todo\n",
	"- loose\n\n- list\n",
	"> A blockquote with enough words to wrap across the configured width for sure.\n>\n> > A nested quote.\n",
	"| Name | Age | City |\n|:---|:---:|---:|\n| Alice | 30 | NYC |\n| Bob | 5 | LA |\n",
	"```go\nfunc main() {\n\tprintln(\"hi\")\n}\n```\n",
	"    indented code\n    line two\n",
	"<div>\n  <span>raw html</span>\n</div>\n",
	"Inline <b>html</b> stays.\n",
	"---\n\n***\n\n___\n",
	"Trailing paragraph.\n",
	"A very long paragraph that should be reflowed onto several lines when rendered with a narrow line width setting.\n",
	"文字 段落 里 有 中文 字符 需 要 正确 换 行 处理 才 行 如果 宽度 不 够 就 要 折 行 显示。\n",
	"`code with spaces` and ``a backtick ` inside`` mixed with text.\n",
	"Escaped \\*not emphasis\\* and \\_not\\_ and \\#not heading\\#.\n",
	"Entities: AT&amp;T and &copy; and &#169;.\n",
	"An inline <span class=\"x y\">span with spaces</span> in prose.\n",
	"A paragraph with an inline <br> tag and a comment <!-- hello world --> too.\n",
	"1. one\n   1. nested one\n   2. nested two\n2. two\n\n   A second paragraph in item two.\n",
	"- outer\n  > a quote inside a list item that is long enough to wrap around\n",
	"* a\n+ b\n- c\n",
	"| short | a much longer header |\n|---|---|\n| `code` in cell | text with **bold** |\n",
	"[link with title](https://example.com \"the title\") and ![img](i.png \"t\").\n",
	"A [link whose label is long enough to wrap](https://example.com/destination/that/is/long).\n",
	"Term with trailing spaces   \nnext line.\n",
	"> quote one\n>\n> quote two\n>\n> > nested\n",
}

func TestIdempotent(t *testing.T) {
	for i, in := range corpus {
		for _, width := range []int{0, 20, 40, 80} {
			once := mustFormat(t, in, width)
			twice := mustFormat(t, once, width)
			if once != twice {
				t.Errorf("case %d width %d not idempotent:\n--- once ---\n%s\n--- twice ---\n%s", i, width, once, twice)
			}
		}
	}
}

func TestSemanticsPreserved(t *testing.T) {
	for i, in := range corpus {
		for _, width := range []int{0, 30, 80} {
			out := mustFormat(t, in, width)
			_, bodyIn, _ := splitFrontMatter([]byte(in))
			_, bodyOut, _ := splitFrontMatter([]byte(out))
			want := normalizeHTML(renderHTML(string(bodyIn)))
			got := normalizeHTML(renderHTML(string(bodyOut)))
			if want != got {
				t.Errorf("case %d width %d changed semantics:\ninput:  %q\noutput: %q\nwant HTML: %s\ngot  HTML: %s",
					i, width, in, out, want, got)
			}
		}
	}
}

func TestSplitFrontMatter(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		wantFM   string
		wantBody string
		ok       bool
	}{
		{name: "none", in: "# Hi\n", wantBody: "# Hi\n"},
		{name: "yaml", in: "---\ntitle: x\n---\nbody\n", wantFM: "---\ntitle: x\n---\n", wantBody: "body\n", ok: true},
		{name: "toml", in: "+++\nx = 1\n+++\nbody\n", wantFM: "+++\nx = 1\n+++\n", wantBody: "body\n", ok: true},
		{name: "yaml dots close", in: "---\na: 1\n...\nbody\n", wantFM: "---\na: 1\n...\n", wantBody: "body\n", ok: true},
		{name: "unterminated", in: "---\nnot closed\n", wantBody: "---\nnot closed\n"},
		{name: "thematic break not front matter", in: "---\n***\n", wantBody: "---\n***\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fm, body, ok := splitFrontMatter([]byte(tt.in))
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
			if string(fm) != tt.wantFM {
				t.Errorf("fm = %q, want %q", fm, tt.wantFM)
			}
			if string(body) != tt.wantBody {
				t.Errorf("body = %q, want %q", body, tt.wantBody)
			}
		})
	}
}

func TestFrontMatterPreserved(t *testing.T) {
	cases := []string{
		"---\ntitle: Hi\ntags: [a, b]\n---\n\n# Heading\n\nBody.\n",
		"+++\ntitle = \"Hi\"\n+++\n\nBody.\n",
		"---\na: 1\n...\n\nBody.\n",
	}
	for _, in := range cases {
		out := mustFormat(t, in, 40)
		if !strings.HasPrefix(out, in[:4]) {
			t.Errorf("front matter not preserved at start:\ninput:  %q\noutput: %q", in, out)
		}
		if got := mustFormat(t, out, 40); got != out {
			t.Errorf("front matter formatting not idempotent:\ninput:  %q\noutput: %q\nsecond: %q", in, out, got)
		}
	}
}

func TestReflow(t *testing.T) {
	tests := []struct {
		name  string
		width int
		in    string
		want  string
	}{
		{
			name:  "simple wrap",
			width: 20,
			in:    "alpha beta gamma delta epsilon zeta\n",
			want:  "alpha beta gamma\ndelta epsilon zeta\n",
		},
		{
			name:  "no wrap when disabled",
			width: 0,
			in:    "alpha beta gamma delta epsilon zeta\n",
			want:  "alpha beta gamma delta epsilon zeta\n",
		},
		{
			name:  "list continuation is indented",
			width: 20,
			in:    "- alpha beta gamma delta epsilon\n",
			want:  "- alpha beta gamma\n  delta epsilon\n",
		},
		{
			name:  "blockquote continuation keeps marker",
			width: 20,
			in:    "> alpha beta gamma delta epsilon\n",
			want:  "> alpha beta gamma\n> delta epsilon\n",
		},
		{
			name:  "code span is atomic",
			width: 30,
			in:    "see `a very long code span` now\n",
			want:  "see `a very long code span`\nnow\n",
		},
		{
			name:  "long url is not broken",
			width: 20,
			in:    "see https://example.com/some/very/long/path now\n",
			want:  "see\n<https://example.com/some/very/long/path>\nnow\n",
		},
		{
			name:  "hard break preserved",
			width: 40,
			in:    "aaa bbb  \nccc ddd\n",
			want:  "aaa bbb\\\nccc ddd\n",
		},
		{
			name:  "table not reflowed",
			width: 15,
			in:    "| a | b |\n|---|---|\n| 1 | 2 |\n",
			want:  "| a | b |\n|---|---|\n| 1 | 2 |\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mustFormat(t, tt.in, tt.width)
			if got != tt.want {
				t.Errorf("Format() =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

// --- semantic-comparison helpers ---

func renderHTML(src string) string {
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(parser.WithAttribute()),
	)
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		return "ERROR: " + err.Error()
	}
	return buf.String()
}

var (
	rePre  = regexp.MustCompile(`(?s)<pre>.*?</pre>`)
	reCode = regexp.MustCompile(`(?s)<code>.*?</code>`)
	reNul  = regexp.MustCompile(`\x00(\d+)\x00`)
	reWS   = regexp.MustCompile(`\s+`)
)

// normalizeHTML collapses whitespace differences between two semantically
// equivalent HTML renderings while protecting the contents of <pre> and
// <code>, where whitespace is significant. Soft line breaks render as newlines
// or spaces depending on context, so raw HTML cannot be compared directly.
func normalizeHTML(s string) string {
	var protected []string
	save := func(m string) string {
		protected = append(protected, m)
		return fmt.Sprintf("\x00%d\x00", len(protected)-1)
	}
	s = rePre.ReplaceAllStringFunc(s, save)
	s = reCode.ReplaceAllStringFunc(s, save)
	s = reWS.ReplaceAllString(strings.TrimSpace(s), " ")
	return reNul.ReplaceAllStringFunc(s, func(m string) string {
		var idx int
		fmt.Sscanf(m, "\x00%d\x00", &idx)
		return protected[idx]
	})
}
