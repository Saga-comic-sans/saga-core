package patients

import (
	"html"
	"net/url"
	"strings"

	xhtml "golang.org/x/net/html"
)

// allowedTags are the record editor's tags.
var allowedTags = map[string]bool{"h3": true, "p": true, "strong": true, "em": true, "ul": true, "ol": true, "li": true, "br": true, "a": true}

// dropContent are elements whose text is not kept either.
var dropContent = map[string]bool{"script": true, "style": true, "iframe": true, "object": true, "embed": true, "template": true, "noscript": true, "textarea": true, "title": true}

var linkSchemes = map[string]bool{"http": true, "https": true, "mailto": true}

// Sanitize keeps only h3, p, strong, em, ul, ol, li, br and a[href] (http,
// https and mailto links). Other tags are removed with their attributes; their
// text stays, except inside script, style and similar elements. Text is
// re-escaped, so the output never carries markup the editor cannot make.
func Sanitize(in string) string {
	z := xhtml.NewTokenizer(strings.NewReader(in))
	var b strings.Builder
	skip := 0 // depth inside a dropContent element
	for {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			return b.String()
		}
		t := z.Token()
		switch tt {
		case xhtml.TextToken:
			if skip == 0 {
				b.WriteString(html.EscapeString(t.Data))
			}
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			if dropContent[t.Data] {
				if tt == xhtml.StartTagToken {
					skip++
				}
				continue
			}
			if skip > 0 || !allowedTags[t.Data] {
				continue
			}
			switch t.Data {
			case "br":
				b.WriteString("<br>")
			case "a":
				b.WriteString("<a")
				for _, at := range t.Attr {
					if at.Namespace == "" && at.Key == "href" && safeLink(at.Val) {
						b.WriteString(` href="` + html.EscapeString(at.Val) + `"`)
						break
					}
				}
				b.WriteString(">")
			default:
				b.WriteString("<" + t.Data + ">")
			}
		case xhtml.EndTagToken:
			if dropContent[t.Data] {
				if skip > 0 {
					skip--
				}
				continue
			}
			if skip == 0 && allowedTags[t.Data] && t.Data != "br" {
				b.WriteString("</" + t.Data + ">")
			}
		}
	}
}

func safeLink(v string) bool {
	u, err := url.Parse(strings.TrimSpace(v))
	return err == nil && linkSchemes[strings.ToLower(u.Scheme)]
}
