package importer

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
)

const maxArchive = 100 << 20
const maxPart = 16 << 20

func officeArchive(data []byte) (map[string]*zip.File, error) {
	// Check the central directory count before archive/zip allocates file entries.
	start := max(0, len(data)-(22+65535))
	end := bytes.LastIndex(data[start:], []byte{'P', 'K', 5, 6})
	if end < 0 || len(data[start+end:]) < 22 {
		return nil, errors.New("Malformed Office archive.")
	}
	eocd := data[start+end:]
	entries := binary.LittleEndian.Uint16(eocd[10:12])
	if entries == 0 || entries > 2048 || binary.LittleEndian.Uint16(eocd[8:10]) != entries {
		return nil, errors.New("Office archive exceeds entry limits.")
	}
	if !validDirectory(data, start+end, int(entries)) {
		return nil, errors.New("Malformed Office archive directory.")
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) != int(entries) {
		return nil, errors.New("Malformed Office archive.")
	}
	files := make(map[string]*zip.File, len(archive.File))
	var expanded uint64
	for _, file := range archive.File {
		name := strings.TrimSuffix(file.Name, "/")
		if name == "." || name == ".." || name == "" || strings.HasPrefix(name, "../") || strings.HasPrefix(name, "/") || path.Clean(name) != name || strings.ContainsAny(name, "\\:\x00") || files[name] != nil {
			return nil, errors.New("Office archive contains an invalid path.")
		}
		lower := strings.ToLower(name)
		switch path.Ext(lower) {
		case ".zip", ".docx", ".xlsx", ".xlsm", ".docm", ".exe", ".dll", ".js", ".bat", ".vbs", ".ps1", ".msi", ".jar":
			return nil, errors.New("Office archive contains a nested archive or executable part.")
		}
		if strings.Contains(lower, "vbaproject") || strings.Contains(lower, "/embeddings/") || file.Flags&1 != 0 || (!file.FileInfo().IsDir() && !file.Mode().IsRegular()) {
			return nil, errors.New("Office archive contains encrypted or active content.")
		}
		if file.UncompressedSize64 > maxPart || expanded > maxArchive-file.UncompressedSize64 {
			return nil, errors.New("Expanded Office archive exceeds the size limit.")
		}
		expanded += file.UncompressedSize64
		files[name] = file
	}
	return files, nil
}

func validDirectory(data []byte, end, entries int) bool {
	eocd := data[end:]
	if binary.LittleEndian.Uint32(eocd[4:8]) != 0 || len(eocd) != 22+int(binary.LittleEndian.Uint16(eocd[20:22])) {
		return false
	}
	size := uint64(binary.LittleEndian.Uint32(eocd[12:16]))
	offset := uint64(binary.LittleEndian.Uint32(eocd[16:20]))
	if size+offset != uint64(end) {
		return false
	}
	contents := data[int(offset):end]
	for i := 0; i < entries; i++ {
		if len(contents) < 46 || !bytes.HasPrefix(contents, []byte{'P', 'K', 1, 2}) {
			return false
		}
		length := 46 + int(binary.LittleEndian.Uint16(contents[28:30])) +
			int(binary.LittleEndian.Uint16(contents[30:32])) + int(binary.LittleEndian.Uint16(contents[32:34]))
		if length > len(contents) {
			return false
		}
		contents = contents[length:]
	}
	return len(contents) == 0
}

func officeXML(ctx context.Context, file *zip.File, root string, visit func(xml.Token) error) error {
	if file == nil {
		return errors.New("Expected Office document XML is missing.")
	}
	stream, err := file.Open()
	if err != nil {
		return errors.New("Could not read Office document XML.")
	}
	defer stream.Close()
	limit := &io.LimitedReader{R: stream, N: maxPart + 1}
	d := xml.NewDecoder(limit)
	depth := 0
	found := false
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		tok, err := d.Token()
		if errors.Is(err, io.EOF) && limit.N > 0 && found && depth == 0 {
			return nil
		}
		if err != nil || limit.N <= 0 {
			return errors.New("Malformed or oversized Office document XML.")
		}
		switch v := tok.(type) {
		case xml.Directive:
			return errors.New("Office XML directives are unsupported.")
		case xml.StartElement:
			if depth == 0 {
				if found || v.Name.Local != root {
					return errors.New("Unexpected Office document XML.")
				}
				found = true
			}
			depth++
			if depth > 64 {
				return errors.New("Office document XML is nested too deeply.")
			}
		case xml.EndElement:
			depth--
		}
		if err := visit(tok); err != nil {
			return err
		}
	}
}

func docxSource(ctx context.Context, data []byte, _ bool) (extraction, error) {
	files, err := officeArchive(data)
	if err != nil {
		return extraction{}, err
	}
	var out textBuilder
	text := false
	err = officeXML(ctx, files["word/document.xml"], "document", func(tok xml.Token) error {
		switch v := tok.(type) {
		case xml.StartElement:
			switch v.Name.Local {
			case "t":
				text = true
			case "tab":
				out.add("\t")
			case "br":
				out.add("\n")
			}
		case xml.EndElement:
			switch v.Name.Local {
			case "t":
				text = false
			case "p":
				out.add("\n")
			}
		case xml.CharData:
			if text {
				out.add(string(v))
			}
		}
		return out.err
	})
	return extraction{Text: cleanText(out.String())}, err
}

func xlsxSource(ctx context.Context, data []byte, structured bool) (extraction, error) {
	files, err := officeArchive(data)
	if err != nil {
		return extraction{}, err
	}
	if files["xl/workbook.xml"] == nil {
		return extraction{}, errors.New("Expected an XLSX spreadsheet.")
	}
	shared, err := xlsxStrings(ctx, files["xl/sharedStrings.xml"])
	if err != nil {
		return extraction{}, err
	}
	var sheets []string
	for name := range files {
		if path.Dir(name) == "xl/worksheets" && path.Ext(name) == ".xml" {
			sheets = append(sheets, name)
		}
	}
	sort.Strings(sheets)
	if len(sheets) == 0 || len(sheets) > 16 {
		return extraction{}, errors.New("Use a workbook with 1–16 worksheets.")
	}
	var out textBuilder
	var candidates []Candidate
	for _, name := range sheets {
		rows, err := xlsxRows(ctx, files[name], shared)
		if err != nil {
			return extraction{}, err
		}
		if len(rows) == 0 {
			continue
		}
		out.add(path.Base(name) + "\n")
		for _, row := range rows {
			out.add(strings.Join(row, "\t") + "\n")
		}
		if out.err != nil {
			return extraction{}, out.err
		}
		if structured {
			more, err := mappedTable(rows)
			if err != nil {
				return extraction{}, err
			}
			candidates = append(candidates, more...)
			if len(candidates) > maxRows {
				return extraction{}, errors.New("Structured workbooks can contain up to 100 records.")
			}
		}
	}
	return extraction{Text: cleanText(out.String()), Candidates: candidates}, nil
}

func xlsxStrings(ctx context.Context, file *zip.File) ([]string, error) {
	if file == nil {
		return nil, nil
	}
	var values []string
	var out textBuilder
	var start int
	reading := false
	err := officeXML(ctx, file, "sst", func(tok xml.Token) error {
		switch v := tok.(type) {
		case xml.StartElement:
			if v.Name.Local == "t" {
				reading = true
			}
		case xml.EndElement:
			switch v.Name.Local {
			case "t":
				reading = false
			case "si":
				if len(values) >= 10000 {
					return errors.New("Workbook contains too many shared strings.")
				}
				values = append(values, out.String()[start:])
				start = out.Len()
			}
		case xml.CharData:
			if reading {
				out.add(string(v))
			}
		}
		return out.err
	})
	return values, err
}

func xlsxRows(ctx context.Context, file *zip.File, shared []string) ([][]string, error) {
	var rows [][]string
	var row []string
	var raw textBuilder
	var col int
	var totalBytes int
	var kind string
	var reading bool
	err := officeXML(ctx, file, "worksheet", func(tok xml.Token) error {
		switch v := tok.(type) {
		case xml.StartElement:
			switch v.Name.Local {
			case "c":
				raw = textBuilder{}
				kind = ""
				col = len(row)
				for _, a := range v.Attr {
					switch a.Name.Local {
					case "r":
						col = columnNumber(a.Value)
					case "t":
						kind = a.Value
					}
				}
			case "v", "t":
				reading = true
			}
		case xml.CharData:
			if reading {
				raw.add(string(v))
			}
		case xml.EndElement:
			switch v.Name.Local {
			case "v", "t":
				reading = false
			case "c":
				if col < 0 || col >= maxColumns || col < len(row) {
					return errors.New("Worksheet contains an invalid or overly wide cell range.")
				}
				value := raw.String()
				if kind == "s" {
					i, err := strconv.Atoi(value)
					if err != nil || i < 0 || i >= len(shared) {
						return errors.New("Spreadsheet references an invalid shared string.")
					}
					value = shared[i]
				}
				totalBytes += len(value)
				if totalBytes > maxText {
					return errTextLimit
				}
				for len(row) <= col {
					row = append(row, "")
				}
				row[col] = value
			case "row":
				if len(rows) >= maxTableRows {
					return errors.New("Tables can contain at most 1,000 rows.")
				}
				if len(row) > 0 {
					rows = append(rows, row)
				}
				row = nil
			}
		}
		return raw.err
	})
	return rows, err
}

func columnNumber(ref string) int {
	col := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' {
			break
		}
		col = 26*col + int(r-'A'+1)
		if col > maxColumns {
			return -1
		}
	}
	return col - 1
}
