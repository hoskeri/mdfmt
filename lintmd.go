package lintmd

import (
	"fmt"
	"io"
	"strings"

	"github.com/gomarkdown/markdown/ast"
	"github.com/gomarkdown/markdown/parser"
)

// Formatter manages configuration and state for formatting Markdown text.
type Formatter struct {
	LineWidth int
}

// New creates a new Formatter with the given configuration.
func New(lineWidth int) *Formatter {
	return &Formatter{
		LineWidth: lineWidth,
	}
}

// Format reads raw Markdown from r, normalizes its structure, and writes the output to w.
func (f *Formatter) Format(r io.Reader, w io.Writer) error {
	// 1. Slurp data from reader
	input, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("failed to read markdown input: %w", err)
	}

	// 2. Parse into AST with tables and fenced code enabled
	extensions := parser.CommonExtensions | parser.FencedCode
	p := parser.NewWithExtensions(extensions)
	root := p.Parse(input)

	// 3. Mutate the AST in-place
	f.optimizeAST(root)

	// 4. Serialize the normalized AST back to text
	if err := f.writeAST(root, w); err != nil {
		return fmt.Errorf("failed to write formatted markdown: %w", err)
	}

	return nil
}

func (f *Formatter) optimizeAST(root ast.Node) {
	ast.WalkFunc(root, func(node ast.Node, entering bool) ast.WalkStatus {
		if !entering {
			return ast.GoToNext
		}

		switch n := node.(type) {
		case *ast.Paragraph:
			// Rule 2: Word wrap paragraphs by rolling children text segments into one.
			var fullText strings.Builder
			ast.WalkFunc(n, func(child ast.Node, entering bool) ast.WalkStatus {
				if entering {
					if textNode, ok := child.(*ast.Text); ok {
						fullText.Write(textNode.Literal)
					}
				}
				return ast.GoToNext
			})

			cleanedText := strings.Join(strings.Fields(fullText.String()), " ")
			wrappedText := f.wordWrap(cleanedText)

			n.Children = []ast.Node{&ast.Text{Leaf: ast.Leaf{Literal: []byte(wrappedText)}}}
			return ast.SkipChildren

		case *ast.Table:
			// Ensure table blocks are completely skipped during paragraph transformations
			return ast.SkipChildren
		}

		return ast.GoToNext
	})
}

func (f *Formatter) writeAST(root ast.Node, w io.Writer) error {
	var indent int
	var err error

	// Helper function to handle stream errors cleanly inside WalkFunc
	write := func(s string) {
		if err != nil {
			return
		}
		_, err = io.WriteString(w, s)
	}

	ast.WalkFunc(root, func(node ast.Node, entering bool) ast.WalkStatus {
		if err != nil {
			return ast.Terminate
		}

		switch n := node.(type) {
		case *ast.Heading:
			if entering {
				// Rule 1: Normalize space between octothorpes and header string
				write(fmt.Sprintf("%s ", strings.Repeat("#", n.Level)))
			} else {
				write("\n\n")
			}

		case *ast.Paragraph:
			if entering {
				write(string(n.Children[0].(*ast.Text).Literal))
			} else {
				if _, isListItem := n.Parent.(*ast.ListItem); !isListItem {
					write("\n\n")
				}
			}

		case *ast.List:
			if entering {
				if indent > 0 {
					indent += 2 // Rule 3: Enforce strict 2-space padding for sub-lists
				}
			} else {
				if indent > 0 {
					indent -= 2
				}
				if indent == 0 {
					write("\n")
				}
			}

		case *ast.ListItem:
			if entering {
				prefix := strings.Repeat(" ", indent)
				write(fmt.Sprintf("%s* ", prefix))
			} else {
				write("\n")
			}

		case *ast.CodeBlock:
			if entering {
				// Rule 2B: Leaves raw layout completely pristine inside fences
				write(fmt.Sprintf("```%s\n%s```\n\n", string(n.Info), string(n.Literal)))
			}

		case *ast.Table:
			// Basic block rendering representation for markdown tables
			if entering {
				f.renderTable(n, w)
			}
			return ast.SkipChildren

		case *ast.Text:
			if _, ok := n.Parent.(*ast.Paragraph); !ok {
				write(string(n.Literal))
			}
		}
		return ast.GoToNext
	})

	return err
}

func (f *Formatter) renderTable(table *ast.Table, w io.Writer) {
	// A standard, clean implementation of GFM Table construction from node iterations
	ast.WalkFunc(table, func(node ast.Node, entering bool) ast.WalkStatus {
		switch n := node.(type) {
		case *ast.TableRow:
			if !entering {
				io.WriteString(w, "|\n")
				if _, ok := n.Parent.(*ast.TableHead); ok {
					// Generate the dynamic text delimiter row alignment indicators
					f.renderTableDelimiter(n, w)
				}
			}
		case *ast.TableCell:
			if entering {
				io.WriteString(w, "| ")
				ast.WalkFunc(n, func(child ast.Node, ent bool) ast.WalkStatus {
					if ent {
						if txt, ok := child.(*ast.Text); ok {
							io.WriteString(w, string(txt.Literal))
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

func (f *Formatter) renderTableDelimiter(row *ast.TableRow, w io.Writer) {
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

func (f *Formatter) wordWrap(text string) string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return ""
	}
	var result strings.Builder
	currentLen := 0

	for _, word := range words {
		if currentLen+len(word)+1 > f.LineWidth {
			result.WriteString("\n" + word)
			currentLen = len(word)
		} else {
			if currentLen > 0 {
				result.WriteString(" ")
				currentLen++
			}
			result.WriteString(word)
			currentLen += len(word)
		}
	}
	return result.String()
}
