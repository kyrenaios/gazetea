package render

import (
	"fmt"
	"image/color"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"

	"github.com/kyrenaios/gazetea/internal/theme"
)

// Options say how to lay out an article.
type Options struct {
	Width int
	Theme *theme.Theme
	// Base is what relative links are resolved against.
	Base string
	// InlineLinks shows each link's address after it.
	InlineLinks bool
	// ImageRows returns the size in cells of a picture's box for the room
	// there is, or 0 rows to show only its description.
	ImageRows func(url string, maxCols int) (cols, rows int)
}

// Image is where a picture goes in an article.
type Image struct {
	URL, Alt   string
	Line, Col  int
	Cols, Rows int
}

// Article is an article laid out for one width.
type Article struct {
	Lines  []Line
	Images []Image
	Links  []string // the address of link n is Links[n-1]
}

var md = goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote))

type layout struct {
	Options
	Article
	src  []byte
	base *url.URL
}

// prefix is what lines of a block start with, such as a quote's bar.
type prefix struct {
	first, rest Line
	used        *bool // whether first was drawn
}

func (p prefix) add(first, rest Span) prefix {
	f := p.rest
	if p.used != nil && !*p.used {
		f = p.first
		*p.used = true
	}
	return prefix{
		first: append(append(Line{}, f...), first),
		rest:  append(append(Line{}, p.rest...), rest),
		used:  new(bool),
	}
}

// NewArticle lays out Markdown.
func NewArticle(src string, o Options) *Article {
	l := &layout{Options: o, src: []byte(replaceHTML(src))}
	l.base, _ = url.Parse(o.Base)
	doc := md.Parser().Parse(text.NewReader(l.src))
	l.blocks(doc, prefix{}, false)
	for len(l.Lines) > 0 && len(l.Lines[len(l.Lines)-1]) == 0 && !l.imageAt(len(l.Lines)-1) {
		l.Lines = l.Lines[:len(l.Lines)-1]
	}
	return &l.Article
}

func (l *layout) imageAt(line int) bool {
	n := len(l.Images)
	return n > 0 && line < l.Images[n-1].Line+l.Images[n-1].Rows
}

func (l *layout) color(i int) color.Color { return l.Theme.Base[i] }

func (l *layout) emit(p prefix, line Line) {
	pre := p.rest
	if p.used != nil && !*p.used {
		pre = p.first
		*p.used = true
	}
	l.Lines = append(l.Lines, append(append(Line{}, pre...), line...))
}

func (l *layout) room(p prefix) int { return max(l.Width-p.rest.Width(), 4) }

func (l *layout) wrap(p prefix, t Line) {
	for _, line := range Wrap(t, l.room(p)) {
		l.emit(p, line)
	}
}

// gap leaves an empty line between blocks.
func (l *layout) gap(p prefix) {
	if len(l.Lines) > 0 && (p.used == nil || *p.used) {
		l.emit(p, nil)
	}
}

func (l *layout) blocks(n ast.Node, p prefix, tight bool) {
	first := true
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if !first && !tight {
			l.gap(p)
		}
		before := len(l.Lines)
		l.block(c, p, tight)
		if len(l.Lines) > before {
			first = false
		} else if !first && !tight {
			l.Lines = l.Lines[:before-1] // nothing came, so no gap either
		}
	}
}

func (l *layout) block(n ast.Node, p prefix, tight bool) {
	switch n := n.(type) {
	case *ast.Heading:
		st := Style{FG: l.color(8), Bold: true}
		if n.Level > 3 {
			st.FG = l.color(9)
		}
		if n.Level < 3 {
			mark := Span{"▍ ", Style{FG: l.color(9), Bold: true}}
			p = p.add(mark, mark)
		}
		l.inline(n, p, st)
	case *ast.Paragraph, *ast.TextBlock:
		l.inline(n, p, Style{})
	case *ast.Blockquote:
		bar := Span{"▎ ", Style{FG: l.color(12)}}
		l.blocks(n, p.add(bar, bar), false)
	case *ast.List:
		i := n.Start
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			bullet := "• "
			if n.IsOrdered() {
				bullet = fmt.Sprintf("%d. ", i)
				i++
			}
			if c != n.FirstChild() && !n.IsTight {
				l.gap(p)
			}
			q := p.add(Span{bullet, Style{FG: l.color(9)}}, Span{Text: strings.Repeat(" ", Width(bullet))})
			l.blocks(c, q, n.IsTight)
			if !*q.used {
				l.emit(q, nil)
			}
		}
	case *ast.ThematicBreak:
		l.emit(p, Line{{strings.Repeat("─", l.room(p)), Style{FG: l.color(3)}}})
	case *ast.FencedCodeBlock:
		l.code(p, l.raw(n), string(n.Language(l.src)))
	case *ast.CodeBlock:
		l.code(p, l.raw(n), "")
	case *ast.HTMLBlock:
		// replaceHTML left only what isn't a tag it knows.
		if t := strings.TrimSpace(tag.ReplaceAllString(l.raw(n), "")); t != "" {
			l.wrap(p, Line{{Text: t}})
		}
	case *east.Table:
		l.table(n, p)
	case *east.FootnoteList:
		l.emit(p, Line{{strings.Repeat("─", min(12, l.room(p))), Style{FG: l.color(3)}}})
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			fn, ok := c.(*east.Footnote)
			if !ok {
				continue
			}
			mark := fmt.Sprintf("[%d] ", fn.Index)
			l.blocks(fn, p.add(Span{mark, Style{FG: l.color(9)}}, Span{Text: strings.Repeat(" ", Width(mark))}), true)
		}
	default:
		if n.Type() == ast.TypeBlock {
			l.blocks(n, p, tight)
		}
	}
}

func (l *layout) raw(n ast.Node) string {
	var b strings.Builder
	for i := range n.Lines().Len() {
		s := n.Lines().At(i)
		b.Write(s.Value(l.src))
	}
	return b.String()
}

func (l *layout) code(p prefix, src, lang string) {
	bg := l.color(1)
	src = strings.TrimRight(strings.ReplaceAll(src, "\t", "    "), "\n")
	var lexer chroma.Lexer
	if lang != "" {
		lexer = lexers.Get(lang)
	} else {
		lexer = lexers.Analyse(src)
	}
	var t Line
	if lexer != nil {
		if it, err := chroma.Coalesce(lexer).Tokenise(nil, src); err == nil {
			for _, tok := range it.Tokens() {
				t = append(t, Span{tok.Value, l.tokenStyle(tok.Type)})
			}
		}
	}
	if t == nil {
		t = Line{{src, Style{FG: l.color(5)}}}
	}
	w := l.room(p)
	pad := func(line Line) {
		out := Line{{"  ", Style{BG: bg}}}
		for _, s := range line {
			s.BG = bg
			out = append(out, s)
		}
		if n := w - out.Width(); n > 0 {
			out = append(out, Span{strings.Repeat(" ", n), Style{BG: bg}})
		}
		l.emit(p, out)
	}
	pad(nil)
	for _, line := range Wrap(t, max(w-4, 4)) {
		pad(line)
	}
	pad(nil)
}

func (l *layout) tokenStyle(t chroma.TokenType) Style {
	c := 5
	st := Style{}
	switch {
	case t.InCategory(chroma.Comment):
		c, st.Italic = 3, true
	case t.InCategory(chroma.Keyword):
		c = 14
	case t.InSubCategory(chroma.LiteralString):
		c = 11
	case t.InCategory(chroma.Literal):
		c = 9
	case t == chroma.NameFunction || t == chroma.NameClass || t == chroma.NameTag:
		c = 13
	case t == chroma.NameBuiltin || t == chroma.NameAttribute || t == chroma.NameVariable:
		c = 10
	case t.InCategory(chroma.Operator):
		c = 12
	}
	st.FG = l.color(c)
	return st
}

// inline lays out a block's text. Pictures in it go on lines of their own.
func (l *layout) inline(n ast.Node, p prefix, st Style) {
	var t Line
	picture := false // whether one was just drawn
	flush := func() {
		blank := true
		for _, s := range t {
			blank = blank && strings.TrimSpace(s.Text) == ""
		}
		if !blank {
			// A picture leaves spaces and breaks around it.
			t[0].Text = strings.TrimLeft(t[0].Text, " \n")
			if picture {
				l.emit(p, nil)
			}
			l.wrap(p, t)
			picture = false
		}
		t = nil
	}
	l.spans(n, st, &t, func(link, alt string) {
		flush()
		before := len(l.Images)
		l.image(p, link, alt)
		picture = len(l.Images) > before
	})
	flush()
}

func (l *layout) image(p prefix, link, alt string) {
	link = l.resolve(link)
	cols, rows := 0, 0
	if l.ImageRows != nil {
		cols, rows = l.ImageRows(link, l.room(p))
	}
	alt = strings.TrimSpace(alt)
	if rows > 0 {
		if len(l.Lines) > 0 && len(l.Lines[len(l.Lines)-1]) > len(p.rest) {
			l.emit(p, nil)
		}
		line := len(l.Lines)
		for range rows {
			l.emit(p, nil)
		}
		l.Images = append(l.Images, Image{link, alt, line, p.rest.Width() + (l.room(p)-cols)/2, cols, rows})
		if alt != "" {
			for _, line := range Wrap(Line{{alt, Style{FG: l.color(4), Italic: true}}}, l.room(p)) {
				pad := strings.Repeat(" ", (l.room(p)-line.Width())/2)
				l.emit(p, append(Line{{Text: pad}}, line...))
			}
		}
		return
	}
	if rows < 0 { // a tracking pixel
		return
	}
	label := alt
	if label == "" {
		label = "picture"
	}
	l.Links = append(l.Links, link)
	l.wrap(p, Line{{"▣ " + label, Style{FG: l.color(13), Italic: true, Link: len(l.Links)}}})
}

func (l *layout) resolve(s string) string {
	if l.base == nil {
		return s
	}
	u, err := l.base.Parse(strings.TrimSpace(s))
	if err != nil {
		return s
	}
	return u.String()
}

func (l *layout) link(dest string, n ast.Node, st Style, t *Line, image func(string, string)) {
	dest = l.resolve(dest)
	l.Links = append(l.Links, dest)
	st.FG, st.Underline, st.Link = l.color(13), true, len(l.Links)
	before := len(l.Images)
	at := len(*t)
	if n != nil {
		l.spans(n, st, t, image)
	} else {
		*t = append(*t, Span{dest, st})
		return
	}
	if len(l.Images) > before || len(*t) < at {
		return // the link is a picture
	}
	var label strings.Builder
	for _, s := range (*t)[at:] {
		label.WriteString(s.Text)
	}
	if strings.TrimSpace(label.String()) == "" {
		return
	}
	if l.InlineLinks && label.String() != dest {
		plain := st
		plain.Underline = false
		*t = append(*t, Span{" (" + dest + ")", plain})
	}
}

func wideRune(r rune) bool { return r > 0x2e7f && Width(string(r)) == 2 }

func (l *layout) spans(n ast.Node, st Style, t *Line, image func(link, alt string)) {
	add := func(s string, st Style) { *t = append(*t, Span{s, st}) }
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *ast.Text:
			s := string(c.Segment.Value(l.src))
			if !c.IsRaw() {
				s = unescape(s)
			}
			add(s, st)
			if c.HardLineBreak() {
				add("\n", st)
			} else if c.SoftLineBreak() {
				// Chinese has no spaces between words, so a line break in the
				// source isn't one either.
				last, _ := utf8.DecodeLastRuneInString(s)
				next := ' '
				if nt, ok := c.NextSibling().(*ast.Text); ok {
					next, _ = utf8.DecodeRune(nt.Segment.Value(l.src))
				}
				if !wideRune(last) || !wideRune(next) {
					add(" ", st)
				}
			}
		case *ast.String:
			add(string(c.Value), st)
		case *ast.Emphasis:
			s := st
			if c.Level > 1 {
				s.Bold = true
			} else {
				s.Italic = true
			}
			l.spans(c, s, t, image)
		case *east.Strikethrough:
			s := st
			s.Strike = true
			l.spans(c, s, t, image)
		case *ast.CodeSpan:
			s := st
			s.BG = l.color(1)
			if s.Link == 0 {
				s.FG = l.color(12)
			}
			var b strings.Builder
			for k := c.FirstChild(); k != nil; k = k.NextSibling() {
				if x, ok := k.(*ast.Text); ok {
					b.Write(x.Segment.Value(l.src))
				}
			}
			add(strings.ReplaceAll(b.String(), "\n", " "), s)
		case *ast.Link:
			l.link(unescape(string(c.Destination)), c, st, t, image)
		case *ast.AutoLink:
			dest := string(c.URL(l.src))
			if c.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(dest, "mailto:") {
				dest = "mailto:" + dest
			}
			l.link(dest, nil, st, t, image)
		case *ast.Image:
			var alt Line
			l.spans(c, Style{}, &alt, func(string, string) {})
			var b strings.Builder
			for _, s := range alt {
				b.WriteString(strings.ReplaceAll(s.Text, "\n", " "))
			}
			image(unescape(string(c.Destination)), b.String())
		case *east.FootnoteLink:
			add(fmt.Sprintf("[%d]", c.Index), Style{FG: l.color(9)})
		case *east.TaskCheckBox:
			if c.IsChecked {
				add("☑ ", st)
			} else {
				add("☐ ", st)
			}
		case *ast.RawHTML, *east.FootnoteBacklink:
		default:
			l.spans(c, st, t, image)
		}
	}
}
