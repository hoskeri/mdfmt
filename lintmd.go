package lintmd

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/gomarkdown/markdown"
	"github.com/gomarkdown/markdown/ast"
	"github.com/gomarkdown/markdown/parser"
)

// Formatter manages configuration and indentation state for formatting.
// It fully implements the markdown.Renderer interface.
type Formatter struct {
	LineWidth int
	indent    int // Dynamically tracks list nesting indentation depth
}

// New creates a new Formatter with the given configuration.
func New(lineWidth int) *Formatter {
	return &Formatter{LineWidth: lineWidth}
}

// Format coordinates the lifecycle from reading to AST parsing and custom rendering.
func (f *Formatter) Format(r io.Reader, w io.Writer) error {
	input, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("read error: %w", err)
	}

	// Enable GFM and extended markdown features natively (including tables)
	extensions := parser.CommonExtensions | parser.FencedCode
	p := parser.NewWithExtensions(extensions)
	root := p.Parse(input)

	// Render using our custom struct layout engine rules
	output := markdown.Render(root, f)
	_, err = w.Write(output)
	return err
}

func (f *Formatter) RenderHeader(w io.Writer, ast ast.Node) {}
func (f *Formatter) RenderFooter(w io.Writer, ast ast.Node) {}

func (f *Formatter) RenderNode(w io.Writer, node ast.Node, entering bool) ast.WalkStatus {
	switch n := node.(type) {
	case *ast.Document:
		return ast.GoToNext

	case *ast.Heading:
		if entering {
			// Rule 1: Standardize spacing between '#' markers and the title string
			fmt.Fprintf(w, "%s ", strings.Repeat("#", n.Level))
		} else {
			io.WriteString(w, "\n\n")
		}

	case *ast.Paragraph:
		if entering {
			type refLink struct {
				id  string
				url string
			}
			var refs []refLink
			refCounter := 1

			var buf bytes.Buffer
			ast.WalkFunc(n, func(child ast.Node, ent bool) ast.WalkStatus {
				if child == n {
					return ast.GoToNext
				}

				// Intercept Link nodes to rewrite them inline and save the reference
				if linkNode, ok := child.(*ast.Link); ok {
					if ent {
						io.WriteString(&buf, "[")
					} else {
						id := "ref" + strconv.Itoa(refCounter)
						refCounter++
						url := string(linkNode.Destination)

						refs = append(refs, refLink{id: id, url: url})
						fmt.Fprintf(&buf, "][%s]", id)
					}
					return ast.GoToNext
				}

				// Fall back to standard rendering for other nested inline elements
				if ent {
					f.RenderNode(&buf, child, ent)
				} else {
					f.RenderNode(&buf, child, ent)
				}
				return ast.GoToNext
			})

			rawText := strings.Join(strings.Fields(buf.String()), " ")
			_, isListItem := n.Parent.(*ast.ListItem)

			// Rule 2: Word wrap paragraph text, accounting for list status
			wrapped := f.wordWrap(rawText, isListItem)
			io.WriteString(w, wrapped)

			// Append the collected reference links right after the paragraph text
			if len(refs) > 0 {
				prefix := ""
				if isListItem {
					prefix = strings.Repeat(" ", f.indent+2)
				}

				io.WriteString(w, "\n")
				for _, ref := range refs {
					fmt.Fprintf(w, "\n%s[%s]: %s", prefix, ref.id, ref.url)
				}
			}

			return ast.SkipChildren
		} else {
			if _, isListItem := n.Parent.(*ast.ListItem); !isListItem {
				io.WriteString(w, "\n\n")
			}
		}

	case *ast.List:
		if entering {
			if f.indent > 0 {
				f.indent += 2 // Rule 3: Maintain structured 2-space sub-indent layout
			}
		} else {
			if f.indent > 0 {
				f.indent -= 2
			}
			if f.indent == 0 {
				io.WriteString(w, "\n")
			}
		}

	case *ast.ListItem:
		if entering {
			prefix := strings.Repeat(" ", f.indent)
			fmt.Fprintf(w, "%s- ", prefix)
			if f.indent == 0 {
				f.indent = 2
			}
		} else {
			io.WriteString(w, "\n")
		}

	case *ast.CodeBlock:
		if entering {
			fmt.Fprintf(w, "```%s\n%s```\n\n", string(n.Info), string(n.Literal))
		}

	case *ast.Table:
		if entering {
			f.renderTable(w, n)
		}
		return ast.SkipChildren

	case *ast.Text:
		w.Write(n.Literal)

	case *ast.Code:
		if entering {
			io.WriteString(w, "`")
			w.Write(n.Literal)
			io.WriteString(w, "`")
		}

	case *ast.Emph:
		io.WriteString(w, "*")

	case *ast.Strong:
		io.WriteString(w, "**")

	case *ast.Link:
		// Completely managed inline by the *ast.Paragraph lookahead mechanism above
		return ast.GoToNext
	}

	return ast.GoToNext
}

// ============================================================================
// Table & Word-Wrap Formatting Details
// ============================================================================

func (f *Formatter) renderTable(w io.Writer, table *ast.Table) {
	ast.WalkFunc(table, func(node ast.Node, entering bool) ast.WalkStatus {
		switch n := node.(type) {
		case *ast.TableRow:
			if !entering {
				io.WriteString(w, "|\n")
				if _, ok := n.Parent.(*ast.TableHeader); ok {
					f.renderTableDelimiter(w, n)
				}
			}
		case *ast.TableCell:
			if entering {
				io.WriteString(w, "| ")
				ast.WalkFunc(n, func(child ast.Node, ent bool) ast.WalkStatus {
					if ent && child != n {
						if txt, ok := child.(*ast.Text); ok {
							w.Write(txt.Literal)
						}
					}
					return ast.GoToNext
				})
				io.WriteString(w, " ")
			}
			return ast.SkipChildren
		}
		return ast.GoToNext
	})
	io.WriteString(w, "\n")
}

func (f *Formatter) renderTableDelimiter(w io.Writer, row *ast.TableRow) {
	for _, child := range row.Children {
		if cell, ok := child.(*ast.TableCell); ok {
			switch cell.Align {
			case ast.TableAlignmentLeft:
				io.WriteString(w, "| :--- ")
			case ast.TableAlignmentRight:
				io.WriteString(w, "| ---: ")
			case ast.TableAlignmentCenter:
				io.WriteString(w, "| :---: ")
			default:
				io.WriteString(w, "| --- ")
			}
		}
	}
	io.WriteString(w, "|\n")
}

func (f *Formatter) wordWrap(text string, isListItem bool) string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return ""
	}

	subsequentPrefix := ""
	if isListItem {
		subsequentPrefix = strings.Repeat(" ", f.indent+2)
	}

	var result strings.Builder
	currentLen := f.indent

	result.WriteString(words[0])
	currentLen += len(words[0])

	for _, word := range words[1:] {
		// +1 accounts for the space between words
		if currentLen+1+len(word) > f.LineWidth {
			result.WriteString("\n" + subsequentPrefix + word)
			currentLen = len(subsequentPrefix) + len(word)
		} else {
			result.WriteString(" " + word)
			currentLen += 1 + len(word)
		}
	}
	return result.String()
}
