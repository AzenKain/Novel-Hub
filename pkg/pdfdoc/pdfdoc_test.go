package pdfdoc

import (
	"bytes"
	"compress/zlib"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rc4"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"
)

func compressZlib(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		t.Fatalf("zlib write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zlib close: %v", err)
	}
	return buf.Bytes()
}

func buildSimplePDF(objects []string, rootObj int, infoObj int, trailerExtra string) []byte {
	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(objects)+1)
	for i, body := range objects {
		offsets[i+1] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	xrefPos := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for i := 1; i < len(offsets); i++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[i])
	}
	infoPart := ""
	if infoObj > 0 {
		infoPart = fmt.Sprintf(" /Info %d 0 R", infoObj)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root %d 0 R%s%s >>\nstartxref\n%d\n%%%%EOF\n",
		len(objects)+1, rootObj, infoPart, trailerExtra, xrefPos)
	return out.Bytes()
}

func TestLexerAndParserCOS(t *testing.T) {
	input := []byte(`<< /Name#20One /Val#2F2 /Arr [1 -2.5 (hello (nested) \101\n\r) <4869> true false null 12 0 R] >>`)
	p := newParser(input, 0, 16, nil)
	obj, err := p.parseObject(0)
	if err != nil {
		t.Fatalf("parseObject: %v", err)
	}
	dict, ok := AsDict(obj)
	if !ok {
		t.Fatalf("expected Dict, got %T", obj)
	}
	if n, ok := dict.GetName("Name One"); !ok || n != "Val/2" {
		t.Fatalf("escaped name mismatch: got %q (%v)", n, ok)
	}
	arr, ok := dict.GetArray("Arr")
	if !ok || len(arr) != 8 {
		t.Fatalf("unexpected array: %#v", arr)
	}
	if iv, ok := AsInt(arr[0]); !ok || iv != 1 {
		t.Fatalf("arr[0] = %v", arr[0])
	}
	if fv, ok := AsFloat(arr[1]); !ok || fv != -2.5 {
		t.Fatalf("arr[1] = %v", arr[1])
	}
	if sb, ok := AsString(arr[2]); !ok || string(sb) != "hello (nested) A\n\r" {
		t.Fatalf("arr[2] = %q", sb)
	}
	if sb, ok := AsString(arr[3]); !ok || string(sb) != "Hi" {
		t.Fatalf("arr[3] = %q", sb)
	}
	if ref, ok := AsRef(arr[7]); !ok || ref.Num != 12 || ref.Gen != 0 {
		t.Fatalf("arr[7] = %#v", arr[7])
	}
}

func TestFilterDecoders(t *testing.T) {
	budget := newBudgetTracker(DefaultLimits())

	t.Run("ASCIIHex", func(t *testing.T) {
		got, err := decodeFilters([]byte("4e 6f 76 65 6c>"), Dict{"Filter": Name("ASCIIHexDecode")}, budget)
		if err != nil || string(got) != "Novel" {
			t.Fatalf("ASCIIHex = %q, err=%v", got, err)
		}
	})

	t.Run("ASCII85", func(t *testing.T) {
		got, err := decodeFilters([]byte("z9jqo^BlbD-BleB1DJ+*+F(f,q~>"), Dict{"Filter": Name("ASCII85Decode")}, budget)
		if err != nil || len(got) < 4 || !bytes.Equal(got[:4], []byte{0, 0, 0, 0}) {
			t.Fatalf("ASCII85 = %x, err=%v", got, err)
		}
	})

	t.Run("RunLength", func(t *testing.T) {
		// 2 literal bytes ("AB"), repeat 'C' 4 times (257-253=4), EOD 128
		raw := []byte{1, 'A', 'B', 253, 'C', 128}
		got, err := decodeFilters(raw, Dict{"Filter": Name("RunLengthDecode")}, budget)
		if err != nil || string(got) != "ABCCCC" {
			t.Fatalf("RunLength = %q, err=%v", got, err)
		}
	})

	t.Run("LZW", func(t *testing.T) {
		// Encode "ABABAB" in 9-bit MSB-first LZW: Clear(256), 'A'(65), 'B'(66), "AB"(258), "AB"(258), EOD(257)
		codes := []int{256, 'A', 'B', 258, 258, 257}
		var bits []byte
		var curByte byte
		bitCount := 0
		for _, code := range codes {
			for b := 8; b >= 0; b-- {
				curByte = (curByte << 1) | byte((code>>b)&1)
				bitCount++
				if bitCount == 8 {
					bits = append(bits, curByte)
					curByte = 0
					bitCount = 0
				}
			}
		}
		if bitCount > 0 {
			bits = append(bits, curByte<<(8-bitCount))
		}
		got, err := decodeFilters(bits, Dict{"Filter": Name("LZWDecode")}, budget)
		if err != nil || string(got) != "ABABAB" {
			t.Fatalf("LZW = %q, err=%v", got, err)
		}
	})

	t.Run("FlatePNGPredictor", func(t *testing.T) {
		// 2 columns, 1 color, 8 bpc -> row 1: Filter=1(Sub) [10, 5] => [10, 15]; row 2: Filter=2(Up) [1, 2] => [11, 17]
		encodedRows := []byte{1, 10, 5, 2, 1, 2}
		compressed := compressZlib(t, encodedRows)
		got, err := decodeFilters(compressed, Dict{
			"Filter": Name("FlateDecode"),
			"DecodeParms": Dict{
				"Predictor": Int(12),
				"Columns":   Int(2),
			},
		}, budget)
		if err != nil || !bytes.Equal(got, []byte{10, 15, 11, 17}) {
			t.Fatalf("PNG Predictor = %v, err=%v", got, err)
		}
	})

	t.Run("FlateTIFFPredictor2", func(t *testing.T) {
		compressed := compressZlib(t, []byte{10, 20, 30, 1, 2, 3})
		got, err := decodeFilters(compressed, Dict{
			"Filter": Name("FlateDecode"),
			"DecodeParms": Dict{
				"Predictor": Int(2),
				"Columns":   Int(2),
				"Colors":    Int(3),
			},
		}, budget)
		if err != nil || !bytes.Equal(got, []byte{10, 20, 30, 11, 22, 33}) {
			t.Fatalf("TIFF Predictor 2 = %v, err=%v", got, err)
		}
	})
}

func TestXRefStreamObjStmAndMetadataOutlines(t *testing.T) {
	// Build a PDF 1.5+ document containing an ObjStm (compressed objects) + XRef stream + XMP + Outlines + ToUnicode Vietnamese!
	cmap := `/CIDInit /ProcSet findresource begin
12 dict begin
begincmap
1 begincodespacerange
<0000> <FFFF>
endcodespacerange
2 beginbfchar
<0001> <0054>
<0002> <1EBF>
endbfchar
1 beginbfrange
<0003> <0004> <006E0067>
endbfrange
endcmap`
	cmapZ := compressZlib(t, []byte(cmap))

	xmp := `<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?>
<x:xmpmeta xmlns:x="adobe:ns:meta/">
 <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
  <rdf:Description xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:xmp="http://ns.adobe.com/xap/1.0/">
   <dc:title><rdf:Alt><rdf:li xml:lang="x-default">Sách Tiếng Việt</rdf:li></rdf:Alt></dc:title>
   <dc:creator><rdf:Seq><rdf:li>Nguyễn Văn A</rdf:li></rdf:Seq></dc:creator>
   <dc:description><rdf:Alt><rdf:li>Mô tả XMP</rdf:li></rdf:Alt></dc:description>
   <dc:language><rdf:Bag><rdf:li>vi</rdf:li></rdf:Bag></dc:language>
  </rdf:Description>
 </rdf:RDF>
</x:xmpmeta>`

	// Put objects 1 (Catalog) and 2 (Pages) inside ObjStm (object 8)!
	obj1Body := `<< /Type /Catalog /Pages 2 0 R /Outlines 6 0 R /Metadata 7 0 R >>`
	obj2Body := `<< /Type /Pages /Kids [3 0 R] /Count 1 >>`
	stmHeader := fmt.Sprintf("1 0 2 %d ", len(obj1Body)+1)
	stmPayload := append([]byte(stmHeader+obj1Body+"\n"+obj2Body), '\n')
	stmZ := compressZlib(t, stmPayload)

	contentStream := "BT /F1 18 Tf 72 720 Td <00010002> Tj ET"
	contentZ := compressZlib(t, []byte(contentStream))

	// Objects 3..8 uncompressed:
	objs := map[int]string{
		3: `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>`,
		4: `<< /Type /Font /Subtype /Type0 /BaseFont /TestFont-Bold /Encoding /Identity-H /DescendantFonts [<< /Type /Font /Subtype /CIDFontType2 /DW 500 >>] /ToUnicode 9 0 R >>`,
		5: fmt.Sprintf("<< /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream", len(contentZ), contentZ),
		6: `<< /Type /Outlines /First << /Title (Ch\341\273\247 \304\221\341\273\201 1) /Dest [3 0 R /Fit] >> >>`,
		7: fmt.Sprintf("<< /Type /Metadata /Subtype /XML /Length %d >>\nstream\n%s\nendstream", len(xmp), xmp),
		8: fmt.Sprintf("<< /Type /ObjStm /N 2 /First %d /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream", len(stmHeader), len(stmZ), stmZ),
		9: fmt.Sprintf("<< /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream", len(cmapZ), cmapZ),
	}

	var out bytes.Buffer
	out.WriteString("%PDF-1.5\n%\xe2\xe3\xcf\xd3\n")
	offsets := make(map[int]int)
	for id := 3; id <= 9; id++ {
		offsets[id] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", id, objs[id])
	}

	// Build /Type /XRef stream (obj 10) with /W [1 4 2]
	xrefOffset := out.Len()
	var xrefBuf bytes.Buffer
	writeEntry := func(typ byte, f1 uint32, f2 uint16) {
		xrefBuf.WriteByte(typ)
		var b4 [4]byte
		binary.BigEndian.PutUint32(b4[:], f1)
		xrefBuf.Write(b4[:])
		var b2 [2]byte
		binary.BigEndian.PutUint16(b2[:], f2)
		xrefBuf.Write(b2[:])
	}
	writeEntry(0, 0, 65535) // 0
	writeEntry(2, 8, 0)     // 1 -> ObjStm 8 idx 0
	writeEntry(2, 8, 1)     // 2 -> ObjStm 8 idx 1
	for id := 3; id <= 9; id++ {
		writeEntry(1, uint32(offsets[id]), 0)
	}
	writeEntry(1, uint32(xrefOffset), 0) // 10

	xrefData := compressZlib(t, xrefBuf.Bytes())
	fmt.Fprintf(&out, "10 0 obj\n<< /Type /XRef /Size 11 /Root 1 0 R /W [1 4 2] /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream\nendobj\nstartxref\n%d\n%%%%EOF\n",
		len(xrefData), xrefData, xrefOffset)

	doc, err := Open(out.Bytes())
	if err != nil {
		t.Fatalf("Open PDF 1.5 XRef/ObjStm failed: %v", err)
	}
	if doc.PageCount() != 1 {
		t.Fatalf("PageCount = %d, want 1", doc.PageCount())
	}
	meta := doc.Metadata()
	if meta.Title != "Sách Tiếng Việt" || meta.Author != "Nguyễn Văn A" || meta.Description != "Mô tả XMP" || meta.Language != "vi" {
		t.Fatalf("unexpected XMP metadata: %+v", meta)
	}
	outlines := doc.Outlines()
	if len(outlines) != 1 || outlines[0].PageIndex != 0 {
		t.Fatalf("unexpected outlines: %+v", outlines)
	}
	txt, err := doc.ExtractPlainText()
	if err != nil {
		t.Fatalf("ExtractPlainText: %v", err)
	}
	if !strings.Contains(txt, "T\u1EBF") {
		t.Fatalf("expected decoded Vietnamese ToUnicode text, got %q", txt)
	}
}

func TestEncryptedPDFEmptyPassword_RC4AndAES128(t *testing.T) {
	fileID := []byte("0123456789abcdef")

	deriveTestKey := func(r int, encryptMeta bool) ([]byte, []byte, []byte) {
		padded := padPassword("")
		// Build a deterministic /O value
		oVal := bytes.Repeat([]byte{0x42}, 32)
		h := md5.New()
		h.Write(padded)
		h.Write(oVal)
		var pBuf [4]byte
		binary.LittleEndian.PutUint32(pBuf[:], 0xfffffffc) // -4
		h.Write(pBuf[:])
		h.Write(fileID)
		if r >= 4 && !encryptMeta {
			h.Write([]byte{0xff, 0xff, 0xff, 0xff})
		}
		sum := h.Sum(nil)
		if r >= 3 {
			for i := 0; i < 50; i++ {
				s := md5.Sum(sum[:16])
				sum = s[:]
			}
		}
		key := append([]byte(nil), sum[:16]...)

		uh := md5.New()
		uh.Write(pdfPadding)
		uh.Write(fileID)
		uDigest := uh.Sum(nil)
		buf := append([]byte(nil), uDigest[:16]...)
		for i := 0; i < 20; i++ {
			iterKey := make([]byte, len(key))
			for j := range key {
				iterKey[j] = key[j] ^ byte(i)
			}
			c, _ := rc4.NewCipher(iterKey)
			c.XORKeyStream(buf, buf)
		}
		uVal := append(buf, make([]byte, 16)...)
		return key, oVal, uVal
	}

	encryptAES128 := func(key []byte, objNum int, plain []byte) []byte {
		sh := &securityHandler{key: key, stmMethod: cryptAES128, strMethod: cryptAES128}
		objKey := sh.objectKey(objNum, 0, true)
		block, _ := aes.NewCipher(objKey)
		iv := bytes.Repeat([]byte{0x11}, 16)
		padLen := aes.BlockSize - (len(plain) % aes.BlockSize)
		padded := append(append([]byte(nil), plain...), bytes.Repeat([]byte{byte(padLen)}, padLen)...)
		ct := make([]byte, len(padded))
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(ct, padded)
		return append(iv, ct...)
	}

	fileKey, oVal, uVal := deriveTestKey(4, true)
	titleEnc := encryptAES128(fileKey, 5, []byte("Secret Unlocked PDF"))
	streamPlain := []byte("BT /F1 12 Tf 72 720 Td (Encrypted Body) Tj ET")
	streamEnc := encryptAES128(fileKey, 4, streamPlain)

	objs := []string{
		`<< /Type /Catalog /Pages 2 0 R >>`,
		`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
		`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> /Contents 4 0 R >>`,
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(streamEnc), streamEnc),
		fmt.Sprintf("<< /Title <%x> >>", titleEnc),
		fmt.Sprintf("<< /Filter /Standard /V 4 /R 4 /Length 128 /P -4 /O <%x> /U <%x> /StmF /StdCF /StrF /StdCF /CF << /StdCF << /CFM /AESV2 /Length 16 >> >> >>", oVal, uVal),
	}
	pdfBytes := buildSimplePDF(objs, 1, 5, fmt.Sprintf(" /Encrypt 6 0 R /ID [<%x> <%x>]", fileID, fileID))

	doc, err := Open(pdfBytes)
	if err != nil {
		t.Fatalf("Open encrypted PDF failed: %v", err)
	}
	if got := doc.Metadata().Title; got != "Secret Unlocked PDF" {
		t.Fatalf("decrypted title = %q", got)
	}
	txt, err := doc.ExtractPlainText()
	if err != nil || !strings.Contains(txt, "Encrypted Body") {
		t.Fatalf("decrypted text = %q, err=%v", txt, err)
	}
}

func TestCorruptXRefRepairAndLayoutFlow(t *testing.T) {
	// Test multi-column, bullet pairing, de-hyphenation, wrapped line joining, and corrupt xref!
	content := strings.Join([]string{
		"BT /F1 20 Tf 72 740 Td (Main Heading) Tj ET",
		"BT /F1 12 Tf 72 700 Td (First wrapped line ends with hy-) Tj ET",
		"BT /F1 12 Tf 72 686 Td (phenated word across lines.) Tj ET",
		"BT /F1 12 Tf 72 650 Td (\\225) Tj ET",
		"BT /F1 12 Tf 90 650 Td (Paired bullet item) Tj ET",
	}, "\n")

	objs := []string{
		`<< /Type /Catalog /Pages 2 0 R >>`,
		`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
		`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >> >> >> /Contents 4 0 R >>`,
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
	}
	raw := buildSimplePDF(objs, 1, 0, "")
	// Corrupt startxref offset intentionally to trigger repairXRefByScan!
	corrupted := bytes.ReplaceAll(raw, []byte("startxref"), []byte("startXXXX"))

	doc, err := Open(corrupted)
	if err != nil {
		t.Fatalf("Open corrupted xref failed: %v", err)
	}
	secs, err := doc.ExtractSections()
	if err != nil || len(secs) == 0 {
		t.Fatalf("ExtractSections: %v", err)
	}
	if !strings.Contains(secs[0].HTML, "<h1>Main Heading</h1>") {
		t.Fatalf("expected <h1> heading in HTML:\n%s", secs[0].HTML)
	}
	if !strings.Contains(secs[0].PlainText, "hyphenated word across lines.") {
		t.Fatalf("expected joined de-hyphenated paragraph, got:\n%s", secs[0].PlainText)
	}
	if !strings.Contains(secs[0].HTML, "<ul>\n") || !strings.Contains(secs[0].HTML, "<li>Paired bullet item</li>") {
		t.Fatalf("expected paired bullet list item in HTML:\n%s", secs[0].HTML)
	}
}

func TestImageXObjectExtractionAndDoSBudgets(t *testing.T) {
	// 2x2 FlateDecode RGB image + SMask alpha -> PNG extraction
	rgb := []byte{255, 0, 0, 0, 255, 0, 0, 0, 255, 255, 255, 0}
	alpha := []byte{255, 128, 255, 64}
	rgbZ := compressZlib(t, rgb)
	alphaZ := compressZlib(t, alpha)

	objs := []string{
		`<< /Type /Catalog /Pages 2 0 R >>`,
		`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
		`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /XObject << /Im1 5 0 R >> >> /Contents 4 0 R >>`,
		`<< /Length 26 >>` + "\nstream\nq 100 0 0 100 72 600 cm /Im1 Do Q\nendstream",
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /SMask 6 0 R /Length %d >>\nstream\n%s\nendstream", len(rgbZ), rgbZ),
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream", len(alphaZ), alphaZ),
	}
	doc, err := Open(buildSimplePDF(objs, 1, 0, ""))
	if err != nil {
		t.Fatalf("Open image PDF: %v", err)
	}
	imgs, err := doc.ExtractImages()
	if err != nil || len(imgs) != 1 {
		t.Fatalf("ExtractImages = %d, err=%v", len(imgs), err)
	}
	decodedImg, err := png.Decode(bytes.NewReader(imgs[0].Data))
	if err != nil {
		t.Fatalf("decoded image is not valid PNG: %v", err)
	}
	if decodedImg.Bounds() != image.Rect(0, 0, 2, 2) {
		t.Fatalf("unexpected image bounds: %v", decodedImg.Bounds())
	}

	// Verify budget rejection against decompression bomb.
	bomb := compressZlib(t, bytes.Repeat([]byte{'A'}, 4096))
	tinyBudget := newBudgetTracker(Limits{MaxStreamDecodeBytes: 512, MaxTotalDecodeBytes: 1024})
	if _, err := decodeFilters(bomb, Dict{"Filter": Name("FlateDecode")}, tinyBudget); err == nil {
		t.Fatalf("expected budget error on oversized flate stream")
	}
}
