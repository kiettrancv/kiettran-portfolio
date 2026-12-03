package importer

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
	"go.yaml.in/yaml/v4/plugin/loaderlimits"
	_ "golang.org/x/image/webp"
	"golang.org/x/net/html"
)

const (
	maxText      = 1 << 20
	maxRows      = 100
	maxTableRows = 1000
	maxColumns   = 64
)

var errTextLimit = errors.New("Extracted text exceeds 1 MiB. Split the source into smaller files.")

type Candidate struct {
	Kind    string            `json:"kind" yaml:"kind"`
	Title   string            `json:"title" yaml:"title"`
	Slug    string            `json:"slug,omitempty" yaml:"slug,omitempty"`
	Summary string            `json:"summary,omitempty" yaml:"summary,omitempty"`
	Body    string            `json:"body,omitempty" yaml:"body,omitempty"`
	Fields  map[string]string `json:"fields,omitempty" yaml:"fields,omitempty"`
}

type envelope struct {
	Version int         `json:"version" yaml:"version"`
	Records []Candidate `json:"records" yaml:"records"`
}

type extraction struct {
	Text       string
	Candidates []Candidate
}

type parser func(context.Context, []byte, bool) (extraction, error)

var parsers = map[string]parser{
	".txt": textSource, ".md": textSource, ".markdown": textSource,
	".json": jsonSource, ".yaml": yamlSource, ".yml": yamlSource, ".csv": csvSource,
	".html": htmlSource, ".htm": htmlSource, ".docx": docxSource, ".xlsx": xlsxSource,
	".pdf": pdfSource, ".png": raster("png"), ".jpg": raster("jpeg"), ".jpeg": raster("jpeg"), ".webp": raster("webp"),
}

func parse(ctx context.Context, name string, data []byte, structured bool) (extraction, error) {
	if err := ctx.Err(); err != nil {
		return extraction{}, err
	}
	format := strings.ToLower(path.Ext(name))
	read, ok := parsers[format]
	if !ok {
		return extraction{}, errors.New("Unsupported file type. Convert the source to TXT, DOCX or CSV and retry.")
	}
	if len(data) == 0 {
		return extraction{}, errors.New("The source file is empty.")
	}
	sniff := http.DetectContentType(data)
	switch format {
	case ".docx", ".xlsx":
		if sniff != "application/zip" {
			return extraction{}, errors.New("Expected an Office ZIP document.")
		}
	case ".pdf":
		if sniff != "application/pdf" {
			return extraction{}, errors.New("Expected a PDF document.")
		}
	case ".png", ".jpg", ".jpeg", ".webp":
		if !strings.HasPrefix(sniff, "image/") {
			return extraction{}, errors.New("The source does not contain the expected image format.")
		}
	default:
		data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
		if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
			return extraction{}, errors.New("Expected a UTF-8 text source.")
		}
		if len(data) > maxText {
			return extraction{}, errTextLimit
		}
	}
	return read(ctx, data, structured)
}

func cleanText(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\t' && r != '\n' {
			return -1
		}
		return r
	}, s))
}

func textSource(_ context.Context, data []byte, _ bool) (extraction, error) {
	return extraction{Text: cleanText(string(data))}, nil
}

func finishStructured(data []byte, input envelope) (extraction, error) {
	if input.Version != 1 || len(input.Records) == 0 || len(input.Records) > maxRows {
		return extraction{}, errors.New("Structured input needs version 1 and 1–100 records.")
	}
	return extraction{Text: cleanText(string(data)), Candidates: input.Records}, nil
}

func jsonSource(_ context.Context, data []byte, structured bool) (extraction, error) {
	if !structured {
		return textSource(context.Background(), data, false)
	}
	shape := json.NewDecoder(bytes.NewReader(data))
	if err := checkJSON(shape, 0); err != nil {
		return extraction{}, err
	}
	if _, err := shape.Token(); !errors.Is(err, io.EOF) {
		return extraction{}, errors.New("Submit exactly one JSON document.")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var input envelope
	if err := d.Decode(&input); err != nil {
		return extraction{}, errors.New("JSON does not match the version 1 record schema.")
	}
	return finishStructured(data, input)
}

func checkJSON(d *json.Decoder, depth int) error {
	if depth > 12 {
		return errors.New("JSON is nested too deeply.")
	}
	tok, err := d.Token()
	if err != nil {
		return errors.New("Invalid JSON document.")
	}
	switch tok {
	case json.Delim('{'):
		seen := make(map[string]bool)
		for d.More() {
			key, err := d.Token()
			name, ok := key.(string)
			if err != nil || !ok || seen[strings.ToLower(name)] || len(seen) >= 128 {
				return errors.New("JSON contains duplicate keys or too many object fields.")
			}
			seen[strings.ToLower(name)] = true
			if err := checkJSON(d, depth+1); err != nil {
				return err
			}
		}
	case json.Delim('['):
		for count := 0; d.More(); count++ {
			if count >= maxRows {
				return errors.New("JSON contains too many records.")
			}
			if err := checkJSON(d, depth+1); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	if _, err := d.Token(); err != nil {
		return errors.New("Invalid JSON document.")
	}
	return nil
}

func yamlSource(_ context.Context, data []byte, structured bool) (extraction, error) {
	if !structured {
		return textSource(context.Background(), data, false)
	}
	options := []yaml.Option{yaml.WithKnownFields(), yaml.WithUniqueKeys(), yaml.WithPlugin(loaderlimits.New(loaderlimits.DepthValue(12), loaderlimits.AliasValue(0)))}
	var doc yaml.Node
	if err := yaml.Load(data, &doc, options...); err != nil {
		return extraction{}, errors.New("Malformed or overly nested YAML document.")
	}
	if err := checkYAML(&doc); err != nil {
		return extraction{}, err
	}
	var input envelope
	if err := yaml.Load(data, &input, options...); err != nil {
		return extraction{}, errors.New("YAML does not match the version 1 record schema.")
	}
	return finishStructured(data, input)
}

func checkYAML(node *yaml.Node) error {
	if node.Kind == yaml.AliasNode || node.Anchor != "" || node.Style&yaml.TaggedStyle != 0 || node.Tag == "!!merge" {
		return errors.New("YAML anchors, aliases, merge keys and custom tags are unsupported.")
	}
	if node.Kind == yaml.MappingNode {
		seen := make(map[string]bool)
		for i := 0; i < len(node.Content); i += 2 {
			key := node.Content[i]
			if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || seen[key.Value] || len(seen) >= 128 {
				return errors.New("YAML keys must be unique strings.")
			}
			seen[key.Value] = true
		}
	}
	for _, child := range node.Content {
		if err := checkYAML(child); err != nil {
			return err
		}
	}
	return nil
}

func csvSource(ctx context.Context, data []byte, structured bool) (extraction, error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	var table [][]string
	for len(table) <= maxTableRows {
		if err := ctx.Err(); err != nil {
			return extraction{}, err
		}
		cols, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return extraction{}, errors.New("Invalid CSV. Check quotes and column separators.")
		}
		if len(cols) > maxColumns {
			return extraction{}, errors.New("Tables can contain at most 64 columns.")
		}
		table = append(table, cols)
	}
	if len(table) > maxTableRows {
		return extraction{}, errors.New("Tables can contain at most 1,000 rows.")
	}
	if !structured {
		return extraction{Text: cleanText(string(data))}, nil
	}
	proposals, err := mappedTable(table)
	return extraction{Text: cleanText(string(data)), Candidates: proposals}, err
}

func mappedTable(table [][]string) ([]Candidate, error) {
	if len(table) < 2 || len(table) > maxRows+1 {
		return nil, errors.New("Structured tables need a header and 1–100 content rows.")
	}
	seen := make(map[string]bool)
	headers := make([]string, len(table[0]))
	for i, field := range table[0] {
		key := strings.ToLower(strings.TrimSpace(field))
		if seen[key] {
			return nil, errors.New("Table columns must have unique names.")
		}
		switch key {
		case "kind", "title", "slug", "summary", "body":
		default:
			if !strings.HasPrefix(key, "field.") || len(key) <= len("field.") {
				return nil, errors.New("Use kind, title, slug, summary, body or field.<key> headings.")
			}
		}
		seen[key] = true
		headers[i] = key
	}
	if !seen["kind"] || !seen["title"] {
		return nil, errors.New("Structured tables need kind and title columns.")
	}
	var out []Candidate
	for _, row := range table[1:] {
		if len(row) > len(headers) {
			return nil, errors.New("A row has more values than column headings.")
		}
		c := Candidate{Fields: make(map[string]string)}
		for i, value := range row {
			switch key := headers[i]; key {
			case "kind":
				c.Kind = value
			case "title":
				c.Title = value
			case "slug":
				c.Slug = value
			case "summary":
				c.Summary = value
			case "body":
				c.Body = value
			default:
				c.Fields[strings.TrimPrefix(key, "field.")] = value
			}
		}
		out = append(out, c)
	}
	return out, nil
}

func htmlSource(ctx context.Context, data []byte, _ bool) (extraction, error) {
	z := html.NewTokenizer(bytes.NewReader(data))
	z.SetMaxBuf(maxText + 1)
	var out textBuilder
	var skipped string
	depth := 0
	for {
		if err := ctx.Err(); err != nil {
			return extraction{}, err
		}
		switch z.Next() {
		case html.ErrorToken:
			if !errors.Is(z.Err(), io.EOF) {
				return extraction{}, errors.New("Could not read the HTML source.")
			}
			return extraction{Text: cleanText(out.String())}, nil
		case html.StartTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if skipped == "head" && tag == "body" {
				skipped, depth = "", 0
			}
			if skipped == tag {
				depth++
			}
			if skipped != "" {
				continue
			}
			switch tag {
			case "head", "script", "style", "template", "noscript", "iframe", "object", "svg":
				skipped = tag
				depth = 1
			case "p", "div", "br", "li", "tr", "h1", "h2", "h3", "h4", "blockquote", "section", "article":
				out.add("\n")
			case "td", "th":
				out.add("\t")
			}
		case html.SelfClosingTagToken:
			name, _ := z.TagName()
			if skipped == "" && string(name) == "br" {
				out.add("\n")
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			if skipped == string(name) {
				depth--
				if depth == 0 {
					skipped = ""
				}
			}
		case html.TextToken:
			if skipped == "" {
				out.add(string(z.Text()))
			}
		}
		if out.err != nil {
			return extraction{}, out.err
		}
	}
}

type textBuilder struct {
	strings.Builder
	err error
}

func (b *textBuilder) add(s string) {
	if b.err != nil {
		return
	}
	if b.Len()+len(s) > maxText {
		b.err = errTextLimit
		return
	}
	b.WriteString(s)
}

func raster(want string) parser {
	return func(_ context.Context, data []byte, _ bool) (extraction, error) {
		config, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || format != want {
			return extraction{}, errors.New("The file does not contain the expected image format.")
		}
		if config.Width <= 0 || config.Height <= 0 || config.Width > 4096 || config.Height > 4096 {
			return extraction{}, errors.New("Use an image with dimensions up to 4096 × 4096 pixels.")
		}
		if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
			return extraction{}, errors.New("The image data is invalid or truncated.")
		}
		return extraction{Text: fmt.Sprintf("Verified %s image, %d × %d pixels.", strings.ToUpper(want), config.Width, config.Height)}, nil
	}
}
