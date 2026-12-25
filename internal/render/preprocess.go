package render

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"github.com/kyrenaios/gazetea/internal/feed"
)

var (
	tag       = regexp.MustCompile(`(?s)</?[a-zA-Z][a-zA-Z0-9]*(?:\s(?:[^<>"']|"[^"]*"|'[^']*')*)?/?>|<!--.*?-->`)
	htmlTable = regexp.MustCompile(`(?is)<table[\s>].*?</table>`)
)

// spreadLink is a link around several paragraphs, which Markdown doesn't have
// but bulletty writes. The text can't hold another such link.
var spreadLink = regexp.MustCompile(`(?m)^([ >]*)\[[ \t]*\n((?:[^\n]*\n){1,120}?)[ >]*\]\((\S+?)(?: "[^"\n]*")?\)`)

// splitLinks moves the link of a [spreadLink] below its text.
func splitLinks(s string) string {
	return spreadLink.ReplaceAllString(s, "$1\n$2$1\n$1[↗ Open link](<$3>)")
}

// replaceHTML turns HTML left in the Markdown into Markdown. bulletty leaves
// many tags as they are, such as pictures with a size.
func replaceHTML(src string) string {
	var out, text strings.Builder
	flush := func() {
		s := text.String()
		text.Reset()
		if strings.Contains(s, "<") {
			s = htmlTable.ReplaceAllStringFunc(s, func(t string) string { return "\n\n" + feed.ToMarkdown(t, "") + "\n\n" })
			s = replaceTags(s)
		}
		if strings.Contains(s, "[\n") {
			s = splitLinks(s)
		}
		out.WriteString(s)
	}
	fence := ""
	for _, line := range strings.SplitAfter(src, "\n") {
		t := strings.TrimLeft(line, " >")
		switch {
		case fence == "" && (strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")):
			flush()
			fence = t[:len(t)-len(strings.TrimLeft(t, t[:1]))]
			out.WriteString(line)
		case fence != "":
			out.WriteString(line)
			if s := strings.TrimSpace(t); strings.HasPrefix(s, fence) && strings.Trim(s, fence[:1]) == "" {
				fence = ""
			}
		default:
			text.WriteString(line)
		}
	}
	flush()
	return out.String()
}

func mdURL(u string) string {
	return "<" + strings.NewReplacer("<", "%3C", ">", "%3E", "\n", "", " ", "%20").Replace(strings.TrimSpace(u)) + ">"
}

func replaceTags(s string) string {
	var out strings.Builder
	var links []string // the open <a> tags' addresses
	pos := 0
	for _, m := range tag.FindAllStringIndex(s, -1) {
		if m[0] < pos {
			continue
		}
		out.WriteString(s[pos:m[0]])
		pos = m[1]
		raw := s[m[0]:m[1]]
		// Leave code spans alone.
		lineStart := strings.LastIndexByte(s[:m[0]], '\n') + 1
		if strings.Count(s[lineStart:m[0]], "`")%2 == 1 && strings.Contains(s[m[1]:], "`") {
			out.WriteString(raw)
			continue
		}
		z := html.NewTokenizer(strings.NewReader(raw))
		tt := z.Next()
		t := z.Token()
		attr := map[string]string{}
		for _, a := range t.Attr {
			attr[a.Key] = a.Val
		}
		closing := tt == html.EndTagToken
		switch t.Data {
		case "img":
			src := attr["src"]
			if src == "" || strings.HasPrefix(src, "data:") {
				src = attr["data-src"]
			}
			if src == "" || attr["width"] == "1" || attr["height"] == "1" {
				continue
			}
			alt := strings.NewReplacer("[", "(", "]", ")", "\n", " ", "\\", "").Replace(attr["alt"])
			out.WriteString("![" + alt + "](" + mdURL(src) + ")")
		case "iframe", "embed":
			if src := attr["src"]; src != "" && !closing {
				out.WriteString("\n\n" + feed.EmbedLink(src) + "\n\n")
			}
		case "a":
			if closing {
				if n := len(links); n > 0 {
					if links[n-1] != "" {
						out.WriteString("](" + mdURL(links[n-1]) + ")")
					}
					links = links[:n-1]
				}
			} else {
				links = append(links, attr["href"])
				if attr["href"] != "" {
					out.WriteString("[")
				}
			}
		case "br":
			out.WriteString("\\\n")
		case "em", "i":
			out.WriteString("*")
		case "strong", "b":
			out.WriteString("**")
		case "code", "kbd", "samp":
			out.WriteString("`")
		case "sup":
			if !closing {
				out.WriteString("^")
			}
		case "p", "div", "center", "figure", "figcaption", "details", "summary", "section", "blockquote", "pre":
			out.WriteString("\n\n")
		case "script", "style":
			if !closing {
				if i := strings.Index(strings.ToLower(s[pos:]), "</"+t.Data); i >= 0 {
					pos += i
				}
			}
		}
	}
	if pos < len(s) {
		out.WriteString(s[pos:])
	}
	return out.String()
}
