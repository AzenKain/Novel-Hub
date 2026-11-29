package worddoc

import (
	"encoding/binary"
	"strings"
	"testing"
)

func TestSprmToggleAndOpcodes(t *testing.T) {
	var c CharProps
	c.Bold = TriTrue
	// Invert (0x81) turns true -> false; keep (0x80) preserves false; on (0x01) -> true
	c.Bold = c.Bold.Toggle(0x81)
	if c.Bold != TriFalse {
		t.Fatalf("toggle 0x81 from TriTrue = %v, want TriFalse", c.Bold)
	}
	c.Bold = c.Bold.Toggle(0x80)
	if c.Bold != TriFalse {
		t.Fatalf("toggle 0x80 = %v, want TriFalse", c.Bold)
	}
	c.Bold = c.Bold.Toggle(0x01)
	if c.Bold != TriTrue {
		t.Fatalf("toggle 0x01 = %v, want TriTrue", c.Bold)
	}

	// Build a CHPX grpprl: bold on, italic off, strike on, 14pt (28 half-pt), red RGB (FF0000)
	var chpx []byte
	chpx = appendU16(chpx, sprmCFBold)
	chpx = append(chpx, 0x01)
	chpx = appendU16(chpx, sprmCFItalic)
	chpx = append(chpx, 0x00)
	chpx = appendU16(chpx, sprmCFStrike)
	chpx = append(chpx, 0x01)
	chpx = appendU16(chpx, sprmCHps)
	chpx = appendU16(chpx, 28)
	chpx = appendU16(chpx, sprmCCv)
	chpx = append(chpx, 0xFF, 0x00, 0x00, 0x00)

	var out CharProps
	applyCharSprms(chpx, &out, nil, nil, nil, nil)
	if out.Bold != TriTrue || out.Italic != TriFalse || out.Strike != TriTrue {
		t.Fatalf("unexpected char toggle results: %+v", out)
	}
	if out.FontSizePt == nil || *out.FontSizePt != 14.0 {
		t.Fatalf("FontSizePt = %v, want 14.0", out.FontSizePt)
	}
	if out.ColorHex != "FF0000" {
		t.Fatalf("ColorHex = %q, want FF0000", out.ColorHex)
	}

	// Build a PAPX grpprl: justify (0x2461=3), outlineLvl 1 (0x2640=1), left indent 36pt (720 twips)
	var papx []byte
	papx = appendU16(papx, sprmPJc)
	papx = append(papx, 3)
	papx = appendU16(papx, sprmPOutLvl)
	papx = append(papx, 1)
	papx = appendU16(papx, sprmPDxaLeft)
	papx = appendU16(papx, 720)

	var pout ParaProps
	applyParaSprms(papx, &pout)
	if pout.Align != AlignJustify {
		t.Fatalf("Align = %v, want AlignJustify", pout.Align)
	}
	if pout.OutlineLevel == nil || *pout.OutlineLevel != 1 {
		t.Fatalf("OutlineLevel = %v, want 1", pout.OutlineLevel)
	}
	if pout.IndentLeftPt == nil || *pout.IndentLeftPt != 36.0 {
		t.Fatalf("IndentLeftPt = %v, want 36.0", pout.IndentLeftPt)
	}
}

func TestDocBinaryFibFKPAndFieldResolution(t *testing.T) {
	// Synthesize minimal WordDocument + 1Table streams with:
	// - CP 0..10: "Heading 1\r" (offset 0x200 compressed CP1252, style istd=1)
	// - CP 10..27: "Justified body.\r" (offset 0x20A compressed CP1252, align=justify)
	word := make([]byte, 0x1000)
	binary.LittleEndian.PutUint16(word[0:2], fibIdentWord97)
	binary.LittleEndian.PutUint16(word[2:4], 0x00C1) // nFib Word 97+
	binary.LittleEndian.PutUint16(word[fibOffFlags:fibOffFlags+2], fibFlagTable1)
	binary.LittleEndian.PutUint16(word[fibOffCSW:fibOffCSW+2], 14)
	binary.LittleEndian.PutUint16(word[fibOffCSLW:fibOffCSLW+2], 22)
	// ccpText at lw(3) = fibOffRgLW + 3*4
	text := "Heading 1\rJustified body.\r"
	binary.LittleEndian.PutUint32(word[fibOffRgLW+12:fibOffRgLW+16], uint32(len(text)))

	pairsOff := fibOffRgLW + 22*4
	binary.LittleEndian.PutUint16(word[pairsOff:pairsOff+2], 93) // cbRgFcLcb
	pairsStart := pairsOff + 2

	copy(word[0x200:], []byte(text))

	// Build 1Table containing: CLX (pair 33), STSH (pair 1), PlcBtePapx (pair 13)
	var table []byte
	putPair := func(idx int, fc uint32, lcb uint32) {
		p := pairsStart + idx*8
		binary.LittleEndian.PutUint32(table[0:], binary.LittleEndian.Uint32(table[0:])) // no-op to keep compiler happy
		_ = p
		binary.LittleEndian.PutUint32(word[p:p+4], fc)
		binary.LittleEndian.PutUint32(word[p+4:p+8], lcb)
	}

	// 1) STSH: 2 styles (0=Normal, 1=heading 1 with bold)
	stshOff := len(table)
	var stsh []byte
	stsh = appendU16(stsh, 4) // cbStshi
	stsh = appendU16(stsh, 2) // cstd
	stsh = appendU16(stsh, 10)
	// STD 0: empty placeholder
	stsh = appendU16(stsh, 0)
	// STD 1: sti=1 (heading 1), stk=1, istdBase=0, cupx=0
	var std1 []byte
	std1 = appendU16(std1, 1)           // sti=1
	std1 = appendU16(std1, 1|(0<<4))    // stk=1
	std1 = appendU16(std1, 0|(1<<4))    // cupx=0
	std1 = appendU16(std1, 0)           // bchUpe
	std1 = appendU16(std1, 0)           // grfstd
	std1 = appendU16(std1, 2)           // cch=2
	std1 = appendU16(std1, 'H')
	std1 = appendU16(std1, '1')
	std1 = appendU16(std1, 0) // NUL
	stsh = appendU16(stsh, uint16(len(std1)))
	stsh = append(stsh, std1...)
	table = append(table, stsh...)
	putPair(fibPairSTSHF, uint32(stshOff), uint32(len(stsh)))

	// 2) CLX: single compressed piece covering len(text) at byteOffset 0x200 (fcRaw = (0x200*2) | 0x40000000)
	clxOff := len(table)
	var plc []byte
	plc = appendU32(plc, 0)
	plc = appendU32(plc, uint32(len(text)))
	plc = appendU16(plc, 0)
	plc = appendU32(plc, uint32(0x200*2)|0x40000000)
	plc = appendU16(plc, 0)
	var clx []byte
	clx = append(clx, 0x02)
	clx = appendU32(clx, uint32(len(plc)))
	clx = append(clx, plc...)
	table = append(table, clx...)
	putPair(fibPairClx, uint32(clxOff), uint32(len(clx)))

	// 3) PAPX FKP page at pn=2 (offset 1024 in WordDocument!)
	fkp := word[1024:1536]
	fkp[511] = 2
	// rgfc[0..2]: [0x200, 0x20A, 0x200+len(text)]
	binary.LittleEndian.PutUint32(fkp[0:4], 0x200)
	binary.LittleEndian.PutUint32(fkp[4:8], 0x200+10)
	binary.LittleEndian.PutUint32(fkp[8:12], uint32(0x200+len(text)))
	// bx[0]: bOffset=0x40 (byte 0x80)
	fkp[12] = 0x40
	// bx[1]: bOffset=0x50 (byte 0xA0)
	fkp[12+13] = 0x50
	// grpprl 0 at 0x80: cw=2 (3 bytes data: istd=1, 0)
	fkp[0x80] = 2
	binary.LittleEndian.PutUint16(fkp[0x81:0x83], 1)
	// grpprl 1 at 0xA0: cw=3 (istd=0, sprmPJc=3)
	fkp[0xA0] = 3
	binary.LittleEndian.PutUint16(fkp[0xA1:0xA3], 0)
	binary.LittleEndian.PutUint16(fkp[0xA3:0xA5], sprmPJc)
	fkp[0xA5] = 3

	bteOff := len(table)
	var bte []byte
	bte = appendU32(bte, 0x200)
	bte = appendU32(bte, uint32(0x200+len(text)))
	bte = appendU32(bte, 2) // pn = 2
	table = append(table, bte...)
	putPair(fibPairPlcfBtePap, uint32(bteOff), uint32(len(bte)))

	doc, err := ParseDOCStreams(&docOLEStreams{word: word, table1: table})
	if err != nil {
		t.Fatalf("ParseDOCStreams: %v", err)
	}
	html := doc.RenderHTML(RenderOptions{})
	if !strings.Contains(html, "<h1>Heading 1</h1>") {
		t.Fatalf("expected <h1>Heading 1</h1> from STSH istd=1, got %s", html)
	}
	if !strings.Contains(html, `<p align="justify">Justified body.</p>`) {
		t.Fatalf("expected justified paragraph from sprmPJc=3, got %s", html)
	}
}

func TestDocBinarySttbfFfnPChgTabsPrmAndNotes(t *testing.T) {
	// 1) SttbfFfn Word 97+ non-0xFFFF format (cData=1, cbExtra=0)
	var ff []byte
	ff = appendU16(ff, 1) // cData=1
	ff = appendU16(ff, 0) // cbExtra=0
	nameU16 := []uint16{'D', 'e', 'j', 'a', 'V', 'u', ' ', 'S', 'a', 'n', 's', 0}
	cbFfn := 40 + len(nameU16)*2
	ff = append(ff, byte(cbFfn-1))
	ff = append(ff, make([]byte, 39)...)
	for _, u := range nameU16 {
		ff = appendU16(ff, u)
	}
	fonts := parseSttbfFfn(ff, 0, uint32(len(ff)))
	if len(fonts) != 1 || fonts[0] != "DejaVu Sans" {
		t.Fatalf("parseSttbfFfn = %#v, want [\"DejaVu Sans\"]", fonts)
	}

	// 2) sprmPChgTabs (1-byte cb + 255 extended) followed by sprmPJc=3 (justify)
	var papx []byte
	papx = appendU16(papx, sprmPChgTabs)
	papx = append(papx, 255, 1, 0, 0, 0, 0, 1, 0, 0, 0) // del=1 (4B), add=1 (3B)
	papx = appendU16(papx, sprmPJc)
	papx = append(papx, 3)
	var pout ParaProps
	applyParaSprms(papx, &pout)
	if pout.Align != AlignJustify {
		t.Fatalf("Align after sprmPChgTabs(255) = %v, want AlignJustify", pout.Align)
	}

	// 3) Prm0 encoded sprmPJc=1 (center)
	prm0 := uint16(0x05<<1) | uint16(1<<8)
	grp := docPieceGrpprl(nil, prm0)
	var p2 ParaProps
	applyParaSprms(grp, &p2)
	if p2.Align != AlignCenter {
		t.Fatalf("Prm0 align = %v, want AlignCenter", p2.Align)
	}
}

func appendU16(b []byte, v uint16) []byte {
	var buf [2]byte
	binary.LittleEndian.PutUint16(buf[:], v)
	return append(b, buf[:]...)
}

func appendU32(b []byte, v uint32) []byte {
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], v)
	return append(b, buf[:]...)
}
