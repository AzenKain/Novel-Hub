package deckdoc

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func pptRec(verInst uint16, recType uint16, payload []byte) []byte {
	out := make([]byte, 8+len(payload))
	binary.LittleEndian.PutUint16(out[0:2], verInst)
	binary.LittleEndian.PutUint16(out[2:4], recType)
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(payload)))
	copy(out[8:], payload)
	return out
}

func TestPPTBinaryRecordsColorSchemePicturesAndTextbox(t *testing.T) {
	// Test COLORREF scheme resolution & direct RGB
	scheme := [8]string{"#FFFFFF", "#111111", "#808080", "#2563EB", "#EA580C", "#16A34A", "#0563C1", "#954F72"}
	if c, ok := resolvePPTColor(0x08000003, scheme); !ok || c != "#2563EB" {
		t.Fatalf("scheme slot 3 got (%s, %v), want #2563EB", c, ok)
	}
	if c, ok := resolvePPTColor(0xFE332211, scheme); !ok || c != "#112233" {
		t.Fatalf("direct RGB got (%s, %v), want #112233", c, ok)
	}

	// Test BLIP picture extraction (PNG with 16-byte UID + 1-byte tag)
	blipPayload := append(make([]byte, 17), []byte("\x89PNG\r\n\x1a\npayload")...)
	picStream := pptRec(0x6E00, 0xF01E, blipPayload)
	assets := parsePPTPicturesStream(picStream)
	if len(assets) != 1 || assets[0].MediaType != "image/png" {
		t.Fatalf("unexpected BLIP assets: %+v", assets)
	}

	// Test ClientTextbox: Title + Body + StyleTextPropAtom (bold + 28pt + centered)
	text := "Hello Binary\rLine Two"
	textBytes := []byte(text)
	// StyleTextPropAtom:
	// Para 1: count=13, level=0, mask=0x0800 (align), align=1 (center)
	// Para 2: count=9, level=1, mask=0x0001 (bulletFlags=1)
	// Char 1: count=22, mask=0x00020001 (cf=1 bold, sz=28; bit 16 fontRef omitted)
	var st bytes.Buffer
	wU32 := func(v uint32) { _ = binary.Write(&st, binary.LittleEndian, v) }
	wU16 := func(v uint16) { _ = binary.Write(&st, binary.LittleEndian, v) }
	wU32(13)
	wU16(0)
	wU32(0x0800)
	wU16(1) // center
	wU32(9)
	wU16(1)
	wU32(0x0001)
	wU16(1) // bullet
	wU32(22)
	wU32(0x00020001)
	wU16(1)  // bold
	wU16(28) // 28pt

	var tbPay []byte
	hdr := make([]byte, 4)
	binary.LittleEndian.PutUint32(hdr, 0) // Title
	tbPay = append(tbPay, pptRec(0, pptRecTextHeaderAtom, hdr)...)
	tbPay = append(tbPay, pptRec(0, pptRecTextBytesAtom, textBytes)...)
	tbPay = append(tbPay, pptRec(0, pptRecStyleTextPropAtom, st.Bytes())...)

	tb, textType := parsePPTClientTextbox(tbPay, []string{"Arial"}, scheme, nil, nil)
	if textType != 0 || tb == nil || len(tb.Paragraphs) != 2 {
		t.Fatalf("unexpected textbox: %+v", tb)
	}
	if tb.Paragraphs[0].Align != "center" || !tb.Paragraphs[0].Runs[0].Bold || tb.Paragraphs[0].Runs[0].FontSizePt != 28 {
		t.Fatalf("para 0 failed style decoding: %+v", tb.Paragraphs[0])
	}
	if tb.Paragraphs[1].BulletType != "char" || tb.Paragraphs[1].Level != 1 {
		t.Fatalf("para 1 failed bullet decoding: %+v", tb.Paragraphs[1])
	}
}

// Unused bytes import check
var _ = strings.Contains

func TestPPTBinaryExtendedSpecFixes(t *testing.T) {
	scheme := [8]string{"#FFFFFF", "#111111", "#808080", "#000000", "#2563EB", "#EA580C", "#16A34A", "#9333EA"}

	// 1. Verify TextPFException wrapFlags (single uint16 for 0x000E0000) & TextCFException PPT 2002+ bits (20,24,25,26)
	var st bytes.Buffer
	wU16 := func(v uint16) { _ = binary.Write(&st, binary.LittleEndian, v) }
	wU32 := func(v uint32) { _ = binary.Write(&st, binary.LittleEndian, v) }
	wU32(6)
	wU16(0)
	wU32(0x000E0000) // all 3 wrapFlag bits -> MUST consume ONLY 2 bytes!
	wU16(0x0001)
	wU32(6)
	wU32(0x07130001) // flags(0x1) + fontRef(16) + size(17) + pp10ext(20) + newEA(24) + cs(25) + pp11ext(26)
	wU16(1)          // bold
	wU16(0)          // fontRef=0
	wU16(30)         // size=30pt
	wU32(0)          // pp10ext
	wU16(0)          // newEAFontRef
	wU16(0)          // csFontRef
	wU32(0)          // pp11ext

	var olPay []byte
	olPay = append(olPay, pptRec(0, pptRecTextBytesAtom, []byte("Hello"))...)
	olPay = append(olPay, pptRec(0, pptRecStyleTextPropAtom, st.Bytes())...)
	// ClientTextbox using OutlineTextRefAtom(0) -> resolves from outlineBlocks[0]!
	var refPay [4]byte
	var ctPay []byte
	ctPay = append(ctPay, pptRec(0, pptRecOutlineTextRefAtom, refPay[:])...)

	tb, _ := parsePPTClientTextbox(ctPay, []string{"Calibri"}, scheme, nil, []pptOutlineBlock{{
		textType:  0,
		fullText:  "Hello",
		styleData: st.Bytes(),
	}})
	if tb == nil || len(tb.Paragraphs) == 0 || !tb.Paragraphs[0].Runs[0].Bold || tb.Paragraphs[0].Runs[0].FontSizePt != 30 {
		t.Fatalf("failed OutlineTextRefAtom / PPT2002 CF decode: %+v", tb)
	}

	// 2. Verify TxMasterStyleAtom level-0 parser replaces dead stub
	var tms bytes.Buffer
	_ = binary.Write(&tms, binary.LittleEndian, uint16(1))
	_ = binary.Write(&tms, binary.LittleEndian, uint32(0))          // pfMasks
	_ = binary.Write(&tms, binary.LittleEndian, uint32(0x00020001)) // cfMasks: flags + size
	_ = binary.Write(&tms, binary.LittleEndian, uint16(1))          // bold
	_ = binary.Write(&tms, binary.LittleEndian, uint16(44))         // 44pt
	tm := parseTxMasterStyleAtom(tms.Bytes(), []string{"Arial"}, scheme)
	if tm == nil || tm.FontSizePt == nil || *tm.FontSizePt != 44 {
		t.Fatalf("expected parseTxMasterStyleAtom size 44, got %+v", tm)
	}

	// 3. Verify Complex FOPT doesn't clobber pib scalar or trigger invalid blip index
	var opt bytes.Buffer
	_ = binary.Write(&opt, binary.LittleEndian, uint16(0x8000|0x0104)) // complex flag set on pib!
	_ = binary.Write(&opt, binary.LittleEndian, uint32(128))           // complex length=128, NOT blip ID!
	props := parseODrawOptProps(opt.Bytes(), 1)
	if _, bad := props[0x0104]; bad {
		t.Fatalf("complex FOPT leaked length as scalar property")
	}

	// 4. Verify PlaceholderEnum exact mapping (26=Picture, 13=Title, 20=Graph)
	makePhSp := func(ph uint8) []byte {
		var sp [8]byte
		var cd = []byte{0, 0, 0, 0, ph, 0}
		var anc [16]byte
		binary.LittleEndian.PutUint32(anc[8:12], 800)
		binary.LittleEndian.PutUint32(anc[12:16], 400)
		var b []byte
		b = append(b, pptRec(1<<4, odrawRecSp, sp[:])...)
		b = append(b, pptRec(0, odrawRecClientAnchor, anc[:])...)
		b = append(b, pptRec(0x0F, odrawRecClientData, pptRec(0, pptRecOEPlaceholderAtom, cd))...)
		return b
	}
	_, elChart, okC := parseODrawSp(makePhSp(20), nil, nil, scheme, nil, nil, false, 0, 0, 0, 0, 0, 0, 0, 0)
	_, elPic, okP := parseODrawSp(makePhSp(26), nil, nil, scheme, nil, nil, false, 0, 0, 0, 0, 0, 0, 0, 0)
	if !okC || elChart.PlaceholderType != "chart" || !okP || elPic.PlaceholderType != "pic" {
		t.Fatalf("unexpected PlaceholderEnum mapping: chart=%+v pic=%+v", elChart.PlaceholderType, elPic.PlaceholderType)
	}
}
