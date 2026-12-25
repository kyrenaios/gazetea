package render

import (
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/util"
)

func unescape(s string) string {
	b := util.UnescapePunctuations([]byte(s))
	return string(util.ResolveEntityNames(util.ResolveNumericReferences(b)))
}

const minColumn = 6

func (l *layout) table(n *east.Table, p prefix) {
	type picture struct{ link, alt string }
	var pics []picture
	var rows [][]Line
	cols := len(n.Alignments)
	for r := n.FirstChild(); r != nil; r = r.NextSibling() {
		st := Style{}
		if _, ok := r.(*east.TableHeader); ok {
			st = Style{Bold: true, FG: l.color(8)}
		}
		row := make([]Line, cols)
		i := 0
		for c := r.FirstChild(); c != nil && i < cols; c = c.NextSibling() {
			l.spans(c.(ast.Node), st, &row[i], func(link, alt string) { pics = append(pics, picture{link, alt}) })
			i++
		}
		rows = append(rows, row)
	}
	if cols == 0 {
		return
	}
	// Every column gets what it needs, or a fair part of the room if there
	// isn't enough.
	want := make([]int, cols)
	total := 0
	for i := range want {
		for _, r := range rows {
			want[i] = max(want[i], r[i].Width(), 1)
		}
		total += want[i]
	}
	room := l.room(p) - 3*(cols-1)
	border := Style{FG: l.color(3)}
	switch {
	case total <= room:
	case room < cols*minColumn:
		// Too narrow for columns: show each row as a list.
		for i, r := range rows[1:] {
			if i > 0 {
				l.emit(p, Line{{strings.Repeat("╌", l.room(p)), border}})
			}
			for j, cell := range r {
				if cell.Width() == 0 {
					continue
				}
				var t Line
				if head := rows[0][j]; head.Width() > 0 {
					t = append(append(t, head...), Span{Text: ": "})
				}
				l.wrap(p, append(t, cell...))
			}
		}
		for _, pic := range pics {
			l.image(p, pic.link, pic.alt)
		}
		return
	default:
		left, open := room, cols
		got := make([]int, cols)
		for changed := true; changed; {
			changed = false
			for i, w := range want {
				if got[i] == 0 && w <= left/open {
					got[i] = w
					left -= w
					open--
					changed = open > 0
				}
			}
		}
		for i := range got {
			if got[i] == 0 {
				got[i] = left / open
				left -= got[i]
				open--
			}
		}
		want = got
	}
	for i, r := range rows {
		cells := make([][]Line, cols)
		height := 1
		for j := range r {
			cells[j] = Wrap(r[j], want[j])
			height = max(height, len(cells[j]))
		}
		for y := range height {
			var line Line
			for j := range cells {
				if j > 0 {
					line = append(line, Span{" │ ", border})
				}
				var c Line
				if y < len(cells[j]) {
					c = cells[j][y]
				}
				pad := want[j] - c.Width()
				lead := 0
				switch n.Alignments[j] {
				case east.AlignRight:
					lead = pad
				case east.AlignCenter:
					lead = pad / 2
				}
				line = append(line, Span{Text: strings.Repeat(" ", max(lead, 0))})
				line = append(line, c...)
				line = append(line, Span{Text: strings.Repeat(" ", max(pad-lead, 0))})
			}
			l.emit(p, line)
		}
		if i == 0 {
			var b strings.Builder
			for j, w := range want {
				if j > 0 {
					b.WriteString("─┼─")
				}
				b.WriteString(strings.Repeat("─", w))
			}
			l.emit(p, Line{{b.String(), border}})
		}
	}
	for _, pic := range pics {
		l.image(p, pic.link, pic.alt)
	}
}
