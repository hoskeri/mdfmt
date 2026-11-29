package mdrender

import (
	"bytes"
	"fmt"

	"github.com/mattn/go-runewidth"
	"github.com/yuin/goldmark/ast"
	extAST "github.com/yuin/goldmark/extension/ast"
)

func (r *render) renderTable(node *extAST.Table) error {
	var (
		columnAligns []extAST.Alignment
		columnWidths []int
		colIndex     int
		cellBuf      bytes.Buffer
	)

	// Walk tree initially to count column widths and alignments.
	for n := node.FirstChild(); n != nil; n = n.NextSibling() {
		if err := ast.Walk(n, func(inner ast.Node, entering bool) (ast.WalkStatus, error) {
			switch tnode := inner.(type) {
			case *extAST.TableRow, *extAST.TableHeader:
				if entering {
					colIndex = 0
				}
			case *extAST.TableCell:
				if entering {
					if _, isHeader := tnode.Parent().(*extAST.TableHeader); isHeader {
						columnAligns = append(columnAligns, tnode.Alignment)
					}

					cellBuf.Reset()
					if err := ast.Walk(tnode, r.mr.newSubRender(&cellBuf, r.source).renderNode); err != nil {
						return ast.WalkStop, err
					}
					cell := escapeTableCellPipes(cellBuf.Bytes())
					width := runewidth.StringWidth(string(cell))
					if len(columnWidths) <= colIndex {
						columnWidths = append(columnWidths, width)
					} else if width > columnWidths[colIndex] {
						columnWidths[colIndex] = width
					}
					colIndex++
					return ast.WalkSkipChildren, nil
				}
			default:
				return ast.WalkStop, fmt.Errorf("detected unexpected tree type %v", tnode.Kind())
			}
			return ast.WalkContinue, nil
		}); err != nil {
			return err
		}
	}

	// Write all according to alignments and width.
	for n := node.FirstChild(); n != nil; n = n.NextSibling() {
		if err := ast.Walk(n, func(inner ast.Node, entering bool) (ast.WalkStatus, error) {
			switch tnode := inner.(type) {
			case *extAST.TableRow:
				if entering {
					colIndex = 0
					_, _ = r.w.Write(newLineChar)
					break
				}

				_, _ = r.w.Write([]byte("|"))
			case *extAST.TableHeader:
				if entering {
					colIndex = 0
					break
				}

				_, _ = r.w.Write([]byte("|\n"))
				for i, align := range columnAligns {
					_, _ = r.w.Write([]byte{'|'})
					width := columnWidths[i]

					left, right := tableHeaderColChar, tableHeaderColChar
					switch align {
					case extAST.AlignLeft:
						left = tableHeaderAlignColChar
					case extAST.AlignRight:
						right = tableHeaderAlignColChar
					case extAST.AlignCenter:
						left, right = tableHeaderAlignColChar, tableHeaderAlignColChar
					}
					_, _ = r.w.Write(left)
					_, _ = r.w.Write(bytes.Repeat(tableHeaderColChar, width))
					_, _ = r.w.Write(right)
				}
				_, _ = r.w.Write([]byte("|"))
			case *extAST.TableCell:
				if !entering {
					break
				}

				width := columnWidths[colIndex]
				align := columnAligns[colIndex]

				if tnode.Parent().Kind() == extAST.KindTableHeader {
					align = extAST.AlignLeft
				}

				cellBuf.Reset()
				if err := ast.Walk(tnode, r.mr.newSubRender(&cellBuf, r.source).renderNode); err != nil {
					return ast.WalkStop, err
				}
				cell := escapeTableCellPipes(cellBuf.Bytes())

				_, _ = r.w.Write([]byte("| "))
				whitespaceWidth := width - runewidth.StringWidth(string(cell))
				switch align {
				default:
					fallthrough
				case extAST.AlignLeft:
					_, _ = r.w.Write(cell)
					_, _ = r.w.Write(bytes.Repeat([]byte{' '}, 1+whitespaceWidth))
				case extAST.AlignCenter:
					first := whitespaceWidth / 2
					_, _ = r.w.Write(bytes.Repeat([]byte{' '}, first))
					_, _ = r.w.Write(cell)
					_, _ = r.w.Write(bytes.Repeat([]byte{' '}, whitespaceWidth-first))
					_, _ = r.w.Write([]byte{' '})
				case extAST.AlignRight:
					_, _ = r.w.Write(bytes.Repeat([]byte{' '}, whitespaceWidth))
					_, _ = r.w.Write(cell)
					_, _ = r.w.Write([]byte{' '})
				}
				colIndex++
				return ast.WalkSkipChildren, nil
			default:
				return ast.WalkStop, fmt.Errorf("detected unexpected tree type %v", tnode.Kind())
			}
			return ast.WalkContinue, nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// escapeTableCellPipes escapes literal '|' bytes so they cannot be read as
// cell separators. GFM requires pipes to be escaped even inside code spans,
// so this is applied to the fully rendered cell content.
func escapeTableCellPipes(b []byte) []byte {
	if !bytes.ContainsRune(b, '|') {
		return b
	}
	out := make([]byte, 0, len(b)+4)
	for i := 0; i < len(b); i++ {
		if b[i] == '|' && (i == 0 || b[i-1] != '\\') {
			out = append(out, '\\')
		}
		out = append(out, b[i])
	}
	return out
}
