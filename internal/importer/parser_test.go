package importer

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if RunWorker(os.Args[1:], os.Stdin, os.Stdout) {
		return
	}
	os.Exit(m.Run())
}

func TestLocalParsers(t *testing.T) {
	var raster bytes.Buffer
	if err := png.Encode(&raster, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 1, 1)), nil); err != nil {
		t.Fatal(err)
	}
	// One synthetic opaque pixel encoded as lossless WebP.
	webp, err := base64.StdEncoding.DecodeString("UklGRh4AAABXRUJQVlA4TBEAAAAvAAAAAAdQxHqVrf+BiOh/AAA=")
	if err != nil {
		t.Fatal(err)
	}
	xlsx := archive(t, map[string]string{
		"xl/workbook.xml":          `<workbook/>`,
		"xl/sharedStrings.xml":     `<sst><si><t>kind</t></si><si><t>title</t></si><si><t>skills</t></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row><row><c r="A2" t="s"><v>2</v></c><c r="B2" t="inlineStr"><is><t>Docker</t></is></c></row></sheetData></worksheet>`,
	})
	tests := []struct {
		name, included string
		data           []byte
		structured     bool
	}{
		{"editorial.txt", "Đoạn văn thử nghiệm", []byte("\xef\xbb\xbfĐoạn văn thử nghiệm\r\nInfrastructure"), false},
		{"case-study.md", "# Docker", []byte("# Docker\nA case study"), false},
		{"skills.json", "Docker", []byte(`{"version":1,"records":[{"kind":"skills","title":"Docker"}]}`), true},
		{"skills.yaml", "Docker", []byte("version: 1\nrecords:\n  - kind: skills\n    title: Docker\n"), true},
		{"skills.csv", "Docker", []byte("kind,title\nskills,Docker\n"), true},
		{"skills.xlsx", "Docker", xlsx, true},
		{"resume.docx", "Docker", archive(t, map[string]string{"word/document.xml": `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Docker</w:t></w:r></w:p></w:body></w:document>`}), false},
		{"resume.pdf", "Docker", makePDF(), false},
		{"skills.html", "Docker", []byte(`<html><head><title>Hidden metadata</title></head><body><p>Docker</p><script>Hidden script</script><style>Hidden style</style></body></html>`), false},
		{"diagram.png", "Verified PNG image", raster.Bytes(), false},
		{"diagram.jpg", "Verified JPEG image", jpg.Bytes(), false},
		{"diagram.webp", "Verified WEBP image", webp, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := parse(context.Background(), tt.name, tt.data, tt.structured)
			if err != nil || !strings.Contains(r.Text, tt.included) || strings.Contains(r.Text, "Hidden") {
				t.Fatalf("invalid extraction: %v %q", err, r.Text)
			}
			if tt.structured && (len(r.Candidates) != 1 || r.Candidates[0].Title != "Docker") {
				t.Fatalf("unexpected proposals: %#v", r.Candidates)
			}
		})
	}
}

func TestRejectUnsafeSources(t *testing.T) {
	for _, test := range []struct {
		name string
		data []byte
	}{
		{"unsupported.rtf", []byte("Synthetic fixture")},
		{"mismatch.webp", []byte("Synthetic fixture")},
		{"larger.txt", bytes.Repeat([]byte("a"), maxText+1)},
		{"malformed.docx", []byte("Synthetic fixture")},
		{"invalid-path.docx", archive(t, map[string]string{"../stray.txt": "dummy", "word/document.xml": "<document/>"})},
		{"directive.docx", archive(t, map[string]string{"word/document.xml": "<!DOCTYPE document><document/>"})},
		{"duplicate.json", []byte(`{"version":1,"version":1,"records":[{"kind":"skills","title":"Docker"}]}`)},
		{"anchor.yaml", []byte("version: 1\nrecords:\n  - &shared\n    kind: skills\n    title: Docker\n  - *shared")},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := parse(context.Background(), test.name, test.data, true); err == nil {
				t.Fatal("invalid source was accepted")
			}
		})
	}
}

func archive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	for name, text := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func makePDF() []byte {
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	stream := "BT /F1 14 Tf 60 130 Td (Docker) Tj ET\n"
	objects := []string{
		`<< /Type /Catalog /Pages 2 0 R >>`,
		`<< /Type /Pages /Count 1 /Kids [3 0 R] >>`,
		`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 300] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>`,
		`<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>`,
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream),
	}
	var offsets []int
	for i, object := range objects {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return out.Bytes()
}
