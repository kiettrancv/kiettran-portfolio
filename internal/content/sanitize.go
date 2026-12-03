package content

import (
	"html/template"

	"github.com/microcosm-cc/bluemonday"
)

var policy = func() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements("h1", "h2", "h3", "h4", "h5", "h6", "p", "br", "hr", "strong", "em", "del", "blockquote", "ul", "ol", "li", "pre", "code", "table", "thead", "tbody", "tr", "th", "td", "a")
	p.AllowAttrs("href", "title").OnElements("a")
	p.AllowAttrs("class").Matching(bluemonday.SpaceSeparatedTokens).OnElements("code")
	p.AllowAttrs("start").OnElements("ol")
	p.AllowStandardURLs()
	p.RequireNoReferrerOnLinks(true)
	return p
}()

func safeHTML(rendered string) template.HTML {
	return template.HTML(policy.Sanitize(rendered))
}
