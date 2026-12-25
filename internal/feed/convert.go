package feed

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/strikethrough"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/table"
	xhtml "golang.org/x/net/html"
)

var conv = func() *converter.Converter {
	c := converter.NewConverter(converter.WithPlugins(
		base.NewBasePlugin(),
		commonmark.NewCommonmarkPlugin(),
		strikethrough.NewStrikethroughPlugin(),
		table.NewTablePlugin(table.WithHeaderPromotion(true), table.WithSpanCellBehavior(table.SpanBehaviorEmpty)),
	))
	// Videos and other embeds can't be shown, so link to them.
	c.Register.RendererFor("iframe", converter.TagTypeInline, func(_ converter.Context, w converter.Writer, n *xhtml.Node) converter.RenderStatus {
		for _, a := range n.Attr {
			if a.Key == "src" && a.Val != "" {
				_, _ = w.WriteString("\n\n" + EmbedLink(a.Val) + "\n\n")
			}
		}
		return converter.RenderSuccess
	}, converter.PriorityEarly)
	return c
}()

// EmbedLink returns a Markdown link for something embedded in a page.
func EmbedLink(src string) string {
	if strings.HasPrefix(src, "//") {
		src = "https:" + src
	}
	host := src
	if u, err := url.Parse(src); err == nil && u.Host != "" {
		host = strings.TrimPrefix(u.Host, "www.")
	}
	return "[▶ " + host + "](<" + strings.NewReplacer("<", "%3C", ">", "%3E", "\n", "").Replace(src) + ">)"
}

// ToMarkdown converts an article's HTML. Relative links are resolved against
// link.
func ToMarkdown(src, link string) string {
	var opts []converter.ConvertOptionFunc
	if link != "" {
		opts = append(opts, converter.WithDomain(link))
	}
	out, err := conv.ConvertString(src, opts...)
	if err != nil {
		return PlainText(src)
	}
	return strings.TrimSpace(out)
}

// PlainText returns the text of an HTML fragment on one line.
func PlainText(src string) string {
	var b strings.Builder
	skip := 0
	z := xhtml.NewTokenizer(strings.NewReader(src))
	for {
		switch tt := z.Next(); tt {
		case xhtml.ErrorToken:
			return CleanLine(b.String())
		case xhtml.TextToken:
			if skip == 0 {
				b.WriteString(html.UnescapeString(string(z.Raw())))
			}
		case xhtml.StartTagToken, xhtml.EndTagToken, xhtml.SelfClosingTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "script", "style":
				if tt == xhtml.StartTagToken {
					skip++
				} else if tt == xhtml.EndTagToken && skip > 0 {
					skip--
				}
			case "p", "div", "br", "li", "h1", "h2", "h3", "h4", "tr", "td", "figcaption", "blockquote":
				b.WriteByte(' ')
			}
		}
	}
}

var spaces = regexp.MustCompile(`\s+`)

// CleanLine puts s on one line and drops control characters, which a feed
// could use to send commands to the terminal.
func CleanLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	return strings.TrimSpace(spaces.ReplaceAllString(s, " "))
}

// Truncate cuts s to at most n characters.
func Truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}
