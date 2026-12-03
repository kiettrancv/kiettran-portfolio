package content

import (
	"bytes"
	"html/template"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

var markdown = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough))

// Markdown uses Goldmark's safe defaults. The link policy also removes images,
// which are represented by managed assets so embeds cannot phone home.
func Markdown(input string) template.HTML {
	var rendered bytes.Buffer
	if err := markdown.Convert([]byte(input), &rendered); err != nil {
		return ""
	}
	return safeHTML(rendered.String())
}
