package importer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"
)

const pdfFlag = "_pdf-text"
const maxPDF = 20 << 20

type pdfResult struct{ Text, Problem string }

func pdfSource(ctx context.Context, data []byte, _ bool) (extraction, error) {
	if len(data) > maxPDF {
		return extraction{}, errors.New("PDFs can contain up to 20 MiB.")
	}
	exe, err := os.Executable()
	if err != nil {
		return extraction{}, errors.New("PDF extraction is unavailable here. Convert the file to TXT and retry.")
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, pdfFlag)
	cmd.Env = []string{"GOMEMLIMIT=96MiB", "GOMAXPROCS=2", "GOTRACEBACK=none", "SystemRoot=" + os.Getenv("SystemRoot")}
	cmd.Stdin = bytes.NewReader(data)
	var output boundedOutput
	cmd.Stdout = &output
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return extraction{}, errors.New("PDF extraction failed or exceeded its processing limit. Convert the file to TXT or DOCX and retry.")
	}
	var result pdfResult
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		return extraction{}, errors.New("Could not read the PDF extraction result.")
	}
	if result.Problem != "" {
		return extraction{}, errors.New(result.Problem)
	}
	return extraction{Text: result.Text}, nil
}

type boundedOutput struct{ bytes.Buffer }

func (b *boundedOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 2*maxText {
		return 0, errTextLimit
	}
	return b.Buffer.Write(p)
}

// RunWorker handles the single internal parser invocation before server initialization.
func RunWorker(args []string, in io.Reader, out io.Writer) bool {
	if len(args) != 1 || args[0] != pdfFlag {
		return false
	}
	debug.SetMemoryLimit(96 << 20)
	debug.SetMaxStack(8 << 20)
	result := pdfResult{}
	input, err := io.ReadAll(io.LimitReader(in, maxPDF+1))
	if err != nil || len(input) > maxPDF {
		result.Problem = "PDF exceeds the processing limit."
	} else {
		result.Text, err = extractPDF(input)
		if err != nil {
			result.Problem = err.Error()
		}
	}
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(result)
	return true
}

func extractPDF(data []byte) (string, error) {
	bad := errors.New("PDF is unreadable or encrypted. Convert the file to TXT or DOCX and retry.")
	if len(data) < 100 || !bytes.HasPrefix(data, []byte("%PDF-")) {
		return "", bad
	}
	doc, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || !doc.Trailer().Key("Encrypt").IsNull() {
		return "", bad
	}
	count := doc.NumPage()
	if count < 1 || count > 100 {
		return "", errors.New("Use a PDF with 1–100 pages.")
	}
	var out textBuilder
	for page := 1; page <= count; page++ {
		text, err := doc.Page(page).GetPlainText(nil)
		if err != nil {
			return "", bad
		}
		out.add(strings.ToValidUTF8(text, "�"))
		out.add("\n")
		if out.err != nil {
			return "", out.err
		}
	}
	text := cleanText(out.String())
	if text == "" {
		return "", errors.New("The PDF contains no extractable text. Export it to TXT or DOCX and retry.")
	}
	return text, nil
}
