package ebookconv

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"testing"

	"novelhub/pkg/constants"
)

func TestInjectKoboSpans(t *testing.T) {
	inputHTML := `<html><body><p>Hello world. Welcome to NovelHub!</p><div>Another paragraph here.</div></body></html>`
	output := InjectKoboSpans(inputHTML)

	if !strings.Contains(output, `class="koboSpan"`) {
		t.Fatalf("expected koboSpan in output, got: %s", output)
	}
	if open, close := strings.Count(output, "<span "), strings.Count(output, "</span>"); open == 0 || open != close {
		t.Fatalf("unbalanced spans: open=%d close=%d in: %s", open, close, output)
	}
}

func TestInjectKoboSpans_SingleWordAndBalancedXHTML(t *testing.T) {
	inputXHTML := `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Test</title><link rel="stylesheet" href="a.css"/></head>` +
		`<body><p>Hello.</p><p>Line 1<br/>Line 2 <img src="a.jpg" alt="a"/></p>` +
		`<pre>keep raw</pre><code>fn()</code><script>var x = 1 + 2;</script><style>p{color:red}</style></body></html>`

	output := InjectKoboSpans(inputXHTML)

	if !strings.HasPrefix(output, `<?xml version="1.0" encoding="UTF-8"?>`) {
		t.Fatalf("XML declaration altered: %s", output)
	}
	if open, close := strings.Count(output, "<span "), strings.Count(output, "</span>"); open < 3 || open != close {
		t.Fatalf("expected >=3 balanced spans, open=%d close=%d in: %s", open, close, output)
	}
	if !strings.Contains(output, `<title>Test</title>`) {
		t.Fatalf("head title altered: %s", output)
	}
	if !strings.Contains(output, `<pre>keep raw</pre>`) || !strings.Contains(output, `<code>fn()</code>`) {
		t.Fatalf("pre/code should not be wrapped in koboSpan: %s", output)
	}
	if !strings.Contains(output, `<script>var x = 1 + 2;</script>`) {
		t.Fatalf("script content altered: %s", output)
	}

	// Must parse cleanly as strict XML/XHTML.
	dec := xml.NewDecoder(strings.NewReader(output))
	for {
		_, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("output is not valid XML/XHTML: %v\n%s", err, output)
		}
	}
}

func TestInjectKoboSpans_Idempotent(t *testing.T) {
	inputHTML := `<html><body><p>Hello world.</p></body></html>`
	once := InjectKoboSpans(inputHTML)
	twice := InjectKoboSpans(once)

	if strings.Count(once, `class="koboSpan"`) != strings.Count(twice, `class="koboSpan"`) {
		t.Fatalf("InjectKoboSpans should be idempotent:\nonce=%s\ntwice=%s", once, twice)
	}
}

func TestInjectKoboSpans_MultipleBlockElements(t *testing.T) {
	inputHTML := `<div><p>Paragraph</p><ul><li>List Item 1</li><li>List Item 2</li></ul><blockquote>Quote</blockquote></div>`
	output := InjectKoboSpans(inputHTML)

	if count := strings.Count(output, `class="koboSpan"`); count < 5 {
		t.Fatalf("expected at least 5 koboSpans, got %d in: %s", count, output)
	}
	if open, close := strings.Count(output, "<span "), strings.Count(output, "</span>"); open != close {
		t.Fatalf("unbalanced spans: open=%d close=%d in: %s", open, close, output)
	}
}

func TestInjectKoboSpans_NoMatchAndEmpty(t *testing.T) {
	if output := InjectKoboSpans(""); output != "" {
		t.Errorf("expected empty output, got %s", output)
	}
	plainText := "Plain text without block tags"
	if output := InjectKoboSpans(plainText); output != plainText {
		t.Errorf("expected unchanged plain text, got %s", output)
	}
}

func TestInjectKoboSpans_UnicodeText(t *testing.T) {
	inputHTML := `<p>Xin chào thế giới! Đọc sách cùng NovelHub trên e-reader Kobo.</p>`
	output := InjectKoboSpans(inputHTML)
	if !strings.Contains(output, `class="koboSpan"`) {
		t.Fatalf("expected koboSpan in unicode output, got: %s", output)
	}
	for _, word := range []string{"Xin", "chào", "thế", "giới!", "Đọc", "sách"} {
		if !strings.Contains(output, word) {
			t.Fatalf("unicode word %q missing in: %s", word, output)
		}
	}
}

func TestConvertEPUBToKePubConvertsHTMLAndStreamsAssets(t *testing.T) {
	input := makeKepubTestZip(t, map[string][]byte{
		"chapter.xhtml": []byte(`<?xml version="1.0" encoding="UTF-8"?><html xmlns="http://www.w3.org/1999/xhtml"><body><p>Hello.</p></body></html>`),
		"image.bin":     {0, 1, 2, 3, 4},
	})
	var output bytes.Buffer
	if err := ConvertEPUBToKePub(bytes.NewReader(input), int64(len(input)), &output); err != nil {
		t.Fatal(err)
	}

	converted, err := zip.NewReader(bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatalf("output is not a valid zip: %v", err)
	}
	for _, file := range converted.File {
		rc, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		switch file.Name {
		case "chapter.xhtml":
			if !bytes.Contains(data, []byte(`class="koboSpan"`)) {
				t.Fatalf("HTML was not converted: %s", data)
			}
			if !bytes.Contains(data, []byte(`</span>`)) {
				t.Fatalf("closing </span> missing: %s", data)
			}
		case "image.bin":
			if !bytes.Equal(data, []byte{0, 1, 2, 3, 4}) {
				t.Fatalf("asset changed: %v", data)
			}
		}
	}
}

func TestConvertEPUBToKePubRejectsArchiveLimitsBeforeWriting(t *testing.T) {
	t.Run("entries", func(t *testing.T) {
		entries := make(map[string][]byte, constants.MaxArchiveEntries+1)
		for i := 0; i <= constants.MaxArchiveEntries; i++ {
			entries[fmt.Sprintf("%d", i)] = nil
		}
		input := makeKepubTestZip(t, entries)
		var output bytes.Buffer
		if err := ConvertEPUBToKePub(bytes.NewReader(input), int64(len(input)), &output); err == nil || output.Len() != 0 {
			t.Fatalf("expected entry limit error before output, err=%v output=%d", err, output.Len())
		}
	})

	t.Run("entry size", func(t *testing.T) {
		input := makeKepubTestZip(t, map[string][]byte{"large": nil})
		patchKepubCentralSizes(input, uint32(constants.MaxArchiveAssetSize+1))
		var output bytes.Buffer
		if err := ConvertEPUBToKePub(bytes.NewReader(input), int64(len(input)), &output); err == nil || output.Len() != 0 {
			t.Fatalf("expected asset limit error before output, err=%v output=%d", err, output.Len())
		}
	})

	t.Run("aggregate size", func(t *testing.T) {
		count := int(constants.MaxArchiveUncompressedBytes/constants.MaxArchiveAssetSize) + 1
		entries := make(map[string][]byte, count)
		for i := 0; i < count; i++ {
			entries[fmt.Sprintf("%d", i)] = nil
		}
		input := makeKepubTestZip(t, entries)
		patchKepubCentralSizes(input, uint32(constants.MaxArchiveAssetSize))
		var output bytes.Buffer
		if err := ConvertEPUBToKePub(bytes.NewReader(input), int64(len(input)), &output); err == nil || output.Len() != 0 {
			t.Fatalf("expected aggregate limit error before output, err=%v output=%d", err, output.Len())
		}
	})
}

func makeKepubTestZip(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func patchKepubCentralSizes(data []byte, size uint32) {
	for offset := 0; offset+46 <= len(data); {
		if binary.LittleEndian.Uint32(data[offset:]) == 0x02014b50 {
			binary.LittleEndian.PutUint32(data[offset+24:], size)
			offset += 46 + int(binary.LittleEndian.Uint16(data[offset+28:])) + int(binary.LittleEndian.Uint16(data[offset+30:])) + int(binary.LittleEndian.Uint16(data[offset+32:]))
			continue
		}
		offset++
	}
}
