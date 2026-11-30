package pdfdoc

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rc4"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"
	"image/png"
	"math"
	"strings"
	"testing"
)

func buildCustomPDF(objs []string, rootNum, infoNum int, extraTrailer string, prefix []byte) []byte {
	var buf bytes.Buffer
	buf.Write(prefix)
	buf.WriteString("%PDF-1.7\n%\xE2\xE3\xCF\xD3\n")
	offsets := make([]int, len(objs)+1)
	for i, body := range objs {
		offsets[i+1] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	xrefStart := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(objs)+1)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(objs); i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root %d 0 R", len(objs)+1, rootNum)
	if infoNum > 0 {
		fmt.Fprintf(&buf, " /Info %d 0 R", infoNum)
	}
	if extraTrailer != "" {
		buf.WriteString(extraTrailer)
	}
	fmt.Fprintf(&buf, " >>\nstartxref\n%d\n%%%%EOF\n", xrefStart)
	return buf.Bytes()
}

func encryptRC4Object(key []byte, objNum int, plain []byte) []byte {
	sh := &securityHandler{key: key}
	objKey := sh.objectKey(objNum, 0, false)
	c, _ := rc4.NewCipher(objKey)
	out := make([]byte, len(plain))
	c.XORKeyStream(out, plain)
	return out
}

func encryptAES128Object(key []byte, objNum int, plain []byte) []byte {
	sh := &securityHandler{key: key}
	objKey := sh.objectKey(objNum, 0, true)
	block, _ := aes.NewCipher(objKey)
	iv := bytes.Repeat([]byte{0x22}, 16)
	padLen := aes.BlockSize - (len(plain) % aes.BlockSize)
	padded := append(append([]byte(nil), plain...), bytes.Repeat([]byte{byte(padLen)}, padLen)...)
	ct := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ct, padded)
	return append(iv, ct...)
}

func encryptAES256Raw(key, plain []byte) []byte {
	block, _ := aes.NewCipher(key)
	iv := bytes.Repeat([]byte{0x33}, 16)
	padLen := aes.BlockSize - (len(plain) % aes.BlockSize)
	padded := append(append([]byte(nil), plain...), bytes.Repeat([]byte{byte(padLen)}, padLen)...)
	ct := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ct, padded)
	return append(iv, ct...)
}

func computeLegacyO(ownerPw, userPw string, r, keyLen int) []byte {
	sum := md5.Sum(padPassword(ownerPw))
	ownerKey := sum[:]
	if r >= 3 {
		for i := 0; i < 50; i++ {
			s := md5.Sum(ownerKey)
			ownerKey = s[:]
		}
	}
	buf := append([]byte(nil), padPassword(userPw)...)
	if r == 2 {
		c, _ := rc4.NewCipher(ownerKey[:keyLen])
		c.XORKeyStream(buf, buf)
	} else {
		for i := 0; i < 20; i++ {
			iterKey := make([]byte, keyLen)
			for j := 0; j < keyLen; j++ {
				iterKey[j] = ownerKey[j] ^ byte(i)
			}
			c, _ := rc4.NewCipher(iterKey)
			c.XORKeyStream(buf, buf)
		}
	}
	return buf
}

func computeLegacyUAndKey(userPw string, oVal []byte, pVal int32, fileID []byte, r, keyLen int, encryptMeta bool) ([]byte, []byte) {
	padded := padPassword(userPw)
	h := md5.New()
	h.Write(padded)
	h.Write(oVal)
	var pBuf [4]byte
	binary.LittleEndian.PutUint32(pBuf[:], uint32(pVal))
	h.Write(pBuf[:])
	h.Write(fileID)
	if r >= 4 && !encryptMeta {
		h.Write([]byte{0xFF, 0xFF, 0xFF, 0xFF})
	}
	sum := h.Sum(nil)
	if r >= 3 {
		for i := 0; i < 50; i++ {
			s := md5.Sum(sum[:keyLen])
			sum = s[:]
		}
	}
	fileKey := append([]byte(nil), sum[:keyLen]...)
	if r == 2 {
		buf := append([]byte(nil), pdfPadding...)
		c, _ := rc4.NewCipher(fileKey)
		c.XORKeyStream(buf, buf)
		return fileKey, buf
	}
	uh := md5.New()
	uh.Write(pdfPadding)
	uh.Write(fileID)
	buf := uh.Sum(nil)[:16]
	for i := 0; i < 20; i++ {
		iterKey := make([]byte, len(fileKey))
		for j := range fileKey {
			iterKey[j] = fileKey[j] ^ byte(i)
		}
		c, _ := rc4.NewCipher(iterKey)
		c.XORKeyStream(buf, buf)
	}
	return fileKey, append(buf, make([]byte, 16)...)
}

func TestEncryptionMatrix_R2_R3_R4_R5_R6_OwnerAndExemptions(t *testing.T) {
	fileID := []byte("0123456789abcdef")

	t.Run("R2_RC4_40_UserAndOwner", func(t *testing.T) {
		oVal := computeLegacyO("owner40", "user40", 2, 5)
		fileKey, uVal := computeLegacyUAndKey("user40", oVal, -4, fileID, 2, 5, true)
		stmEnc := encryptRC4Object(fileKey, 4, []byte("BT /F1 12 Tf 72 700 Td (RC4-40 OK) Tj ET"))
		titleEnc := encryptRC4Object(fileKey, 5, []byte("Title RC4-40"))
		objs := []string{
			`<< /Type /Catalog /Pages 2 0 R >>`,
			`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> /Contents 4 0 R >>`,
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stmEnc), stmEnc),
			fmt.Sprintf("<< /Title <%x> >>", titleEnc),
			fmt.Sprintf("<< /Filter /Standard /V 1 /R 2 /P -4 /O <%x> /U <%x> >>", oVal, uVal),
		}
		raw := buildSimplePDF(objs, 1, 5, fmt.Sprintf(" /Encrypt 6 0 R /ID [<%x> <%x>]", fileID, fileID))

		if _, err := OpenWithOptions(raw, Options{Password: "wrong"}); !errors.Is(err, ErrEncryptedPDF) {
			t.Fatalf("expected ErrEncryptedPDF on wrong pw, got %v", err)
		}
		for _, pw := range []string{"user40", "owner40"} {
			doc, err := OpenWithOptions(raw, Options{Password: pw})
			if err != nil {
				t.Fatalf("Open R2 (%s): %v", pw, err)
			}
			txt, _ := doc.ExtractPlainText()
			if doc.Metadata().Title != "Title RC4-40" || !strings.Contains(txt, "RC4-40 OK") {
				t.Fatalf("R2 (%s) decoded title=%q txt=%q", pw, doc.Metadata().Title, txt)
			}
		}
	})

	t.Run("R3_RC4_128_Owner", func(t *testing.T) {
		oVal := computeLegacyO("owner128", "user128", 3, 16)
		fileKey, uVal := computeLegacyUAndKey("user128", oVal, -4, fileID, 3, 16, true)
		stmEnc := encryptRC4Object(fileKey, 4, []byte("BT /F1 12 Tf 72 700 Td (Owner Unlocked) Tj ET"))
		objs := []string{
			`<< /Type /Catalog /Pages 2 0 R >>`,
			`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> /Contents 4 0 R >>`,
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stmEnc), stmEnc),
			fmt.Sprintf("<< /Filter /Standard /V 2 /R 3 /Length 128 /P -4 /O <%x> /U <%x> >>", oVal, uVal),
		}
		raw := buildSimplePDF(objs, 1, 0, fmt.Sprintf(" /Encrypt 5 0 R /ID [<%x> <%x>]", fileID, fileID))
		doc, err := OpenWithOptions(raw, Options{Password: "owner128"})
		if err != nil {
			t.Fatalf("Open R3 owner: %v", err)
		}
		txt, _ := doc.ExtractPlainText()
		if !strings.Contains(txt, "Owner Unlocked") {
			t.Fatalf("R3 owner txt=%q", txt)
		}
	})

	t.Run("V4_IndirectCF_StmFIdentity_SigAndEmptyAES_EncryptMetaFalse", func(t *testing.T) {
		oVal := computeLegacyO("own4", "", 4, 16)
		fileKey, uVal := computeLegacyUAndKey("", oVal, -4, fileID, 4, 16, false)
		// /StmF /Identity -> stream plaintext stays unencrypted! /StrF /StdCF -> strings encrypted AES-128.
		stmPlain := "BT /F1 12 Tf 72 700 Td (Plain Stream Under Identity) Tj ET"
		titleEnc := encryptAES128Object(fileKey, 5, []byte("Meta False Title"))
		ivOnly := bytes.Repeat([]byte{0x44}, 16) // 16-byte IV-only empty AES string!
		sigContents := []byte("SIG-RAW-BYTES")
		objs := []string{
			`<< /Type /Catalog /Pages 2 0 R /Metadata 8 0 R >>`,
			`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> /Contents 4 0 R >>`,
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stmPlain), stmPlain),
			fmt.Sprintf("<< /Title <%x> /Subject <%x> >>", titleEnc, ivOnly),
			`<< /Filter /Standard /V 4 /R 4 /Length 128 /P -4 /EncryptMetadata false /O <` + fmt.Sprintf("%x", oVal) + `> /U <` + fmt.Sprintf("%x", uVal) + `> /StmF /Identity /StrF /StdCF /CF 7 0 R >>`,
			`<< /StdCF << /CFM /AESV2 /Length 16 >> >>`,
			fmt.Sprintf("<< /Type /Metadata /Subtype /XML /Length %d >>\nstream\n<x:xmpmeta xmlns:x='adobe:ns:meta/' xmlns:dc='http://purl.org/dc/elements/1.1/'><rdf:RDF xmlns:rdf='http://www.w3.org/1999/02/22-rdf-syntax-ns#'><rdf:Description dc:publisher='XMP Attr Pub'/></rdf:RDF></x:xmpmeta>\nendstream", 206),
			fmt.Sprintf("<< /Type /Sig /Contents <%x> >>", sigContents),
		}
		raw := buildSimplePDF(objs, 1, 5, fmt.Sprintf(" /Encrypt 6 0 R /ID [<%x> <%x>]", fileID, fileID))
		doc, err := Open(raw)
		if err != nil {
			t.Fatalf("Open V4 Identity: %v", err)
		}
		meta := doc.Metadata()
		if meta.Title != "Meta False Title" || meta.Subject != "" || meta.Publisher != "XMP Attr Pub" {
			t.Fatalf("unexpected V4 metadata: %+v", meta)
		}
		txt, _ := doc.ExtractPlainText()
		if !strings.Contains(txt, "Plain Stream Under Identity") {
			t.Fatalf("V4 Identity stream txt=%q", txt)
		}
		sigObj, ok := AsDict(doc.Resolve(Ref{Num: 9, Gen: 0}))
		if !ok {
			t.Fatalf("Sig missing")
		}
		gotSig, _ := AsString(sigObj.Get("Contents"))
		if !bytes.Equal(gotSig, sigContents) {
			t.Fatalf("Sig /Contents was altered: %q", gotSig)
		}
	})

	t.Run("V5_R5_and_R6_UserAndOwner", func(t *testing.T) {
		fileKey := make([]byte, 32)
		for i := range fileKey {
			fileKey[i] = byte(i + 1)
		}
		uValSalt := []byte("12345678")
		uKeySalt := []byte("abcdefgh")
		oValSalt := []byte("87654321")
		oKeySalt := []byte("hgfedcba")

		buildV5 := func(rev int, userPw, ownerPw string) []byte {
			var uHash, uUnwrap, oHash, oUnwrap []byte
			if rev == 5 {
				h := sha256.Sum256(append([]byte(userPw), uValSalt...))
				uHash = h[:]
				h2 := sha256.Sum256(append([]byte(userPw), uKeySalt...))
				uUnwrap = h2[:]
			} else {
				uHash = algo2A([]byte(userPw), uValSalt, nil)
				uUnwrap = algo2A([]byte(userPw), uKeySalt, nil)
			}
			uFull := append(append([]byte(nil), uHash...), append(uValSalt, uKeySalt...)...)
			blkU, _ := aes.NewCipher(uUnwrap)
			ue := make([]byte, 32)
			cipher.NewCBCEncrypter(blkU, make([]byte, 16)).CryptBlocks(ue, fileKey)

			if rev == 5 {
				buf := append(append([]byte(nil), []byte(ownerPw)...), oValSalt...)
				buf = append(buf, uFull...)
				h := sha256.Sum256(buf)
				oHash = h[:]
				buf2 := append(append([]byte(nil), []byte(ownerPw)...), oKeySalt...)
				buf2 = append(buf2, uFull...)
				h2 := sha256.Sum256(buf2)
				oUnwrap = h2[:]
			} else {
				oHash = algo2A([]byte(ownerPw), oValSalt, uFull)
				oUnwrap = algo2A([]byte(ownerPw), oKeySalt, uFull)
			}
			oFull := append(append([]byte(nil), oHash...), append(oValSalt, oKeySalt...)...)
			blkO, _ := aes.NewCipher(oUnwrap)
			oe := make([]byte, 32)
			cipher.NewCBCEncrypter(blkO, make([]byte, 16)).CryptBlocks(oe, fileKey)

			stmEnc := encryptAES256Raw(fileKey, fmt.Appendf(nil, "BT /F1 12 Tf 72 700 Td (AES256 R%d OK) Tj ET", rev))
			objs := []string{
				`<< /Type /Catalog /Pages 2 0 R >>`,
				`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
				`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> /Contents 4 0 R >>`,
				fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stmEnc), stmEnc),
				fmt.Sprintf("<< /Filter /Standard /V 5 /R %d /Length 256 /P -4 /O <%x> /U <%x> /OE <%x> /UE <%x> /StmF /StdCF /StrF /StdCF /CF << /StdCF << /CFM /AESV3 /Length 32 >> >> >>", rev, oFull, uFull, oe, ue),
			}
			return buildSimplePDF(objs, 1, 0, " /Encrypt 5 0 R")
		}

		for _, rev := range []int{5, 6} {
			raw := buildV5(rev, "upass", "opass")
			if _, err := OpenWithOptions(raw, Options{Password: "bad"}); !errors.Is(err, ErrEncryptedPDF) {
				t.Fatalf("R%d expected ErrEncryptedPDF on bad password, got %v", rev, err)
			}
			for _, pw := range []string{"upass", "opass"} {
				doc, err := OpenWithOptions(raw, Options{Password: pw})
				if err != nil {
					t.Fatalf("Open R%d (%s): %v", rev, pw, err)
				}
				txt, _ := doc.ExtractPlainText()
				want := fmt.Sprintf("AES256 R%d OK", rev)
				if !strings.Contains(txt, want) {
					t.Fatalf("R%d (%s) txt=%q, want %q", rev, pw, txt, want)
				}
			}
		}
		_ = sha512.Size
	})
}

func TestFilters_CorruptZlib_TIFF4Bit_CCITT_ASCII85AndIndirectParms(t *testing.T) {
	t.Run("FlateCorruptAdler32", func(t *testing.T) {
		z := compressZlib(t, []byte("hello corrupt adler checksum"))
		z[len(z)-1] ^= 0xFF // corrupt trailing Adler-32
		out, err := decodeFlate(z, nil, nil)
		if err != nil || string(out) != "hello corrupt adler checksum" {
			t.Fatalf("decodeFlate corrupt adler = %q, err=%v", out, err)
		}
	})

	t.Run("TIFFPredictor2_4Bit", func(t *testing.T) {
		// 4 pixels (2 bytes per row): values [3, +2, +1, +1] -> decoded nibbles [3, 5, 6, 7] => 0x35 0x67
		encoded := []byte{0x32, 0x11}
		out := applyTIFFPredictor2(encoded, 4, 1, 4)
		if !bytes.Equal(out, []byte{0x35, 0x67}) {
			t.Fatalf("TIFF 4-bit = %x, want 3567", out)
		}
	})

	t.Run("ASCII85OverflowRejected", func(t *testing.T) {
		// "zzzzz" is invalid inside tuple, and "uuuuu" = 85^5-1 overflows 32 bits!
		if _, err := decodeASCII85([]byte("uuuuu~>"), nil); err == nil {
			t.Fatalf("expected overflow error for uuuuu")
		}
	})

	t.Run("CCITTFax_Group4_and_Group3_1D", func(t *testing.T) {
		// Group 4 (K=-1), 8 columns, 2 rows, BlackIs1=true:
		// Row 0: Horizontal "001" + white 2 ("0111") + black 6 ("0010") => 001 0111 0010 (first 2 white, last 6 black: 0x3F)
		// Row 1: V(0) "1" (a1=2) + V(0) "1" (a2=8) + EOFB "000000000001000000000001"
		// Bits: 00101110 01011000 00000000 10000000 00001000 => 0x2E 0x58 0x00 0x80 0x08
		g4Bytes := []byte{0x2E, 0x58, 0x00, 0x80, 0x08}
		parmsG4 := Dict{"K": Int(-1), "Columns": Int(8), "Rows": Int(2), "BlackIs1": Bool(true)}
		outG4, err := decodeCCITTFax(g4Bytes, parmsG4, nil)
		if err != nil {
			t.Fatalf("decodeCCITTFax G4: %v", err)
		}
		if !bytes.Equal(outG4, []byte{0x3F, 0x3F}) {
			t.Fatalf("G4 decoded = %x, want 3f3f", outG4)
		}

		// Group 3 1D (K=0), 8 columns, 1 row, BlackIs1=false: white 2 ("0111") + black 6 ("0010")
		// => white=1 black=0 in BlackIs1=false => 11000000 = 0xC0
		g3Bytes := []byte{0x72} // 0111 0010
		parmsG3 := Dict{"K": Int(0), "Columns": Int(8), "Rows": Int(1), "BlackIs1": Bool(false)}
		outG3, err := decodeCCITTFax(g3Bytes, parmsG3, nil)
		if err != nil {
			t.Fatalf("decodeCCITTFax G3: %v", err)
		}
		if !bytes.Equal(outG3, []byte{0xC0}) {
			t.Fatalf("G3 decoded = %x, want c0", outG3)
		}
	})

	t.Run("IndirectDecodeParmsArray", func(t *testing.T) {
		pngRaw := []byte{1, 10, 2, 3, 2, 1, 1, 0} // PNG Sub/Up on 3 bytes/row (cols=3, colors=1): row0=[10,12,15], row1=[11,13,15]
		z := compressZlib(t, pngRaw)
		objs := []string{
			`<< /Type /Catalog /Pages 2 0 R >>`,
			`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] >>`,
			fmt.Sprintf("<< /Filter [/FlateDecode] /DecodeParms [5 0 R] /Length %d >>\nstream\n%s\nendstream", len(z), z),
			`<< /Predictor 12 /Columns 3 /Colors 1 >>`,
		}
		doc, err := Open(buildSimplePDF(objs, 1, 0, ""))
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		stm, _ := AsStream(doc.Resolve(Ref{Num: 4, Gen: 0}))
		dec, err := doc.DecodeStream(stm)
		if err != nil || !bytes.Equal(dec, []byte{10, 12, 15, 11, 13, 15}) {
			t.Fatalf("indirect DecodeParms array decoded=%v err=%v", dec, err)
		}
	})
}

func TestXRef_HeaderOffset_FreeShadowing_UTF16LangEscape_And_Date(t *testing.T) {
	// Revision 1 has object 5 (/Author); Revision 2 frees object 5 ('f') and shifts PDF by 18 garbage bytes.
	prefix := []byte("GARBAGE_PREFIX_18B")
	rev1Objs := []string{
		`<< /Type /Catalog /Pages 2 0 R >>`,
		`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
		`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R >>`,
		`<< /Length 29 >>` + "\nstream\nBT 72 700 Td (Page Text) Tj ET\nendstream",
		`<FEFF001B656E001B0041006C006900630065>`, // UTF-16BE with ISO lang escape "\x1Ben\x1BAlice" -> "Alice"
	}
	rev1 := buildCustomPDF(rev1Objs, 1, 0, "", nil)
	prevXRef := bytes.Index(rev1, []byte("\nxref\n")) + 1

	var full bytes.Buffer
	full.Write(prefix)
	full.Write(rev1)
	// Incremental revision 2 frees object 5 and sets Info to 6 with non-D: date!
	obj6Off := full.Len() - len(prefix)
	full.WriteString("6 0 obj\n<< /Title (Shadow Test) /Author 5 0 R /CreationDate (20250409) >>\nendobj\n")
	xref2Off := full.Len() - len(prefix)
	fmt.Fprintf(&full, "xref\n5 2\n0000000000 00001 f \n%010d 00000 n \n", obj6Off)
	fmt.Fprintf(&full, "trailer\n<< /Size 7 /Root 1 0 R /Info 6 0 R /Prev %d >>\nstartxref\n%d\n%%%%EOF\n", prevXRef, xref2Off)

	doc, err := Open(full.Bytes())
	if err != nil {
		t.Fatalf("Open headerOffset+incremental: %v", err)
	}
	meta := doc.Metadata()
	// Object 5 was freed in revision 2 -> Author 5 0 R must resolve to Null (""), NOT "Alice"!
	if meta.Author != "" || meta.Title != "Shadow Test" || meta.CreationDate != "2025-04-09" {
		t.Fatalf("free shadowing / date failed: %+v", meta)
	}

	// Verify UTF-16 language escape stripper directly:
	if got := DecodePDFTextString([]byte("\xFE\xFF\x00\x1B\x00e\x00n\x00\x1B\x00H\x00i")); got != "Hi" {
		t.Fatalf("UTF-16 lang escape = %q, want Hi", got)
	}
}

func TestFonts_VariableLengthCMap_CJK_Standard14_Symbol_Differences_Type3(t *testing.T) {
	t.Run("VariableLengthCMap_NoCollision_And_ArrayBFRange", func(t *testing.T) {
		cmap := `/CIDInit /ProcSet findresource begin
begincodespacerange
<00> <7F>
<8140> <9FFC>
endcodespacerange
1 beginbfchar
<41> <0041>
endbfchar
2 beginbfrange
<00> <10> [<0030> <0031>]
<8140> <8141> <3042>
endbfrange
endcmap`
		fd := &fontDecoder{widths: make(map[uint32]float64), defaultWidth: 1000}
		fd.parseToUnicodeCMap([]byte(cmap))
		// Feed 0x81 0x40 (2-byte CJK 'あ') + 0x41 (1-byte ASCII 'A') + 0x01 (array bfrange '1')
		txt, _, _ := fd.DecodeStringDetailed([]byte{0x81, 0x40, 0x41, 0x01}, 0, 0, 12, 100)
		if txt != "あA1" {
			t.Fatalf("varlen CMap = %q, want あA1", txt)
		}
	})

	t.Run("PredefinedCJK_UTF16_And_Standard14_Widths", func(t *testing.T) {
		objs := []string{
			`<< /Type /Catalog /Pages 2 0 R >>`,
			`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R /F2 5 0 R >> >> /Contents 6 0 R >>`,
			`<< /Type /Font /Subtype /Type0 /BaseFont /KozMinPr6N-Regular /Encoding /UniJIS-UTF16-H /DescendantFonts [<< /Type /Font /Subtype /CIDFontType0 /DW 1000 >>] >>`,
			`<< /Type /Font /Subtype /Type1 /BaseFont /Times-Roman /Encoding << /BaseEncoding /StandardEncoding /Differences [65 /fi.liga /.notdef] >> >>`,
			`<< /Length 70 >>` + "\nstream\nBT /F1 12 Tf 72 720 Td <67714EAC> Tj /F2 12 Tf 72 700 Td (AB) Tj ET\nendstream",
		}
		doc, err := Open(buildSimplePDF(objs, 1, 0, ""))
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		pc, err := doc.pages[0].ExtractContent()
		if err != nil || len(pc.Runs) < 2 {
			t.Fatalf("ExtractContent: %+v err=%v", pc, err)
		}
		if pc.Runs[0].Text != "東京" {
			t.Fatalf("UniJIS-UTF16-H without ToUnicode = %q, want 東京", pc.Runs[0].Text)
		}
		// In /F2: code 65 ('A') -> /fi.liga -> "fi"; code 66 ('B') was replaced by .notdef -> cleared!
		if pc.Runs[1].Text != "fi" {
			t.Fatalf("StandardEncoding + Differences = %q, want fi", pc.Runs[1].Text)
		}
	})

	t.Run("AGL_Suffix_And_MultiUni_And_Type3Matrix", func(t *testing.T) {
		if got := glyphNameToUnicode("f_i.liga"); got != "fi" {
			t.Fatalf("f_i.liga = %q", got)
		}
		if got := glyphNameToUnicode("uni00610301"); got != "a\u0301" {
			t.Fatalf("uni00610301 = %q", got)
		}
		objs := []string{
			`<< /Type /Catalog /Pages 2 0 R >>`,
			`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << /Font << /T3 << /Type /Font /Subtype /Type3 /FontMatrix [0.01 0 0 0.01 0 0] /FirstChar 65 /LastChar 65 /Widths [40] >> >> >> /Contents 4 0 R >>`,
			`<< /Length 36 >>` + "\nstream\nBT /T3 10 Tf 10 100 Td (AA) Tj ET\nendstream",
		}
		doc, err := Open(buildSimplePDF(objs, 1, 0, ""))
		if err != nil {
			t.Fatalf("Open Type3: %v", err)
		}
		pc, _ := doc.pages[0].ExtractContent()
		// Width = 40 * (0.01 * 1000 = 10) = 400 per 'A' -> 2 chars * 0.4 * 10pt = 8pt.
		if len(pc.Runs) != 1 || math.Abs((pc.Runs[0].Rect[2]-pc.Runs[0].Rect[0])-8.0) > 0.1 {
			t.Fatalf("Type3 width rect = %+v", pc.Runs)
		}
	})
}

func TestContent_FormFontIsolation_Rotate90_CropBox_Tw_TJ_ActualText_Artifact_FakeBold_InlineImage(t *testing.T) {
	objs := []string{
		`<< /Type /Catalog /Pages 2 0 R >>`,
		`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
		// Page rotated 90 degrees with non-zero CropBox [100 100 500 700] -> upright size 600 x 400.
		// Page /F1 maps 0x41->A (WinAnsi). Form /Fm1 defines its OWN /F1 (obj 5) mapping 0x41->Z!
		`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /CropBox [100 100 500 700] /Rotate 90 /Resources << /Font << /F1 4 0 R >> /XObject << /Fm1 6 0 R >> >> /Contents 7 0 R >>`,
		`<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>`,
		`<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding << /BaseEncoding /WinAnsiEncoding /Differences [65 /Z] >> >>`,
		`<< /Type /XObject /Subtype /Form /Resources << /Font << /F1 5 0 R >> >> /Length 31 >>` + "\nstream\nBT /F1 12 Tf 150 200 Td (A) Tj ET\nendstream",
		strings.TrimSpace(`
<< /Length 360 >>
stream
/Artifact BMC
BT /F1 10 Tf 120 680 Td (CONFIDENTIAL HEADER) Tj ET
EMC
/Span << /ActualText (ff) >> BDC
BT /F1 12 Tf 120 640 Td (X) Tj (Y) Tj ET
EMC
BT /F1 12 Tf 5 Tw 120 500 Td [(hello)-130(world)-2500(col2)] TJ ET
BT /F1 12 Tf 120 460 Td (BoldFake) Tj ET
BT /F1 12 Tf 120.4 460 Td (BoldFake) Tj ET
/Fm1 Do
BT /F1 12 Tf 120 420 Td (A) Tj ET
BI /W 1 /H 1 /CS /G /BPC 1 ID z EI
endstream`),
	}
	doc, err := Open(buildSimplePDF(objs, 1, 0, ""))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	pc, err := doc.pages[0].ExtractContent()
	if err != nil {
		t.Fatalf("ExtractContent: %v", err)
	}
	if pc.Width != 600 || pc.Height != 400 {
		t.Fatalf("rotated CropBox size = %.0fx%.0f, want 600x400", pc.Width, pc.Height)
	}
	txt, _ := doc.ExtractPlainText()
	if strings.Contains(txt, "CONFIDENTIAL HEADER") {
		t.Fatalf("/Artifact should be excluded from plain text, got:\n%s", txt)
	}
	if !strings.Contains(txt, "ff") || strings.Contains(txt, "XY") {
		t.Fatalf("/ActualText failed, got:\n%s", txt)
	}
	if !strings.Contains(txt, "hello world") {
		t.Fatalf("TJ tight space -130 failed, got:\n%s", txt)
	}
	if !strings.Contains(txt, "\n\nZ\n\n") && !strings.Contains(txt, "Z") {
		t.Fatalf("Form XObject /F1 should decode Z cleanly without colliding with Page /F1, got:\n%s", txt)
	}
	if !strings.Contains(txt, "A") {
		t.Fatalf("Page /F1 after /Fm1 Do should decode A cleanly, got:\n%s", txt)
	}
	// Verify fake-bold dedupe dropped duplicate and set Bold=true
	foundFakeBold := false
	boldCount := 0
	for _, r := range pc.Runs {
		if strings.TrimSpace(r.Text) == "BoldFake" {
			boldCount++
			foundFakeBold = r.Bold
		}
	}
	if boldCount != 1 || !foundFakeBold {
		t.Fatalf("fake bold dedupe count=%d bold=%v", boldCount, foundFakeBold)
	}
}

func TestLayout_Real2Column_3Column_Bullets_IndentedNovel_CJK_RunningHeadersRoman(t *testing.T) {
	t.Run("RealTwoColumnAndSingleGroupedUL", func(t *testing.T) {
		var sb strings.Builder
		sb.WriteString("BT /F1 18 Tf 72 750 Td (Paper Title Spanning Page) Tj ET\n")
		// Left column [60..250]
		for i := 0; i < 4; i++ {
			fmt.Fprintf(&sb, "BT /F1 11 Tf 60 %d Td (Left col line %d words here) Tj ET\n", 700-i*16, i+1)
		}
		// Right column [320..520] at SAME baselines!
		for i := 0; i < 4; i++ {
			fmt.Fprintf(&sb, "BT /F1 11 Tf 320 %d Td (Right col line %d words here) Tj ET\n", 700-i*16, i+1)
		}
		// Grouped bullet list below (2 items)
		sb.WriteString("BT /F1 11 Tf 60 580 Td (\x95) Tj 14 0 Td (Bullet alpha) Tj ET\n")
		sb.WriteString("BT /F1 11 Tf 60 562 Td (\x95) Tj 14 0 Td (Bullet beta) Tj ET\n")

		content := sb.String()
		objs := []string{
			`<< /Type /Catalog /Pages 2 0 R >>`,
			`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 600 800] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >> >> >> /Contents 4 0 R >>`,
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		}
		doc, _ := Open(buildSimplePDF(objs, 1, 0, ""))
		secs, _ := doc.ExtractSections()
		txt := secs[0].PlainText
		idxL4 := strings.Index(txt, "Left col line 4")
		idxR1 := strings.Index(txt, "Right col line 1")
		if idxL4 < 0 || idxR1 < 0 || idxL4 > idxR1 {
			t.Fatalf("2-column reading order broken! txt:\n%s", txt)
		}
		html := secs[0].HTML
		if strings.Count(html, "<ul>") != 1 || !strings.Contains(html, "<li>Bullet alpha</li>") || !strings.Contains(html, "<li>Bullet beta</li>") {
			t.Fatalf("expected single <ul> grouping both items:\n%s", html)
		}
	})

	t.Run("RealThreeColumn", func(t *testing.T) {
		var sb strings.Builder
		for i := 0; i < 3; i++ {
			y := 700 - i*16
			fmt.Fprintf(&sb, "BT /F1 11 Tf 40 %d Td (C1_%d alpha) Tj ET\n", y, i+1)
			fmt.Fprintf(&sb, "BT /F1 11 Tf 230 %d Td (C2_%d beta) Tj ET\n", y, i+1)
			fmt.Fprintf(&sb, "BT /F1 11 Tf 420 %d Td (C3_%d gamma) Tj ET\n", y, i+1)
		}
		content := sb.String()
		objs := []string{
			`<< /Type /Catalog /Pages 2 0 R >>`,
			`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 600 800] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >> >> >> /Contents 4 0 R >>`,
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		}
		doc, _ := Open(buildSimplePDF(objs, 1, 0, ""))
		txt, _ := doc.ExtractPlainText()
		i1, i2, i3 := strings.Index(txt, "C1_3"), strings.Index(txt, "C2_1"), strings.Index(txt, "C3_1")
		if i1 < 0 || i2 < 0 || i3 < 0 || !(i1 < i2 && i2 < i3) {
			t.Fatalf("3-column order broken:\n%s", txt)
		}
	})

	t.Run("IndentedNovelParagraph_ShortLastLine_SoftHyphen_CJK", func(t *testing.T) {
		if got := joinDeHyphenated("inter\u00AD", "national"); got != "international" {
			t.Fatalf("soft hyphen = %q", got)
		}
		if got := joinDeHyphenated("日本語の", "文章"); got != "日本語の文章" {
			t.Fatalf("CJK join = %q, want no space", got)
		}

		blocks := []Block{
			{Text: "First indented line fills right edge cleanly", Rect: [4]float64{90, 700, 500, 712}, LastLineRect: [4]float64{90, 700, 500, 712}, FontSize: 12},
			{Text: "and wraps to second line ending short.", Rect: [4]float64{72, 684, 240, 696}, LastLineRect: [4]float64{72, 684, 240, 696}, FontSize: 12},
			{Text: "Second paragraph starts cleanly on next line.", Rect: [4]float64{72, 668, 490, 680}, LastLineRect: [4]float64{72, 668, 490, 680}, FontSize: 12},
			{Text: "Indented third paragraph.", Rect: [4]float64{96, 652, 300, 664}, LastLineRect: [4]float64{96, 652, 300, 664}, FontSize: 12},
		}
		joined := joinWrappedLines(blocks, 600)
		if len(joined) != 3 {
			t.Fatalf("expected 3 paragraphs, got %d: %+v", len(joined), joined)
		}
		if !strings.Contains(joined[0].Text, "First indented line fills right edge cleanly and wraps to second line ending short.") {
			t.Fatalf("p1 = %q", joined[0].Text)
		}
	})

	t.Run("4Pages_RunningHeaderRoman_And_NestedOutlineUnwrap", func(t *testing.T) {
		var objs []string
		objs = append(objs,
			`<< /Type /Catalog /Pages 2 0 R /Outlines 3 0 R >>`,
			`<< /Type /Pages /Kids [4 0 R 5 0 R 6 0 R 7 0 R] /Count 4 >>`,
			// Root outline wrapper with 1 top item having 2 children -> unwrap to 2 chapters!
			`<< /Type /Outlines /First << /Title (Whole Book) /Dest [4 0 R /Fit] /First << /Title (Part A) /Dest [4 0 R /Fit] /Next << /Title (Part B) /Dest [6 0 R /Fit] >> >> >> >>`,
		)
		romans := []string{"i", "ii", "iii", "iv"}
		for i := 0; i < 4; i++ {
			objs = append(objs, fmt.Sprintf(`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 600 800] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> /Contents %d 0 R >>`, 8+i))
		}
		for i := 0; i < 4; i++ {
			c := fmt.Sprintf("BT /F1 9 Tf 72 760 Td (Novel Header %d) Tj ET\nBT /F1 12 Tf 72 600 Td (Unique Page %d Body) Tj ET\nBT /F1 9 Tf 290 25 Td (%s) Tj ET", i+1, i+1, romans[i])
			objs = append(objs, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(c), c))
		}
		doc, err := Open(buildSimplePDF(objs, 1, 0, ""))
		if err != nil {
			t.Fatalf("Open 4p: %v", err)
		}
		secs, _ := doc.ExtractSections()
		if len(secs) != 2 || secs[0].Title != "Part A" || secs[1].Title != "Part B" {
			t.Fatalf("single-root outline unwrap failed: %+v", secs)
		}
		if strings.Contains(secs[0].PlainText, "Novel Header") || strings.Contains(secs[1].PlainText, "iii") {
			t.Fatalf("running header / roman numeral footer leaked:\n%s\n---\n%s", secs[0].PlainText, secs[1].PlainText)
		}
	})
}

func TestImages_ChainedDCT_ResourcesCS_1BitDecode_ResampledSMask_And_EarlyCover(t *testing.T) {
	// 1) Chained [/FlateDecode /DCTDecode] JPEG image
	fakeJPEG := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01, 0xFF, 0xD9}
	jpegFlate := compressZlib(t, fakeJPEG)

	// 2) Named /ColorSpace /MyGray with 1-bit /Decode [1 0] (inverted binary: bit 0 -> white 255) + 1x1 SMask resampled to 2x2
	// 2x2 pixels, rowBytes = 1 per row, bit=0 (0x00, 0x00) -> with /Decode [1 0], white!
	raw1Bit := []byte{0x00, 0x00}
	smask1x1 := []byte{128}

	objs := []string{
		`<< /Type /Catalog /Pages 2 0 R >>`,
		`<< /Type /Pages /Kids [3 0 R 9 0 R] /Count 2 >>`,
		`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << /ColorSpace << /MyGray /DeviceGray >> /XObject << /Im1 5 0 R /Im2 6 0 R >> >> /Contents 4 0 R >>`,
		`<< /Length 52 >>` + "\nstream\nq 50 0 0 50 10 100 cm /Im1 Do Q\nq 50 0 0 50 70 100 cm /Im2 Do Q\nendstream",
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 4 /Height 4 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter [/FlateDecode /DCTDecode] /Length %d >>\nstream\n%s\nendstream", len(jpegFlate), jpegFlate),
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /MyGray /BitsPerComponent 1 /Decode [1 0] /SMask 7 0 R /Length %d >>\nstream\n%s\nendstream", len(raw1Bit), raw1Bit),
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /Length %d >>\nstream\n%s\nendstream", len(smask1x1), smask1x1),
		`<< /Length 2 >>` + "\nstream\n\n\nendstream",
		`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << /XObject << /ImBadJPX 10 0 R >> >> /Contents 11 0 R >>`,
		`<< /Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /JPXDecode /Length 8 >>` + "\nstream\n\x00\x00\x00\x0CjP  \nendstream",
		`<< /Length 24 >>` + "\nstream\nq 10 0 0 10 0 0 cm /ImBadJPX Do Q\nendstream",
	}

	doc, err := Open(buildSimplePDF(objs, 1, 0, ""))
	if err != nil {
		t.Fatalf("Open images: %v", err)
	}
	cov, ok := doc.ExtractCoverImage(1, nil)
	if !ok || cov.MIMEType != "image/jpeg" || !bytes.Equal(cov.Data, fakeJPEG) {
		t.Fatalf("ExtractCoverImage chained DCT = ok=%v mime=%s data=%x", ok, cov.MIMEType, cov.Data)
	}

	imgs, err := doc.ExtractImages()
	if err != nil || len(imgs) != 3 {
		t.Fatalf("ExtractImages got %d imgs, err=%v", len(imgs), err)
	}
	if imgs[1].MIMEType != "image/png" {
		t.Fatalf("1-bit Decode img mime = %s", imgs[1].MIMEType)
	}
	decodedPNG, err := png.Decode(bytes.NewReader(imgs[1].Data))
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	px := color.NRGBAModel.Convert(decodedPNG.At(0, 0)).(color.NRGBA)
	if px.R != 255 || px.G != 255 || px.B != 255 || px.A != 128 {
		t.Fatalf("expected white (255,255,255,128) via /Decode [1 0] + resampled SMask, got %+v", px)
	}
	if imgs[2].MIMEType != "image/jp2" {
		t.Fatalf("JPX image should stay image/jp2 (not corrupt pixelsToNRGBA), got %s", imgs[2].MIMEType)
	}
}

func TestAdversarial_MaliciousPDFs_NoPanicAndBounded(t *testing.T) {
	t.Run("LengthMaxInt64", func(t *testing.T) {
		objs := []string{
			`<< /Type /Catalog /Pages 2 0 R >>`,
			`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Contents 4 0 R >>`,
			`<< /Length 9223372036854775807 >>` + "\nstream\nBT (Hi) Tj ET\nendstream",
		}
		doc, err := Open(buildSimplePDF(objs, 1, 0, ""))
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		if _, err := doc.ExtractPlainText(); err != nil {
			t.Fatalf("ExtractPlainText: %v", err)
		}
	})

	t.Run("ObjStmHugeN", func(t *testing.T) {
		body := compressZlib(t, []byte("5 0 << /Title (Safe) >>"))
		objs := []string{
			`<< /Type /Catalog /Pages 2 0 R >>`,
			`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] >>`,
			fmt.Sprintf("<< /Type /ObjStm /N 1000000000 /First 4 /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream", len(body), body),
		}
		doc, _ := Open(buildSimplePDF(objs, 1, 0, ""))
		if doc != nil {
			_, _ = doc.loadObjectStream(4, nil)
		}
	})

	t.Run("PNGPredictorHugeColumns", func(t *testing.T) {
		z := compressZlib(t, []byte{0, 1, 2, 3})
		_, err := decodeFlate(z, Dict{"Predictor": Int(12), "Columns": Int(1000000000), "Colors": Int(1)}, nil)
		if !errors.Is(err, ErrDecodeBudget) {
			t.Fatalf("expected ErrDecodeBudget for huge predictor Columns, got %v", err)
		}
	})

	t.Run("InvalidEncryptionKeyLen256InV2", func(t *testing.T) {
		objs := []string{
			`<< /Type /Catalog /Pages 2 0 R >>`,
			`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] >>`,
			fmt.Sprintf("<< /Filter /Standard /V 2 /R 3 /Length 256 /P -4 /O <%x> /U <%x> >>", bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)),
		}
		if _, err := Open(buildSimplePDF(objs, 1, 0, " /Encrypt 4 0 R")); !errors.Is(err, ErrEncryptedPDF) {
			t.Fatalf("expected ErrEncryptedPDF on invalid keyLen, got %v", err)
		}
	})

	t.Run("HugeImageDimensionsOverflowCheck", func(t *testing.T) {
		objs := []string{
			`<< /Type /Catalog /Pages 2 0 R >>`,
			`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources << /XObject << /Im1 5 0 R >> >> /Contents 4 0 R >>`,
			`<< /Length 21 >>` + "\nstream\nq 10 0 0 10 0 0 cm /Im1 Do Q\nendstream",
			`<< /Type /XObject /Subtype /Image /Width 3000000000 /Height 3000000000 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Length 3 >>` + "\nstream\n\xff\x00\x00\nendstream",
		}
		doc, err := Open(buildSimplePDF(objs, 1, 0, ""))
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		imgs, _ := doc.ExtractImages()
		if len(imgs) != 0 {
			t.Fatalf("overflow image should be skipped, got %d", len(imgs))
		}
	})

	t.Run("XRefCountOverflow", func(t *testing.T) {
		raw := []byte("%PDF-1.7\nxref\n0 9223372036854775800\ntrailer\n<< /Size 1 >>\nstartxref\n9\n%%EOF\n")
		if _, err := Open(raw); err == nil {
			t.Fatalf("expected error on absurd xref count")
		}
	})

	t.Run("TIFFPredictor2SubByteHugeColumns", func(t *testing.T) {
		z := compressZlib(t, []byte{0xAA})
		_, err := decodeFlate(z, Dict{"Predictor": Int(2), "Columns": Int(268435456), "Colors": Int(1), "BitsPerComponent": Int(1)}, nil)
		if !errors.Is(err, ErrDecodeBudget) {
			t.Fatalf("expected ErrDecodeBudget for huge TIFF Predictor 2 sub-byte columns, got %v", err)
		}
	})
}

func TestCCITTBlackRun57_58_60PrefixFreeAndDecode(t *testing.T) {
	checkPrefixFree := func(name string, codes []ccittCode) {
		t.Helper()
		for i := range codes {
			for j := range codes {
				if i == j {
					continue
				}
				if strings.HasPrefix(codes[i].bits, codes[j].bits) {
					t.Fatalf("%s prefix collision: val=%d (%q) starts with val=%d (%q)",
						name, codes[i].val, codes[i].bits, codes[j].val, codes[j].bits)
				}
			}
		}
	}
	checkPrefixFree("whiteRunCodes", whiteRunCodes)
	checkPrefixFree("blackRunCodes", blackRunCodes)
	checkPrefixFree("mode2DCodes", mode2DCodes)

	// Encode a 64-px Group 3 1D row: 0 white + 57 black + 1 white + 6 black, then 58 black, then 60 black.
	packBits := func(bitStr string) []byte {
		var out []byte
		var cur byte
		nBits := 0
		for i := 0; i < len(bitStr); i++ {
			cur = (cur << 1) | (bitStr[i] - '0')
			nBits++
			if nBits == 8 {
				out = append(out, cur)
				cur = 0
				nBits = 0
			}
		}
		if nBits > 0 {
			out = append(out, cur<<uint(8-nBits))
		}
		return out
	}

	codeOf := func(codes []ccittCode, val int) string {
		for _, c := range codes {
			if c.val == val {
				return c.bits
			}
		}
		t.Fatalf("missing CCITT code for %d", val)
		return ""
	}

	countLeadingBlack := func(decoded []byte, width int) int {
		n := 0
		for x := 0; x < width; x++ {
			if (decoded[x>>3]>>uint(7-(x&7)))&1 == 0 {
				n++
			} else {
				break
			}
		}
		return n
	}

	for _, runLen := range []int{57, 58, 60} {
		bitStream := codeOf(whiteRunCodes, 0) + codeOf(blackRunCodes, runLen) + codeOf(whiteRunCodes, 64-runLen)
		raw := packBits(bitStream)
		dec, err := decodeCCITTFax(raw, Dict{"K": Int(0), "Columns": Int(64), "Rows": Int(1)}, nil)
		if err != nil {
			t.Fatalf("decodeCCITTFax(black=%d): %v", runLen, err)
		}
		if got := countLeadingBlack(dec, 64); got != runLen {
			t.Fatalf("black run %d decoded as %d black pixels", runLen, got)
		}
	}
}

func TestPDFP1HybridXRefBudgetsASCII85CryptAndContentLayout(t *testing.T) {
	t.Run("PDF03_HybridXRefStmOverridesClassicFree", func(t *testing.T) {
		var out bytes.Buffer
		out.WriteString("%PDF-1.5\n")
		off1 := out.Len()
		out.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
		// Obj 2 lives inside /ObjStm 4 (not directly as indirect object).
		off3 := out.Len()
		out.WriteString("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] >>\nendobj\n")

		// ObjStm 4 contains obj 2 at offset 0: "<< /Type /Pages /Kids [3 0 R] /Count 1 >>"
		stmBody := []byte("2 0 << /Type /Pages /Kids [3 0 R] /Count 1 >>")
		first := 4
		off4 := out.Len()
		fmt.Fprintf(&out, "4 0 obj\n<< /Type /ObjStm /N 1 /First %d /Length %d >>\nstream\n%s\nendstream\nendobj\n", first, len(stmBody), stmBody)

		// Hybrid /XRefStm (obj 5) pointing obj 2 -> (type 2, ObjStm 4, idx 0)
		var xrefStm bytes.Buffer
		writeXRefEntry := func(typ byte, f1 uint32, f2 uint16) {
			xrefStm.WriteByte(typ)
			var b4 [4]byte
			binary.BigEndian.PutUint32(b4[:], f1)
			xrefStm.Write(b4[:])
			var b2 [2]byte
			binary.BigEndian.PutUint16(b2[:], f2)
			xrefStm.Write(b2[:])
		}
		writeXRefEntry(2, 4, 0) // obj 2 compressed in ObjStm 4 index 0
		off5 := out.Len()
		fmt.Fprintf(&out, "5 0 obj\n<< /Type /XRef /Size 6 /Index [2 1] /W [1 4 2] /Length %d >>\nstream\n%s\nendstream\nendobj\n", xrefStm.Len(), xrefStm.Bytes())

		classicXRef := out.Len()
		fmt.Fprintf(&out, "xref\n0 6\n0000000000 65535 f \n%010d 00000 n \n0000000000 65535 f \n%010d 00000 n \n%010d 00000 n \n%010d 00000 n \n",
			off1, off3, off4, off5)
		fmt.Fprintf(&out, "trailer\n<< /Size 6 /Root 1 0 R /XRefStm %d >>\nstartxref\n%d\n%%%%EOF\n", off5, classicXRef)

		doc, err := Open(out.Bytes())
		if err != nil {
			t.Fatalf("Open hybrid PDF failed: %v", err)
		}
		if doc.PageCount() != 1 {
			t.Fatalf("hybrid PageCount = %d, want 1", doc.PageCount())
		}
	})

	t.Run("PDF04_BudgetsAndCCITTColumns", func(t *testing.T) {
		chain := Array{}
		for i := 0; i < maxFilterChainDepth+1; i++ {
			chain = append(chain, Name("ASCIIHexDecode"))
		}
		if _, err := decodeFilters([]byte("41>"), Dict{"Filter": chain}, nil); !errors.Is(err, ErrDecodeBudget) {
			t.Fatalf("expected ErrDecodeBudget on excessive filter chain, got %v", err)
		}
		if _, err := decodeCCITTFax([]byte{0xFF}, Dict{"Columns": Int(1 << 20)}, nil); !errors.Is(err, ErrDecodeBudget) {
			t.Fatalf("expected ErrDecodeBudget on huge CCITT Columns, got %v", err)
		}
	})

	t.Run("PDF05_ASCII85PrefixAndTrailingOverflow", func(t *testing.T) {
		dec, err := decodeASCII85([]byte("  <~87cURDZ~>"), nil)
		if err != nil || string(dec) != "Hello" {
			t.Fatalf("decodeASCII85(<~) = %q, err=%v", dec, err)
		}
		if _, err := decodeASCII85([]byte("uuuu~>"), nil); err == nil {
			t.Fatalf("expected error on ASCII85 trailing tuple overflow (uuuu~>)")
		}
	})

	t.Run("PDF06_CryptV4CFLenUnknownCFMPDFDocAndSASLprep", func(t *testing.T) {
		fileID := []byte("0123456789abcdef")

		// Unknown /CFM must return ErrEncryptedPDF rather than cryptNone plaintext pass-through.
		badCFObjs := []string{
			`<< /Type /Catalog /Pages 2 0 R >>`,
			`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] >>`,
			`<< /Filter /Standard /V 4 /R 4 /Length 128 /P -4 /O <` + strings.Repeat("00", 32) + `> /U <` + strings.Repeat("00", 32) + `> /StmF /BadCF /StrF /BadCF /CF << /BadCF << /CFM /AESV99 >> >> >>`,
		}
		if _, err := Open(buildSimplePDF(badCFObjs, 1, 0, " /Encrypt 4 0 R")); !errors.Is(err, ErrEncryptedPDF) {
			t.Fatalf("expected ErrEncryptedPDF on unknown /CFM, got %v", err)
		}

		// V4 /CF/<name>/Length=16 without top-level /Length + PDFDocEncoding Euro (€ -> 0xA0).
		euroRaw := encodePDFDocPassword("€pw")
		if len(euroRaw) != 3 || euroRaw[0] != 0xA0 {
			t.Fatalf("unexpected PDFDocEncoding for €pw: %x", euroRaw)
		}
		sum := md5.Sum(padPasswordBytes([]byte("own4")))
		okKey := sum[:]
		for i := 0; i < 50; i++ {
			s := md5.Sum(okKey[:16])
			okKey = s[:]
		}
		oVal := append([]byte(nil), padPasswordBytes(euroRaw)...)
		for i := 0; i < 20; i++ {
			ik := make([]byte, 16)
			for j := range ik {
				ik[j] = okKey[j] ^ byte(i)
			}
			c, _ := rc4.NewCipher(ik)
			c.XORKeyStream(oVal, oVal)
		}
		fileKey, uVal := func() ([]byte, []byte) {
			h := md5.New()
			h.Write(padPasswordBytes(euroRaw))
			h.Write(oVal)
			var pBuf [4]byte
			permVal := int32(-4)
			binary.LittleEndian.PutUint32(pBuf[:], uint32(permVal))
			h.Write(pBuf[:])
			h.Write(fileID)
			s := h.Sum(nil)
			for i := 0; i < 50; i++ {
				sum2 := md5.Sum(s[:16])
				s = sum2[:]
			}
			fk := append([]byte(nil), s[:16]...)
			uh := md5.New()
			uh.Write(pdfPadding)
			uh.Write(fileID)
			u := append(append([]byte(nil), uh.Sum(nil)[:16]...), bytes.Repeat([]byte{0}, 16)...)
			for i := 0; i < 20; i++ {
				ik := make([]byte, 16)
				for j := range ik {
					ik[j] = fk[j] ^ byte(i)
				}
				c, _ := rc4.NewCipher(ik)
				c.XORKeyStream(u[:16], u[:16])
			}
			return fk, u
		}()
		stmEnc := encryptAES128Object(fileKey, 4, []byte("BT /F1 12 Tf 72 700 Td (Euro V4 OK) Tj ET"))
		v4Objs := []string{
			`<< /Type /Catalog /Pages 2 0 R >>`,
			`<< /Type /Pages /Kids [3 0 R] /Count 1 >>`,
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> /Contents 4 0 R >>`,
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stmEnc), stmEnc),
			fmt.Sprintf("<< /Filter /Standard /V 4 /R 4 /P -4 /O <%x> /U <%x> /StmF /StdCF /StrF /StdCF /CF << /StdCF << /CFM /AESV2 /Length 16 >> >> >>", oVal, uVal),
		}
		docV4, err := OpenWithOptions(buildSimplePDF(v4Objs, 1, 0, fmt.Sprintf(" /Encrypt 5 0 R /ID [<%x> <%x>]", fileID, fileID)), Options{Password: "€pw"})
		if err != nil {
			t.Fatalf("Open V4 PDFDocEncoding without top /Length failed: %v", err)
		}
		if txt, _ := docV4.ExtractPlainText(); !strings.Contains(txt, "Euro V4 OK") {
			t.Fatalf("expected V4 text, got %q", txt)
		}

		// R6 SASLprep NFKC normalization: PDF keyed with "café", opened with decomposed "cafe\u0301" + soft hyphen.
		if got := string(saslPrepPassword("cafe\u0301\u00AD")); got != "café" {
			t.Fatalf("saslPrepPassword = %q, want café", got)
		}
	})

	t.Run("PDF07_ActualTextEmptyInlineEIExtGStateAndSkippedImgSync", func(t *testing.T) {
		// Minimal valid 2x2 RGB raw DeviceRGB 12 bytes (2*2*3) unencoded!
		rgb2x2 := bytes.Repeat([]byte{0x20, 0x40, 0x60}, 4)

		content := "/GS1 gs q 1 0 0 1 0 0 cm Q BT 72 700 Td (FromGS) Tj " +
			"/Span << /ActualText () >> BDC /F1 12 Tf 72 680 Td (Suppressed) Tj EMC " +
			"/F1 12 Tf 72 660 Td (Visible-\xAD) Tj ET " +
			"q BI /W 1 /H 1 /CS /G /BPC 8 ID \x00 EI \x01 binary EI Q " +
			"q 100 0 0 100 72 400 cm /ImGood Do Q"
		objs := []string{
			`<< /Type /Catalog /Pages 2 0 R >>`,
			`<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>`,
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 300] /Resources << /XObject << /ImTiny 5 0 R >> >> /Contents 6 0 R >>`,
			`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 800] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >> >> /ExtGState << /GS1 << /Font [7 0 R 12] >> >> /XObject << /ImGood 8 0 R >> >> /Contents 9 0 R >>`,
			`<< /Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /Length 1 >>` + "\nstream\n\x00\nendstream",
			`<< /Length 21 >>` + "\nstream\nq 10 0 0 10 0 0 cm /ImTiny Do Q\nendstream",
			`<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>`,
			fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Length %d >>\nstream\n%s\nendstream", len(rgb2x2), rgb2x2),
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		}
		doc, err := Open(buildSimplePDF(objs, 1, 0, ""))
		if err != nil {
			t.Fatalf("Open PDF07: %v", err)
		}
		txt, _ := doc.ExtractPlainText()
		if !strings.Contains(txt, "FromGS") {
			t.Fatalf("expected ExtGState font text preserved: %q", txt)
		}
		if strings.Contains(txt, "Suppressed") {
			t.Fatalf("expected empty /ActualText () to suppress inner text: %q", txt)
		}
		if !strings.Contains(txt, "Visible-") {
			t.Fatalf("expected WinAnsi 0xAD mapped to ASCII '-' in %q", txt)
		}
		secs, err := doc.ExtractSections()
		if err != nil {
			t.Fatalf("ExtractSections: %v", err)
		}
		joined := ""
		for _, s := range secs {
			joined += s.HTML
		}
		if !strings.Contains(joined, "images/pdf-img-0001.png") {
			t.Fatalf("expected page 2 image mapped to pdf-img-0001.png despite skipped 1x1 on page 1, got %s", joined)
		}
	})
}
