package griddoc

import (
	"bytes"
	"crypto/md5"
	"crypto/rc4"
	"crypto/sha1"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/richardlehane/mscfb"
)

// BIFF8 record opcodes (MS-XLS)
const (
	biffEOF              = 0x000A
	biffExternSheet      = 0x0017
	biffName             = 0x0018
	biffNote             = 0x001C
	biffDateMode         = 0x0022
	biffExternName       = 0x0023
	biffFilePass         = 0x002F
	biffFont             = 0x0031
	biffContinue         = 0x003C
	biffPane             = 0x0041
	biffCodePage         = 0x0042
	biffDefColWidth      = 0x0055
	biffObj              = 0x005D
	biffColInfo          = 0x007D
	biffBoundSheet       = 0x0085
	biffPalette          = 0x0092
	biffAutoFilterInfo   = 0x009D
	biffAutoFilter       = 0x009E
	biffMulRK            = 0x00BD
	biffMulBlank         = 0x00BE
	biffRString          = 0x00D6
	biffXF               = 0x00E0
	biffMergedCells      = 0x00E5
	biffSST              = 0x00FC
	biffLabelSST         = 0x00FD
	biffSupBook          = 0x01AE
	biffCondFmt          = 0x01B0
	biffCF               = 0x01B1
	biffTxO              = 0x01B6
	biffBlank            = 0x0201
	biffNumber           = 0x0203
	biffLabel            = 0x0204
	biffBoolErr          = 0x0205
	biffFormula          = 0x0006
	biffFormulaAlt       = 0x0406
	biffString           = 0x0207
	biffRow              = 0x0208
	biffArray            = 0x0221
	biffDefaultRowHeight = 0x0225
	biffTableOp          = 0x0236
	biffWindow2          = 0x023E
	biffRK               = 0x027E
	biffStyle            = 0x0293
	biffFormat           = 0x041E
	biffShrFmla          = 0x04BC
	biffBOF              = 0x0809
)

type biffRecord struct {
	id   uint16
	data []byte
}

func readBIFFStream(data []byte) (map[string][]byte, error) {
	reader, err := mscfb.New(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	streams := make(map[string][]byte)
	var totalBytes int64
	for entry, err := reader.Next(); err == nil; entry, err = reader.Next() {
		if entry == nil || entry.FileInfo().IsDir() {
			continue
		}
		rem := int64(MaxTotalDecompressedBytes) - totalBytes
		if rem <= 0 {
			break
		}
		limit := int64(MaxPartBytes)
		if rem < limit {
			limit = rem
		}
		raw, rerr := io.ReadAll(io.LimitReader(reader, limit))
		if rerr != nil {
			continue
		}
		totalBytes += int64(len(raw))
		streams[entry.Name] = raw
	}
	return streams, nil
}

func parseXLSBytes(data []byte) (*Workbook, error) {
	streams, err := readBIFFStream(data)
	if err != nil {
		return nil, fmt.Errorf("open xls ole2: %w", err)
	}
	if _, enc := streams["EncryptedPackage"]; enc {
		return nil, fmt.Errorf("workbook is password-protected (EncryptedPackage)")
	}

	var wbStream []byte
	for _, name := range []string{"Workbook", "WORKBOOK", "workbook"} {
		if s, ok := streams[name]; ok {
			wbStream = s
			break
		}
	}
	if wbStream == nil {
		if _, isBiff5 := streams["Book"]; isBiff5 {
			return nil, fmt.Errorf("Excel 5.0/95 BIFF5 workbooks are not supported")
		}
		return nil, fmt.Errorf("Workbook stream not found in OLE2 file")
	}

	wb := &Workbook{
		Format: "xls",
		Assets: make(map[string][]byte),
	}

	for name, st := range streams {
		if strings.Contains(name, "SummaryInformation") && !strings.Contains(name, "DocumentSummary") {
			extractOLESummary(st, wb)
		}
	}

	// Scan Workbook Globals up to the first biffEOF (plus SST CONTINUEs).
	palette := make([]uint32, len(ExcelIndexedPalette))
	copy(palette, ExcelIndexedPalette[:])

	formats := make(map[int]string)
	type rawXlsFont struct {
		name      string
		size      float64
		bold      bool
		italic    bool
		underline bool
		strike    bool
		colorIdx  int
	}
	var fonts []rawXlsFont

	type rawXlsXF struct {
		fontIdx   int
		numFmtIdx int
		pattern   uint32
		fgIdx     int
		bgIdx     int
		hAlign    string
		vAlign    string
		wrap      bool
		indent    int
		rotation  int
		topSt     uint32
		topCol    int
		rightSt   uint32
		rightCol  int
		bottomSt  uint32
		bottomCol int
		leftSt    uint32
		leftCol   int
	}
	var xfs []rawXlsXF

	type boundSheetMeta struct {
		offset     int
		visibility string
		sheetType  byte
		name       string
	}
	type pendingXlsName struct {
		name   string
		scope  *int
		hidden bool
		rgce   []byte
	}
	var pendingNames []pendingXlsName
	var links biffFormulaLinks
	var sheetMetas []boundSheetMeta
	var sst []string
	triedVelvet := false

rescanGlobals:
	copy(palette, ExcelIndexedPalette[:])
	formats = make(map[int]string)
	fonts = fonts[:0]
	xfs = xfs[:0]
	sheetMetas = sheetMetas[:0]
	sst = nil
	links = biffFormulaLinks{}
	pendingNames = pendingNames[:0]

	pos := 0
	for pos+4 <= len(wbStream) {
		rawID, rawData, rawNext := nextBIFFRecord(wbStream, pos)
		var recID uint16
		var recData []byte
		var nextPos int
		if rawID == biffSST {
			recID, recData, nextPos = rawID, rawData, rawNext
		} else {
			recID, recData, nextPos = nextBIFFRecordMerged(wbStream, pos)
		}
		pos = nextPos
		if recID == biffEOF {
			break
		}
		switch recID {
		case biffFilePass:
			if !triedVelvet {
				triedVelvet = true
				if decStream, decErr := decryptBIFF8Stream(wbStream, "VelvetSweatshop"); decErr == nil {
					wbStream = decStream
					goto rescanGlobals
				}
			}
			return nil, fmt.Errorf("this .xls workbook is password-protected (encrypted)")
		case biffDateMode:
			if len(recData) >= 2 {
				wb.Date1904 = binary.LittleEndian.Uint16(recData[0:2]) == 1
			}
		case biffPalette:
			if len(recData) >= 2 {
				cnt := int(binary.LittleEndian.Uint16(recData[0:2]))
				for k := 0; k < cnt && 2+(k+1)*4 <= len(recData) && k+8 < len(palette); k++ {
					off := 2 + k*4
					r := uint32(recData[off])
					g := uint32(recData[off+1])
					b := uint32(recData[off+2])
					palette[k+8] = (r << 16) | (g << 8) | b
				}
			}
		case biffFormat:
			if len(recData) >= 5 {
				id := int(binary.LittleEndian.Uint16(recData[0:2]))
				code, _ := readBIFF8String16(recData, 2)
				formats[id] = code
			}
		case biffFont:
			if len(recData) >= 15 {
				ht := float64(binary.LittleEndian.Uint16(recData[0:2])) / 20.0
				grbit := binary.LittleEndian.Uint16(recData[2:4])
				colorIdx := int(binary.LittleEndian.Uint16(recData[4:6]))
				boldness := binary.LittleEndian.Uint16(recData[6:8])
				ul := recData[10]
				name, _ := readBIFF8String8(recData, 14)
				fonts = append(fonts, rawXlsFont{
					name:      name,
					size:      ht,
					bold:      boldness >= 600 || (grbit&0x01) != 0,
					italic:    (grbit & 0x02) != 0,
					underline: ul != 0,
					strike:    (grbit & 0x08) != 0,
					colorIdx:  colorIdx,
				})
			}
		case biffXF:
			if len(recData) >= 20 {
				fontIdx := int(binary.LittleEndian.Uint16(recData[0:2]))
				numFmtIdx := int(binary.LittleEndian.Uint16(recData[2:4]))
				alignByte := recData[6]
				hCode := alignByte & 0x07
				wrap := (alignByte & 0x08) != 0
				vCode := (alignByte >> 4) & 0x07
				rawRot := recData[7]
				var rotation int
				if rawRot <= 90 {
					rotation = int(rawRot)
				} else if rawRot <= 180 {
					rotation = -(int(rawRot) - 90)
				} else if rawRot == 255 {
					rotation = 255
				}
				indent := int(recData[8] & 0x0F)
				borderStyleRaw := binary.LittleEndian.Uint32(recData[10:14])
				borderColRaw := binary.LittleEndian.Uint32(recData[14:18])
				fillRaw := binary.LittleEndian.Uint16(recData[18:20])

				var hAlign, vAlign string
				switch hCode {
				case 1:
					hAlign = "left"
				case 2, 6:
					hAlign = "center"
				case 3:
					hAlign = "right"
				case 5:
					hAlign = "justify"
				}
				switch vCode {
				case 0:
					vAlign = "top"
				case 1:
					vAlign = "middle"
				case 2:
					vAlign = "bottom"
				}

				pattern := (borderColRaw >> 26) & 0x3F
				fgIdx := int(fillRaw & 0x7F)
				bgIdx := int((fillRaw >> 7) & 0x7F)

				xfs = append(xfs, rawXlsXF{
					fontIdx:   fontIdx,
					numFmtIdx: numFmtIdx,
					pattern:   pattern,
					fgIdx:     fgIdx,
					bgIdx:     bgIdx,
					hAlign:    hAlign,
					vAlign:    vAlign,
					wrap:      wrap,
					indent:    indent,
					rotation:  rotation,
					leftSt:    borderStyleRaw & 0x0F,
					rightSt:   (borderStyleRaw >> 4) & 0x0F,
					topSt:     (borderStyleRaw >> 8) & 0x0F,
					bottomSt:  (borderStyleRaw >> 12) & 0x0F,
					leftCol:   int((borderStyleRaw >> 16) & 0x7F),
					rightCol:  int((borderStyleRaw >> 23) & 0x7F),
					topCol:    int(borderColRaw & 0x7F),
					bottomCol: int((borderColRaw >> 7) & 0x7F),
				})
			}
		case biffSupBook:
			if len(recData) >= 4 {
				cch := binary.LittleEndian.Uint16(recData[2:4])
				links.books = append(links.books, biffSupBookInfo{
					internal: cch == 0x0401,
					addin:    cch == 0x3A01,
				})
			}
		case biffExternName:
			if len(recData) >= 8 && len(links.books) > 0 {
				name, _ := readBIFF8String8(recData, 6)
				last := len(links.books) - 1
				if len(links.books[last].names) < MaxZipEntries {
					links.books[last].names = append(links.books[last].names, name)
				}
			}
		case biffExternSheet:
			if len(recData) >= 2 {
				cnt := int(binary.LittleEndian.Uint16(recData[0:2]))
				for k := 0; k < cnt && 2+(k+1)*6 <= len(recData); k++ {
					off := 2 + k*6
					links.xti = append(links.xti, biffXTI{
						book:  binary.LittleEndian.Uint16(recData[off : off+2]),
						first: int16(binary.LittleEndian.Uint16(recData[off+2 : off+4])),
						last:  int16(binary.LittleEndian.Uint16(recData[off+4 : off+6])),
					})
				}
			}
		case biffName:
			if len(recData) >= 16 && len(links.names) < MaxZipEntries {
				flags := binary.LittleEndian.Uint16(recData[0:2])
				cch := int(recData[3])
				cce := int(binary.LittleEndian.Uint16(recData[4:6]))
				itab := int(binary.LittleEndian.Uint16(recData[8:10]))
				strFlags := recData[14]
				name, rgceOff := decodeBIFF8StringBody(recData, 15, cch, strFlags)
				if (flags & 0x0020) != 0 {
					name = "_xlnm." + name
				}
				links.names = append(links.names, name)
				if cce > 0 && rgceOff+cce <= len(recData) && name != "" {
					var sc *int
					if itab > 0 {
						s := itab - 1
						sc = &s
					}
					pendingNames = append(pendingNames, pendingXlsName{
						name:   name,
						scope:  sc,
						hidden: (flags & 0x0001) != 0,
						rgce:   append([]byte(nil), recData[rgceOff:rgceOff+cce]...),
					})
				}
			}
		case biffBoundSheet:
			if len(recData) >= 8 && len(sheetMetas) < MaxSheets {
				shPos := int(binary.LittleEndian.Uint32(recData[0:4]))
				grbit := binary.LittleEndian.Uint16(recData[4:6])
				visCode := grbit & 0x03
				vis := "visible"
				if visCode == 1 {
					vis = "hidden"
				} else if visCode == 2 {
					vis = "veryHidden"
				}
				sheetType := byte((grbit >> 8) & 0xFF)
				name, _ := readBIFF8String8(recData, 6)
				sheetMetas = append(sheetMetas, boundSheetMeta{
					offset:     shPos,
					visibility: vis,
					sheetType:  sheetType,
					name:       name,
				})
			}
		case biffSST:
			sstChunks := [][]byte{recData}
			for pos+4 <= len(wbStream) {
				peekID := binary.LittleEndian.Uint16(wbStream[pos : pos+2])
				if peekID != biffContinue {
					break
				}
				_, cData, nPos := nextBIFFRecord(wbStream, pos)
				pos = nPos
				sstChunks = append(sstChunks, cData)
			}
			sst = parseBIFF8SST(sstChunks)
		}
	}

	// Post-pass palette & XF resolution so custom PALETTE records (appearing after FONT/XF) apply cleanly.
	resolvePaletteColor := func(idx int, zeroIsAuto bool) string {
		// Standard indexed colors are 0..63; 0x40 (64), 0x41 (65), 0x7FFF are automatic/system colors.
		// Unset border/fill icv == 0 is treated as automatic, while palette[8] preserves explicit black.
		if idx < 0 || idx == 0x40 || idx == 0x41 || idx == 0x7FFF || idx >= len(palette) {
			return ""
		}
		if zeroIsAuto && idx == 0 {
			return ""
		}
		return formatRGB(palette[idx])
	}
	bSide := func(st uint32, cIdx int) *BorderSide {
		if st == 0 {
			return nil
		}
		return &BorderSide{Style: biffBorderStyle(st), Color: resolvePaletteColor(cIdx, true)}
	}

	for _, xf := range xfs {
		code := formats[xf.numFmtIdx]
		if code == "" {
			code = BuiltinNumFmt(xf.numFmtIdx)
		}
		fillColor := ""
		if xf.pattern == 1 {
			fillColor = resolvePaletteColor(xf.fgIdx, true)
		} else if xf.pattern >= 2 {
			fillColor = resolvePaletteColor(xf.bgIdx, true)
			if fillColor == "" {
				fillColor = resolvePaletteColor(xf.fgIdx, true)
			}
		}
		st := Style{
			NumFmt:       code,
			FontSize:     11,
			FillColor:    fillColor,
			HAlign:       xf.hAlign,
			VAlign:       xf.vAlign,
			WrapText:     xf.wrap,
			Indent:       xf.indent,
			Rotation:     xf.rotation,
			BorderTop:    bSide(xf.topSt, xf.topCol),
			BorderRight:  bSide(xf.rightSt, xf.rightCol),
			BorderBottom: bSide(xf.bottomSt, xf.bottomCol),
			BorderLeft:   bSide(xf.leftSt, xf.leftCol),
		}
		// BIFF8 font index 4 is reserved/non-existent; fall back to 0.
		fIdx := xf.fontIdx
		if fIdx == 4 {
			fIdx = 0
		} else if fIdx > 4 {
			fIdx--
		}
		if fIdx >= 0 && fIdx < len(fonts) {
			f := fonts[fIdx]
			st.FontName = f.name
			if f.size > 0 {
				st.FontSize = f.size
			}
			st.Bold = f.bold
			st.Italic = f.italic
			st.Underline = f.underline
			st.Strike = f.strike
			st.FontColor = resolvePaletteColor(f.colorIdx, false)
		}
		wb.Styles = append(wb.Styles, st)
	}
	ensureDefaultStyle(wb)

	for _, sm := range sheetMetas {
		links.sheets = append(links.sheets, sm.name)
	}
	for _, pn := range pendingNames {
		if fml := decompileBIFFFormula(pn.rgce, nil, 0, 0, false, &links, false); fml != "" {
			wb.DefinedNames = append(wb.DefinedNames, DefinedName{
				Name:    pn.name,
				Formula: fml,
				Scope:   pn.scope,
				Hidden:  pn.hidden,
			})
		}
	}

	// Parse each worksheet substream directly from wbStream[sm.offset:] without O(N^2) full-stream splitting.
	cellBudget := MaxExpandedCells
	for idx, sm := range sheetMetas {
		if sm.sheetType != 0x00 {
			continue
		}
		if sm.offset < 0 || sm.offset >= len(wbStream) {
			continue
		}
		sh, parsedCells := parseBIFF8SheetStreamWithPalette(wbStream[sm.offset:], sm.name, sm.visibility, wb, sst, palette, &links, cellBudget)
		cellBudget -= parsedCells
		if cellBudget < 0 {
			cellBudget = 0
		}
		for _, dn := range wb.DefinedNames {
			if strings.EqualFold(dn.Name, "_xlnm._FilterDatabase") && dn.Scope != nil && *dn.Scope == len(wb.Sheets) {
				if sh.AutoFilter == "" {
					sh.AutoFilter = strings.TrimPrefix(dn.Formula, "=")
				}
			}
		}
		if sh.Name == "" {
			sh.Name = fmt.Sprintf("Sheet%d", idx+1)
		}
		wb.Sheets = append(wb.Sheets, sh)
	}

	if len(wb.Sheets) == 0 {
		return nil, fmt.Errorf("no worksheet found in .xls workbook")
	}
	evaluateUncachedFormulas(wb)
	applyConditionalFormatting(wb)
	return wb, nil
}

func nextBIFFRecordMerged(stream []byte, pos int) (id uint16, data []byte, nextPos int) {
	id, data, nextPos = nextBIFFRecord(stream, pos)
	if id == biffContinue {
		return id, data, nextPos
	}
	var merged []byte
	for nextPos+4 <= len(stream) && binary.LittleEndian.Uint16(stream[nextPos:nextPos+2]) == biffContinue {
		_, cData, cNext := nextBIFFRecord(stream, nextPos)
		if merged == nil {
			merged = make([]byte, len(data), len(data)+len(cData))
			copy(merged, data)
		}
		if len(merged)+len(cData) <= 4*1024*1024 {
			merged = append(merged, cData...)
		}
		nextPos = cNext
	}
	if merged != nil {
		return id, merged, nextPos
	}
	return id, data, nextPos
}

func decryptBIFF8Stream(stream []byte, password string) ([]byte, error) {
	out := make([]byte, len(stream))
	copy(out, stream)

	var filepass []byte
	pos := 0
	for pos+4 <= len(out) {
		id, rec, next := nextBIFFRecord(out, pos)
		pos = next
		if id == biffEOF {
			break
		}
		if id == biffFilePass {
			filepass = rec
			break
		}
	}
	if len(filepass) < 6 {
		return nil, fmt.Errorf("missing FilePass record")
	}
	encType := binary.LittleEndian.Uint16(filepass[0:2])
	if encType != 1 {
		return nil, fmt.Errorf("unsupported encryption type %d", encType)
	}
	vMajor := binary.LittleEndian.Uint16(filepass[2:4])
	vMinor := binary.LittleEndian.Uint16(filepass[4:6])

	pwUTF16 := utf16.Encode([]rune(password))
	pwBytes := make([]byte, len(pwUTF16)*2)
	for i, u := range pwUTF16 {
		binary.LittleEndian.PutUint16(pwBytes[i*2:], u)
	}

	var isCryptoAPI bool
	var h0 [20]byte
	var keyBits uint32
	var rc4Base [5]byte

	switch {
	case vMajor == 1 && vMinor == 1:
		if len(filepass) < 54 {
			return nil, fmt.Errorf("truncated RC4 1.1 FilePass")
		}
		salt := filepass[6:22]
		verifier := append([]byte(nil), filepass[22:38]...)
		verifierHash := append([]byte(nil), filepass[38:54]...)
		h0md5 := md5.Sum(pwBytes)
		m := md5.New()
		for i := 0; i < 16; i++ {
			m.Write(h0md5[:5])
			m.Write(salt)
		}
		copy(rc4Base[:], m.Sum(nil)[:5])
		blk0 := md5.Sum(append(append([]byte(nil), rc4Base[:]...), 0, 0, 0, 0))
		c, _ := rc4.NewCipher(blk0[:])
		c.XORKeyStream(verifier, verifier)
		c.XORKeyStream(verifierHash, verifierHash)
		vCheck := md5.Sum(verifier)
		if !bytes.Equal(vCheck[:], verifierHash) {
			return nil, fmt.Errorf("wrong password")
		}
	case (vMajor >= 2 && vMajor <= 4) && vMinor == 2:
		isCryptoAPI = true
		if len(filepass) < 14 {
			return nil, fmt.Errorf("truncated CryptoAPI FilePass")
		}
		flags := binary.LittleEndian.Uint32(filepass[6:10])
		if (flags&0x10) != 0 || (flags&0x20) != 0 {
			return nil, fmt.Errorf("unsupported CryptoAPI cipher flags")
		}
		hdrSize := int(binary.LittleEndian.Uint32(filepass[10:14]))
		hdrEnd := 14 + hdrSize
		if hdrSize < 32 || hdrEnd+40 > len(filepass) {
			return nil, fmt.Errorf("truncated CryptoAPI header")
		}
		hdr := filepass[14:hdrEnd]
		alg := binary.LittleEndian.Uint32(hdr[8:12])
		algHash := binary.LittleEndian.Uint32(hdr[12:16])
		keyBits = binary.LittleEndian.Uint32(hdr[16:20])
		if keyBits == 0 {
			keyBits = 40
		}
		if (alg != 0 && alg != 0x6801) || (algHash != 0 && algHash != 0x8004) || keyBits < 40 || keyBits > 128 || keyBits%8 != 0 {
			return nil, fmt.Errorf("unsupported CryptoAPI params")
		}
		vOff := hdrEnd
		if binary.LittleEndian.Uint32(filepass[vOff:vOff+4]) != 16 || binary.LittleEndian.Uint32(filepass[vOff+36:vOff+40]) != 20 || vOff+60 > len(filepass) {
			return nil, fmt.Errorf("invalid CryptoAPI verifier")
		}
		salt := filepass[vOff+4 : vOff+20]
		verifier := append([]byte(nil), filepass[vOff+20:vOff+36]...)
		verifierHash := append([]byte(nil), filepass[vOff+40:vOff+60]...)
		s := sha1.New()
		s.Write(salt)
		s.Write(pwBytes)
		copy(h0[:], s.Sum(nil))
		var key [16]byte
		blk0 := sha1.Sum(append(append([]byte(nil), h0[:]...), 0, 0, 0, 0))
		keyLen := int(keyBits / 8)
		copy(key[:keyLen], blk0[:keyLen])
		useKey := key[:keyLen]
		if keyBits == 40 {
			useKey = key[:]
		}
		c, _ := rc4.NewCipher(useKey)
		c.XORKeyStream(verifier, verifier)
		c.XORKeyStream(verifierHash, verifierHash)
		vCheck := sha1.Sum(verifier)
		if !bytes.Equal(vCheck[:], verifierHash) {
			return nil, fmt.Errorf("wrong password")
		}
	default:
		return nil, fmt.Errorf("unsupported FilePass version %d.%d", vMajor, vMinor)
	}

	makeCipher := func(blk uint32) *rc4.Cipher {
		var le [4]byte
		binary.LittleEndian.PutUint32(le[:], blk)
		if !isCryptoAPI {
			h := md5.Sum(append(append([]byte(nil), rc4Base[:]...), le[:]...))
			c, _ := rc4.NewCipher(h[:])
			return c
		}
		s := sha1.New()
		s.Write(h0[:])
		s.Write(le[:])
		h := s.Sum(nil)
		var key [16]byte
		keyLen := int(keyBits / 8)
		copy(key[:keyLen], h[:keyLen])
		useKey := key[:keyLen]
		if keyBits == 40 {
			useKey = key[:]
		}
		c, _ := rc4.NewCipher(useKey)
		return c
	}

	curBlk := ^uint32(0)
	var cipher *rc4.Cipher
	streamOffset := 0
	pos = 0
	for pos+4 <= len(out) {
		id := binary.LittleEndian.Uint16(out[pos : pos+2])
		sz := int(binary.LittleEndian.Uint16(out[pos+2 : pos+4]))
		start := pos + 4
		end := start + sz
		if end > len(out) {
			end = len(out)
		}
		clearLen := 0
		switch id {
		case biffBOF, biffFilePass, 0x0194, 0x0195, 0x00E1, 0x0196, 0x0138:
			clearLen = sz
		case biffBoundSheet:
			clearLen = 4
		}
		from := start + clearLen
		if from > end {
			from = end
		}
		// Advance keystream offset across header + unencrypted prefix in 1024-byte blocks.
		skipBytes := from - streamOffset
		if skipBytes > 0 {
			for skipBytes > 0 {
				blk := uint32(streamOffset / 1024)
				if blk != curBlk {
					curBlk = blk
					cipher = makeCipher(blk)
				}
				rem := 1024 - (streamOffset % 1024)
				take := skipBytes
				if take > rem {
					take = rem
				}
				dummy := make([]byte, take)
				cipher.XORKeyStream(dummy, dummy)
				streamOffset += take
				skipBytes -= take
			}
		}
		for from < end {
			blk := uint32(from / 1024)
			if blk != curBlk {
				curBlk = blk
				cipher = makeCipher(blk)
			}
			rem := 1024 - (from % 1024)
			chunk := end - from
			if chunk > rem {
				chunk = rem
			}
			cipher.XORKeyStream(out[from:from+chunk], out[from:from+chunk])
			from += chunk
			streamOffset = from
		}
		pos = start + sz
	}
	return out, nil
}

func nextBIFFRecord(stream []byte, pos int) (id uint16, data []byte, nextPos int) {
	if pos+4 > len(stream) {
		return 0, nil, len(stream)
	}
	id = binary.LittleEndian.Uint16(stream[pos : pos+2])
	sz := int(binary.LittleEndian.Uint16(stream[pos+2 : pos+4]))
	pos += 4
	if pos+sz > len(stream) {
		sz = len(stream) - pos
	}
	return id, stream[pos : pos+sz], pos + sz
}

func parseBIFF8SheetStream(substream []byte, name, vis string, wb *Workbook, sst []string, links *biffFormulaLinks, cellBudget int) (Sheet, int) {
	return parseBIFF8SheetStreamWithPalette(substream, name, vis, wb, sst, ExcelIndexedPalette[:], links, cellBudget)
}

func parseBIFF8SheetStreamWithPalette(substream []byte, name, vis string, wb *Workbook, sst []string, palette []uint32, links *biffFormulaLinks, cellBudget int) (Sheet, int) {
	showGrid := true
	sh := Sheet{
		Name:               name,
		Visibility:         vis,
		DefaultColWidthPx:  DefaultColWidthPx,
		DefaultRowHeightPx: DefaultRowHeightPx,
		RowHeights:         make(map[int]float64),
		HiddenRows:         make(map[int]bool),
		ShowGridLines:      &showGrid,
	}

	rowMap := make(map[int]*Row)
	parsedCount := 0
	var windowFrozen bool
	var pendingPane *FreezePane

	type pendingBiffShared struct {
		row    int
		col    int
		anchor [2]int
	}
	type rawBiffFormula struct {
		rgce    []byte
		rgcb    []byte
		isArray bool
		r0, r1  int
		c0, c1  int
	}
	sharedFmlas := make(map[[2]int]rawBiffFormula)
	var pendingShared []pendingBiffShared
	var lastFormulaPos [2]int
	hasLastFormula := false
	noteObjID := -1
	noteTexts := make(map[int]string)
	type biffPendingNote struct {
		row, col, objID int
		author          string
	}
	var pendingNotes []biffPendingNote
	var curCFSqref string
	var curCFR0, curCFC0 int
	hasCurCF := false

	getRow := func(rIdx int) *Row {
		if r, ok := rowMap[rIdx]; ok {
			return r
		}
		r := &Row{Index: rIdx}
		if h, ok := sh.RowHeights[rIdx]; ok {
			r.HeightPx = h
		}
		if sh.HiddenRows[rIdx] {
			r.Hidden = true
		}
		rowMap[rIdx] = r
		return r
	}

	addCell := func(rIdx, cIdx, xfIdx int, c Cell) {
		if parsedCount >= cellBudget || rIdx < 0 || rIdx >= MaxRows || cIdx < 0 || cIdx >= MaxCols {
			return
		}
		if xfIdx < 0 || xfIdx >= len(wb.Styles) {
			xfIdx = 0
		}
		c.Col = cIdx
		c.StyleIdx = xfIdx
		if (c.Type == CellNumber || c.Type == CellDate) && !isFiniteFloat(c.Num) {
			c.Type = CellError
			c.Num = 0
			c.Raw = "#NUM!"
			c.Display = "#NUM!"
			c.DisplayColor = ""
		}
		numFmt := wb.Styles[xfIdx].NumFmt
		if c.Type == CellNumber || c.Type == CellDate {
			if IsDateFormat(numFmt) {
				c.Type = CellDate
			}
			disp, dCol := FormatCellValue(&c, numFmt, wb.Date1904)
			c.Display = disp
			c.DisplayColor = dCol
		}
		if c.Type != CellEmpty || c.StyleIdx > 0 || c.Formula != "" {
			r := getRow(rIdx)
			r.Cells = append(r.Cells, c)
			parsedCount++
			if rIdx+1 > sh.MaxRow {
				sh.MaxRow = rIdx + 1
			}
			if cIdx+1 > sh.MaxCol {
				sh.MaxCol = cIdx + 1
			}
		}
	}

	bofDepth := 0
	pos := 0
	for pos+4 <= len(substream) {
		rawID, rawData, rawNext := nextBIFFRecord(substream, pos)
		var recID uint16
		var recData []byte
		var nextPos int
		if rawID == biffString || rawID == biffTxO {
			recID, recData, nextPos = rawID, rawData, rawNext
		} else {
			recID, recData, nextPos = nextBIFFRecordMerged(substream, pos)
		}
		pos = nextPos
		if recID == biffBOF {
			bofDepth++
			continue
		}
		if recID == biffEOF {
			bofDepth--
			if bofDepth <= 0 {
				break
			}
			continue
		}
		if bofDepth > 1 {
			continue
		}

		switch recID {
		case biffDefColWidth:
			if len(recData) >= 2 {
				chars := binary.LittleEndian.Uint16(recData[0:2])
				if chars > 0 {
					sh.DefaultColWidthPx = ColWidthToPx(float64(chars))
				}
			}
		case biffDefaultRowHeight:
			if len(recData) >= 4 {
				flags := binary.LittleEndian.Uint16(recData[0:2])
				ht := binary.LittleEndian.Uint16(recData[2:4])
				if (flags&0x02) == 0 && ht > 0 {
					sh.DefaultRowHeightPx = PtToPx(float64(ht) / 20.0)
				}
			}
		case biffColInfo:
			if len(recData) >= 10 {
				c1 := int(binary.LittleEndian.Uint16(recData[0:2]))
				c2 := int(binary.LittleEndian.Uint16(recData[2:4]))
				coldx := binary.LittleEndian.Uint16(recData[4:6])
				grbit := binary.LittleEndian.Uint16(recData[8:10])
				if c1 >= 0 && c2 >= c1 && c1 < MaxCols {
					if c2 >= MaxCols {
						c2 = MaxCols - 1
					}
					sh.Cols = append(sh.Cols, ColDef{
						Start:   c1,
						End:     c2,
						WidthPx: ColWidthToPx(float64(coldx) / 256.0),
						Hidden:  (grbit & 0x01) != 0,
					})
				}
			}
		case biffRow:
			if len(recData) >= 16 {
				rIdx := int(binary.LittleEndian.Uint16(recData[0:2]))
				if rIdx < 0 || rIdx >= MaxRows {
					continue
				}
				miyRw := binary.LittleEndian.Uint16(recData[6:8])
				grbit := binary.LittleEndian.Uint16(recData[12:14])
				ixfe := int(binary.LittleEndian.Uint16(recData[14:16]) & 0x0FFF)
				hasHeight := (miyRw&0x8000) == 0 && (miyRw&0x7FFF) > 0
				isHidden := (grbit & 0x20) != 0
				outlineLvl := int(grbit & 0x07)
				collapsed := (grbit & 0x10) != 0
				hasRowStyle := (grbit&0x80) != 0 && ixfe > 0
				if hasHeight {
					sh.RowHeights[rIdx] = PtToPx(float64(miyRw&0x7FFF) / 20.0)
				}
				if isHidden {
					sh.HiddenRows[rIdx] = true
				}
				if outlineLvl > sh.OutlineLevelRow {
					sh.OutlineLevelRow = outlineLvl
				}
				if hasHeight || isHidden || outlineLvl > 0 || collapsed || hasRowStyle {
					r := getRow(rIdx)
					if hasHeight {
						r.HeightPx = sh.RowHeights[rIdx]
					}
					if isHidden {
						r.Hidden = true
					}
					if outlineLvl > 0 {
						r.OutlineLevel = outlineLvl
					}
					if collapsed {
						r.Collapsed = true
					}
					if rIdx+1 > sh.MaxRow {
						sh.MaxRow = rIdx + 1
					}
				}
			}
		case biffWindow2:
			if len(recData) >= 2 {
				opt := binary.LittleEndian.Uint16(recData[0:2])
				gl := (opt & 0x02) != 0
				sh.ShowGridLines = &gl
				windowFrozen = (opt & 0x08) != 0
			}
		case biffPane:
			if len(recData) >= 8 {
				x := int(binary.LittleEndian.Uint16(recData[0:2]))
				y := int(binary.LittleEndian.Uint16(recData[2:4]))
				if x > 0 || y > 0 {
					pendingPane = &FreezePane{Cols: x, Rows: y}
				}
			}
		case biffMergedCells:
			if len(recData) >= 2 {
				cnt := int(binary.LittleEndian.Uint16(recData[0:2]))
				for k := 0; k < cnt && 2+(k+1)*8 <= len(recData); k++ {
					off := 2 + k*8
					r1 := int(binary.LittleEndian.Uint16(recData[off : off+2]))
					r2 := int(binary.LittleEndian.Uint16(recData[off+2 : off+4]))
					c1 := int(binary.LittleEndian.Uint16(recData[off+4 : off+6]))
					c2 := int(binary.LittleEndian.Uint16(recData[off+6 : off+8]))
					if r2 >= r1 && c2 >= c1 && r2 < MaxRows && c2 < MaxCols {
						sh.Merges = append(sh.Merges, MergeRange{StartRow: r1, StartCol: c1, EndRow: r2, EndCol: c2})
						if r2+1 > sh.MaxRow {
							sh.MaxRow = r2 + 1
						}
						if c2+1 > sh.MaxCol {
							sh.MaxCol = c2 + 1
						}
					}
				}
			}
		case biffRK:
			if len(recData) >= 10 {
				r := int(binary.LittleEndian.Uint16(recData[0:2]))
				c := int(binary.LittleEndian.Uint16(recData[2:4]))
				xf := int(binary.LittleEndian.Uint16(recData[4:6]))
				val := decodeRK(binary.LittleEndian.Uint32(recData[6:10]))
				addCell(r, c, xf, Cell{Type: CellNumber, Num: val, Raw: formatGeneralFloat(val)})
			}
		case biffMulRK:
			if len(recData) >= 10 {
				r := int(binary.LittleEndian.Uint16(recData[0:2]))
				cFirst := int(binary.LittleEndian.Uint16(recData[2:4]))
				for off := 4; off+6 <= len(recData)-2; off += 6 {
					xf := int(binary.LittleEndian.Uint16(recData[off : off+2]))
					val := decodeRK(binary.LittleEndian.Uint32(recData[off+2 : off+6]))
					addCell(r, cFirst+(off-4)/6, xf, Cell{Type: CellNumber, Num: val, Raw: formatGeneralFloat(val)})
				}
			}
		case biffBlank:
			if len(recData) >= 6 {
				r := int(binary.LittleEndian.Uint16(recData[0:2]))
				c := int(binary.LittleEndian.Uint16(recData[2:4]))
				xf := int(binary.LittleEndian.Uint16(recData[4:6]))
				if xf > 0 {
					addCell(r, c, xf, Cell{Type: CellEmpty})
				}
			}
		case biffMulBlank:
			if len(recData) >= 8 {
				r := int(binary.LittleEndian.Uint16(recData[0:2]))
				cFirst := int(binary.LittleEndian.Uint16(recData[2:4]))
				for off := 4; off+2 <= len(recData)-2; off += 2 {
					xf := int(binary.LittleEndian.Uint16(recData[off : off+2]))
					if xf > 0 {
						addCell(r, cFirst+(off-4)/2, xf, Cell{Type: CellEmpty})
					}
				}
			}
		case biffNumber:
			if len(recData) >= 14 {
				r := int(binary.LittleEndian.Uint16(recData[0:2]))
				c := int(binary.LittleEndian.Uint16(recData[2:4]))
				xf := int(binary.LittleEndian.Uint16(recData[4:6]))
				val := math.Float64frombits(binary.LittleEndian.Uint64(recData[6:14]))
				addCell(r, c, xf, Cell{Type: CellNumber, Num: val, Raw: formatGeneralFloat(val)})
			}
		case biffLabelSST:
			if len(recData) >= 10 {
				r := int(binary.LittleEndian.Uint16(recData[0:2]))
				c := int(binary.LittleEndian.Uint16(recData[2:4]))
				xf := int(binary.LittleEndian.Uint16(recData[4:6]))
				sIdx := int(binary.LittleEndian.Uint32(recData[6:10]))
				txt := ""
				if sIdx >= 0 && sIdx < len(sst) {
					txt = sst[sIdx]
				}
				addCell(r, c, xf, Cell{Type: CellString, Raw: txt, Display: txt})
			}
		case biffLabel, biffRString:
			if len(recData) >= 9 {
				r := int(binary.LittleEndian.Uint16(recData[0:2]))
				c := int(binary.LittleEndian.Uint16(recData[2:4]))
				xf := int(binary.LittleEndian.Uint16(recData[4:6]))
				txt, _ := readBIFF8String16(recData, 6)
				addCell(r, c, xf, Cell{Type: CellString, Raw: txt, Display: txt})
			}
		case biffBoolErr:
			if len(recData) >= 8 {
				r := int(binary.LittleEndian.Uint16(recData[0:2]))
				c := int(binary.LittleEndian.Uint16(recData[2:4]))
				xf := int(binary.LittleEndian.Uint16(recData[4:6]))
				valByte := recData[6]
				isErr := recData[7] != 0
				if isErr {
					errTxt := biffErrorText(valByte)
					addCell(r, c, xf, Cell{Type: CellError, Raw: errTxt, Display: errTxt})
				} else {
					b := valByte != 0
					disp := "FALSE"
					if b {
						disp = "TRUE"
					}
					addCell(r, c, xf, Cell{Type: CellBool, Bool: b, Raw: disp, Display: disp})
				}
			}
		case biffFormula, biffFormulaAlt:
			if len(recData) >= 20 {
				r := int(binary.LittleEndian.Uint16(recData[0:2]))
				c := int(binary.LittleEndian.Uint16(recData[2:4]))
				xf := int(binary.LittleEndian.Uint16(recData[4:6]))
				resBytes := recData[6:14]
				lastFormulaPos = [2]int{r, c}
				hasLastFormula = true

				var fmlStr string
				if len(recData) >= 22 {
					cce := int(binary.LittleEndian.Uint16(recData[20:22]))
					if cce > 0 && 22+cce <= len(recData) {
						rgce := recData[22 : 22+cce]
						rgcb := recData[22+cce:]
						if len(rgce) >= 5 && rgce[0] == 0x01 {
							ar := int(binary.LittleEndian.Uint16(rgce[1:3]))
							ac := int(binary.LittleEndian.Uint16(rgce[3:5]))
							pendingShared = append(pendingShared, pendingBiffShared{
								row:    r,
								col:    c,
								anchor: [2]int{ar, ac},
							})
						} else {
							fmlStr = decompileBIFFFormula(rgce, rgcb, r, c, false, links, false)
						}
					}
				}

				if resBytes[6] == 0xFF && resBytes[7] == 0xFF {
					switch resBytes[0] {
					case 0: // String cached value follows FORMULA, possibly after SHRFMLA / ARRAY / TABLE
						txt := ""
						for pos+4 <= len(substream) {
							pID := binary.LittleEndian.Uint16(substream[pos : pos+2])
							if pID == biffShrFmla {
								_, sRec, nPos := nextBIFFRecord(substream, pos)
								pos = nPos
								if hasLastFormula && len(sRec) >= 10 {
									scce := int(binary.LittleEndian.Uint16(sRec[8:10]))
									if scce > 0 && 10+scce <= len(sRec) {
										sharedFmlas[lastFormulaPos] = rawBiffFormula{
											rgce: sRec[10 : 10+scce],
											rgcb: sRec[10+scce:],
										}
									}
								}
								continue
							}
							if pID == biffArray || pID == biffTableOp {
								_, _, pos = nextBIFFRecord(substream, pos)
								continue
							}
							if pID == biffString {
								_, sData, nPos := nextBIFFRecord(substream, pos)
								pos = nPos
								strChunks := [][]byte{sData}
								for pos+4 <= len(substream) && binary.LittleEndian.Uint16(substream[pos:pos+2]) == biffContinue {
									_, cData, cNext := nextBIFFRecord(substream, pos)
									pos = cNext
									strChunks = append(strChunks, cData)
								}
								txt = readBIFF8String16WithContinue(strChunks)
							}
							break
						}
						addCell(r, c, xf, Cell{Type: CellString, Raw: txt, Display: txt, Formula: fmlStr})
					case 1: // Bool
						b := resBytes[2] != 0
						disp := "FALSE"
						if b {
							disp = "TRUE"
						}
						addCell(r, c, xf, Cell{Type: CellBool, Bool: b, Raw: disp, Display: disp, Formula: fmlStr})
					case 2: // Error
						errTxt := biffErrorText(resBytes[2])
						addCell(r, c, xf, Cell{Type: CellError, Raw: errTxt, Display: errTxt, Formula: fmlStr})
					case 3: // Empty string
						addCell(r, c, xf, Cell{Type: CellEmpty, Formula: fmlStr})
					}
				} else {
					val := math.Float64frombits(binary.LittleEndian.Uint64(resBytes))
					addCell(r, c, xf, Cell{Type: CellNumber, Num: val, Raw: formatGeneralFloat(val), Formula: fmlStr})
				}
			}
		case biffShrFmla:
			if hasLastFormula && len(recData) >= 10 {
				cce := int(binary.LittleEndian.Uint16(recData[8:10]))
				if cce > 0 && 10+cce <= len(recData) {
					sharedFmlas[lastFormulaPos] = rawBiffFormula{
						rgce: recData[10 : 10+cce],
						rgcb: recData[10+cce:],
					}
				}
			}
		case biffArray:
			if hasLastFormula && len(recData) >= 14 {
				r0 := int(binary.LittleEndian.Uint16(recData[0:2]))
				r1 := int(binary.LittleEndian.Uint16(recData[2:4]))
				c0 := int(recData[4])
				c1 := int(recData[5])
				cce := int(binary.LittleEndian.Uint16(recData[12:14]))
				if cce > 0 && 14+cce <= len(recData) {
					rgce := recData[14 : 14+cce]
					rgcb := recData[14+cce:]
					sharedFmlas[lastFormulaPos] = rawBiffFormula{
						rgce:    rgce,
						rgcb:    rgcb,
						isArray: true,
						r0:      r0,
						r1:      r1,
						c0:      c0,
						c1:      c1,
					}
				}
			}
		case biffObj:
			noteObjID = -1
			if len(recData) >= 8 {
				ft := binary.LittleEndian.Uint16(recData[0:2])
				ot := binary.LittleEndian.Uint16(recData[4:6])
				id := int(binary.LittleEndian.Uint16(recData[6:8]))
				if ft == 0x0015 && ot == 0x19 {
					noteObjID = id
				}
			}
		case biffTxO:
			var txChunks [][]byte
			for pos+4 <= len(substream) && binary.LittleEndian.Uint16(substream[pos:pos+2]) == biffContinue {
				_, cData, cNext := nextBIFFRecord(substream, pos)
				pos = cNext
				txChunks = append(txChunks, cData)
			}
			if noteObjID >= 0 && len(recData) >= 12 {
				cch := int(binary.LittleEndian.Uint16(recData[10:12]))
				if txt := decodeBIFF8TxOText(txChunks, cch); txt != "" {
					noteTexts[noteObjID] = txt
				}
				noteObjID = -1
			}
		case biffNote:
			if len(recData) >= 9 {
				r := int(binary.LittleEndian.Uint16(recData[0:2]))
				c := int(binary.LittleEndian.Uint16(recData[2:4]))
				objID := int(binary.LittleEndian.Uint16(recData[6:8]))
				auth, _ := readBIFF8String16(recData, 8)
				pendingNotes = append(pendingNotes, biffPendingNote{row: r, col: c, objID: objID, author: auth})
			}
		case biffCondFmt:
			hasCurCF = false
			if len(recData) >= 14 {
				curCFR0 = int(binary.LittleEndian.Uint16(recData[4:6]))
				curCFC0 = int(binary.LittleEndian.Uint16(recData[8:10]))
				nRanges := int(binary.LittleEndian.Uint16(recData[12:14]))
				var sq []string
				for k := 0; k < nRanges && 14+(k+1)*8 <= len(recData); k++ {
					off := 14 + k*8
					r0 := int(binary.LittleEndian.Uint16(recData[off : off+2]))
					r1 := int(binary.LittleEndian.Uint16(recData[off+2 : off+4]))
					c0 := int(binary.LittleEndian.Uint16(recData[off+4 : off+6]))
					c1 := int(binary.LittleEndian.Uint16(recData[off+6 : off+8]))
					if r0 <= r1 && c0 <= c1 {
						sq = append(sq, fmt.Sprintf("%s%d:%s%d", ColToLetters(c0), r0+1, ColToLetters(c1), r1+1))
					}
				}
				if len(sq) > 0 {
					curCFSqref = strings.Join(sq, " ")
					hasCurCF = true
				}
			}
		case biffCF:
			if hasCurCF && len(sh.cfRules) < 4096 {
				if rule, dxf, ok := parseBIFF8CFRule(recData, curCFSqref, curCFR0, curCFC0, palette, links); ok {
					dIdx := len(wb.dxfs)
					wb.dxfs = append(wb.dxfs, dxf)
					rule.DxfID = &dIdx
					sh.cfRules = append(sh.cfRules, rule)
				}
			}
		}
	}

	if len(pendingNotes) > 0 && len(noteTexts) > 0 {
		for _, pn := range pendingNotes {
			txt := noteTexts[pn.objID]
			if txt == "" {
				continue
			}
			if rowPtr, exists := rowMap[pn.row]; exists {
				for ci := range rowPtr.Cells {
					if rowPtr.Cells[ci].Col == pn.col {
						rowPtr.Cells[ci].Comment = &Comment{Author: pn.author, Text: txt}
						break
					}
				}
			}
		}
	}

	if len(pendingShared) > 0 && len(sharedFmlas) > 0 {
		sharedBytes := 0
		for _, p := range pendingShared {
			if sharedBytes >= MaxSharedFormulaBytes {
				wb.addWarning("Shared formula expansion byte limit reached")
				break
			}
			sf, ok := sharedFmlas[p.anchor]
			if !ok {
				continue
			}
			baseR, baseC := p.row, p.col
			if sf.isArray {
				baseR, baseC = sf.r0, sf.c0
			}
			fml := decompileBIFFFormula(sf.rgce, sf.rgcb, baseR, baseC, !sf.isArray, links, false)
			if fml == "" {
				continue
			}
			if rowPtr, exists := rowMap[p.row]; exists {
				for ci := range rowPtr.Cells {
					if rowPtr.Cells[ci].Col == p.col && rowPtr.Cells[ci].Formula == "" {
						rowPtr.Cells[ci].Formula = fml
						if sf.isArray && sf.r0 == p.row && sf.c0 == p.col {
							rowPtr.Cells[ci].arraySpillRef = fmt.Sprintf("%s%d:%s%d", ColToLetters(sf.c0), sf.r0+1, ColToLetters(sf.c1), sf.r1+1)
							sh.hasArrayAnchors = true
						}
						sharedBytes += len(fml)
						break
					}
				}
			}
		}
	}

	if windowFrozen && pendingPane != nil {
		sh.Freeze = pendingPane
	}

	for _, r := range rowMap {
		sort.Slice(r.Cells, func(i, j int) bool { return r.Cells[i].Col < r.Cells[j].Col })
		sh.Rows = append(sh.Rows, *r)
	}
	sort.Slice(sh.Rows, func(i, j int) bool { return sh.Rows[i].Index < sh.Rows[j].Index })
	return sh, parsedCount
}

// sstCursor reads bytes across BIFF8 SST/STRING + CONTINUE chunks, correctly consuming the 1-byte
// continuation grbit flag whenever a CONTINUE boundary occurs mid-string.
type sstCursor struct {
	chunks [][]byte
	cIdx   int
	pos    int
}

func (sc *sstCursor) readByte() (byte, bool) {
	for sc.cIdx < len(sc.chunks) {
		if sc.pos < len(sc.chunks[sc.cIdx]) {
			b := sc.chunks[sc.cIdx][sc.pos]
			sc.pos++
			return b, true
		}
		sc.cIdx++
		sc.pos = 0
	}
	return 0, false
}

func (sc *sstCursor) readUint16() (uint16, bool) {
	b0, ok0 := sc.readByte()
	b1, ok1 := sc.readByte()
	if !ok0 || !ok1 {
		return 0, false
	}
	return uint16(b0) | (uint16(b1) << 8), true
}

func (sc *sstCursor) readUint32() (uint32, bool) {
	b0, ok0 := sc.readByte()
	b1, ok1 := sc.readByte()
	b2, ok2 := sc.readByte()
	b3, ok3 := sc.readByte()
	if !ok0 || !ok1 || !ok2 || !ok3 {
		return 0, false
	}
	return uint32(b0) | (uint32(b1) << 8) | (uint32(b2) << 16) | (uint32(b3) << 24), true
}

func (sc *sstCursor) skip(n int) {
	for n > 0 && sc.cIdx < len(sc.chunks) {
		rem := len(sc.chunks[sc.cIdx]) - sc.pos
		if rem >= n {
			sc.pos += n
			return
		}
		n -= rem
		sc.cIdx++
		sc.pos = 0
	}
}

func (sc *sstCursor) readStringBody(cch int, flags byte) string {
	isHigh := (flags & 0x01) != 0
	hasExt := (flags & 0x04) != 0
	hasRich := (flags & 0x08) != 0

	var cRun uint16
	var cbExt uint32
	if hasRich {
		cRun, _ = sc.readUint16()
	}
	if hasExt {
		cbExt, _ = sc.readUint32()
	}

	var buf strings.Builder
	remChars := cch
	for remChars > 0 {
		if sc.pos >= len(sc.chunks[sc.cIdx]) {
			sc.cIdx++
			sc.pos = 0
			if sc.cIdx >= len(sc.chunks) || len(sc.chunks[sc.cIdx]) == 0 {
				break
			}
			contFlags := sc.chunks[sc.cIdx][0]
			sc.pos = 1
			isHigh = (contFlags & 0x01) != 0
		}
		availBytes := len(sc.chunks[sc.cIdx]) - sc.pos
		if isHigh {
			availChars := availBytes / 2
			take := remChars
			if availChars < take {
				take = availChars
			}
			if take == 0 {
				sc.pos = len(sc.chunks[sc.cIdx])
				continue
			}
			u16 := make([]uint16, take)
			for k := 0; k < take; k++ {
				u16[k] = binary.LittleEndian.Uint16(sc.chunks[sc.cIdx][sc.pos+k*2 : sc.pos+k*2+2])
			}
			buf.WriteString(string(utf16.Decode(u16)))
			sc.pos += take * 2
			remChars -= take
		} else {
			take := remChars
			if availBytes < take {
				take = availBytes
			}
			buf.WriteString(decodeBIFF8Latin1(sc.chunks[sc.cIdx][sc.pos : sc.pos+take]))
			sc.pos += take
			remChars -= take
		}
	}

	if cRun > 0 {
		sc.skip(int(cRun) * 4)
	}
	if cbExt > 0 {
		sc.skip(int(cbExt))
	}
	return buf.String()
}

func parseBIFF8SST(chunks [][]byte) []string {
	if len(chunks) == 0 || len(chunks[0]) < 8 {
		return nil
	}
	uniqueCount := int(binary.LittleEndian.Uint32(chunks[0][4:8]))
	if uniqueCount <= 0 {
		return nil
	}
	if uniqueCount > MaxSSTEntries {
		uniqueCount = MaxSSTEntries
	}
	totalBytes := 0
	for _, ch := range chunks {
		totalBytes += len(ch)
	}
	maxPossible := 0
	if totalBytes > 8 {
		maxPossible = (totalBytes - 8) / 3
	}
	allocCap := uniqueCount
	if maxPossible < allocCap {
		allocCap = maxPossible
	}
	if allocCap > 65536 {
		allocCap = 65536
	}
	cur := &sstCursor{chunks: chunks, cIdx: 0, pos: 8}
	out := make([]string, 0, allocCap)

	for s := 0; s < uniqueCount && cur.cIdx < len(chunks); s++ {
		cch, ok := cur.readUint16()
		if !ok {
			break
		}
		flags, ok := cur.readByte()
		if !ok {
			break
		}
		out = append(out, cur.readStringBody(int(cch), flags))
	}
	return out
}

func readBIFF8String16WithContinue(chunks [][]byte) string {
	if len(chunks) == 0 || len(chunks[0]) < 3 {
		return ""
	}
	cur := &sstCursor{chunks: chunks, cIdx: 0, pos: 0}
	cch, ok := cur.readUint16()
	if !ok {
		return ""
	}
	flags, ok := cur.readByte()
	if !ok {
		return ""
	}
	return cur.readStringBody(int(cch), flags)
}

func readBIFF8String8(b []byte, offset int) (string, int) {
	if offset+2 > len(b) {
		return "", len(b)
	}
	cch := int(b[offset])
	flags := b[offset+1]
	return decodeBIFF8StringBody(b, offset+2, cch, flags)
}

func readBIFF8String16(b []byte, offset int) (string, int) {
	if offset+3 > len(b) {
		return "", len(b)
	}
	cch := int(binary.LittleEndian.Uint16(b[offset : offset+2]))
	flags := b[offset+2]
	return decodeBIFF8StringBody(b, offset+3, cch, flags)
}

func decodeBIFF8StringBody(b []byte, bodyOffset, cch int, flags byte) (string, int) {
	isHigh := (flags & 0x01) != 0
	hasExt := (flags & 0x04) != 0
	hasRich := (flags & 0x08) != 0
	off := bodyOffset
	if hasRich {
		off += 2
	}
	if hasExt {
		off += 4
	}
	if cch <= 0 || off >= len(b) {
		return "", off
	}
	if isHigh {
		need := cch * 2
		if off+need > len(b) {
			cch = (len(b) - off) / 2
		}
		u16 := make([]uint16, cch)
		for i := 0; i < cch; i++ {
			u16[i] = binary.LittleEndian.Uint16(b[off+i*2 : off+i*2+2])
		}
		return string(utf16.Decode(u16)), off + cch*2
	}
	if off+cch > len(b) {
		cch = len(b) - off
	}
	return decodeBIFF8Latin1(b[off : off+cch]), off + cch
}

// Per MS-XLS §2.5.293, BIFF8 compressed 8-bit strings use ISO-8859-1 (high byte = 0x00).
func decodeBIFF8Latin1(b []byte) string {
	var out strings.Builder
	out.Grow(len(b))
	for _, ch := range b {
		out.WriteRune(rune(ch))
	}
	return out.String()
}

func biffBorderStyle(code uint32) string {
	switch code {
	case 2:
		return "medium"
	case 3, 8, 9, 11:
		return "dashed"
	case 4, 7, 10, 12, 13:
		return "dotted"
	case 5:
		return "thick"
	case 6:
		return "double"
	default:
		return "thin"
	}
}

func extractOLESummary(stream []byte, wb *Workbook) {
	if len(stream) < 48 {
		return
	}
	secOff := int(binary.LittleEndian.Uint32(stream[44:48]))
	if secOff <= 0 || secOff+8 > len(stream) {
		return
	}
	numProps := int(binary.LittleEndian.Uint32(stream[secOff+4 : secOff+8]))
	if numProps <= 0 || numProps > 64 {
		return
	}
	for i := 0; i < numProps; i++ {
		entryOff := secOff + 8 + i*8
		if entryOff+8 > len(stream) {
			break
		}
		pid := binary.LittleEndian.Uint32(stream[entryOff : entryOff+4])
		relOff := int(binary.LittleEndian.Uint32(stream[entryOff+4 : entryOff+8]))
		propOff := secOff + relOff
		if propOff+8 > len(stream) {
			continue
		}
		vt := binary.LittleEndian.Uint32(stream[propOff : propOff+4])
		if vt == 30 {
			sz := int(binary.LittleEndian.Uint32(stream[propOff+4 : propOff+8]))
			if sz > 1 && propOff+8+sz <= len(stream) {
				val := strings.TrimRight(decodeWindows1252Bytes(stream[propOff+8:propOff+8+sz]), "\x00 ")
				switch pid {
				case 2:
					if wb.Title == "" {
						wb.Title = val
					}
				case 3:
					if wb.Subject == "" {
						wb.Subject = val
					}
				case 4:
					if wb.Author == "" {
						wb.Author = val
					}
				}
			}
		}
	}
}

func decodeBIFF8TxOText(chunks [][]byte, cch int) string {
	if cch <= 0 || len(chunks) == 0 {
		return ""
	}
	if cch > 32767 {
		cch = 32767
	}
	u := make([]uint16, 0, cch)
	for _, ch := range chunks {
		if len(u) >= cch || len(ch) < 1 {
			break
		}
		flag := ch[0]
		rest := ch[1:]
		if (flag & 1) != 0 {
			for i := 0; i+1 < len(rest) && len(u) < cch; i += 2 {
				u = append(u, binary.LittleEndian.Uint16(rest[i:i+2]))
			}
		} else {
			for _, b := range rest {
				if len(u) >= cch {
					break
				}
				u = append(u, uint16(b))
			}
		}
	}
	return string(utf16.Decode(u))
}

func parseBIFF8CFRule(recData []byte, sqref string, baseRow, baseCol int, palette []uint32, links *biffFormulaLinks) (xlsxCFRule, dxfStyle, bool) {
	if len(recData) < 12 {
		return xlsxCFRule{}, dxfStyle{}, false
	}
	kind := recData[0]
	opCode := recData[1]
	cce1 := int(binary.LittleEndian.Uint16(recData[2:4]))
	cce2 := int(binary.LittleEndian.Uint16(recData[4:6]))
	flags := binary.LittleEndian.Uint32(recData[6:10])
	flags2 := binary.LittleEndian.Uint16(recData[10:12])
	off := 12

	var dxf dxfStyle
	resolveColor := func(icv int) string {
		if icv < 0 || icv == 0x40 || icv == 0x41 || icv == 0x7FFF || icv >= len(palette) {
			return ""
		}
		return formatRGB(palette[icv])
	}

	if (flags & (1 << 25)) != 0 {
		if (flags2 & 1) != 0 {
			if off+2 > len(recData) {
				return xlsxCFRule{}, dxfStyle{}, false
			}
			off += 2
			nf, nextOff := readBIFF8String16(recData, off)
			dxf.NumFmt = nf
			off = nextOff
		} else {
			if off+2 > len(recData) {
				return xlsxCFRule{}, dxfStyle{}, false
			}
			dxf.NumFmt = BuiltinNumFmt(int(recData[off+1]))
			off += 2
		}
	}
	if (flags & (1 << 26)) != 0 {
		if off+118 > len(recData) {
			return xlsxCFRule{}, dxfStyle{}, false
		}
		b := recData[off : off+118]
		off += 118
		options := binary.LittleEndian.Uint32(b[68:72])
		weight := binary.LittleEndian.Uint16(b[72:74])
		ul := b[76]
		icv := int(binary.LittleEndian.Uint32(b[80:84]))
		styleUnset := binary.LittleEndian.Uint32(b[88:92])
		ulUnset := binary.LittleEndian.Uint32(b[96:100]) != 0
		weightUnset := binary.LittleEndian.Uint32(b[100:104]) != 0
		if !weightUnset {
			v := weight >= 600
			dxf.Bold = &v
		}
		if (styleUnset & 0x02) == 0 {
			v := (options & 0x02) != 0
			dxf.Italic = &v
		}
		if (styleUnset & 0x80) == 0 {
			v := (options & 0x80) != 0
			dxf.Strike = &v
		}
		if !ulUnset {
			v := ul != 0
			dxf.Underline = &v
		}
		if icv >= 0 && icv != 0x7FFF {
			dxf.FontColor = resolveColor(icv)
		}
	}
	if (flags & (1 << 27)) != 0 {
		if off+8 > len(recData) {
			return xlsxCFRule{}, dxfStyle{}, false
		}
		off += 8
	}
	if (flags & (1 << 28)) != 0 {
		if off+8 > len(recData) {
			return xlsxCFRule{}, dxfStyle{}, false
		}
		a := binary.LittleEndian.Uint32(recData[off : off+4])
		b := binary.LittleEndian.Uint32(recData[off+4 : off+8])
		off += 8
		mkEdge := func(unset bool, dg, icv uint32) *BorderSide {
			if unset || (dg&0x0F) == 0 {
				return nil
			}
			return &BorderSide{Style: biffBorderStyle(dg & 0x0F), Color: resolveColor(int(icv & 0x7F))}
		}
		dxf.BorderLeft = mkEdge((flags&(1<<10)) != 0, a, a>>16)
		dxf.BorderRight = mkEdge((flags&(1<<11)) != 0, a>>4, a>>23)
		dxf.BorderTop = mkEdge((flags&(1<<12)) != 0, a>>8, b)
		dxf.BorderBottom = mkEdge((flags&(1<<13)) != 0, a>>12, b>>7)
	}
	if (flags & (1 << 29)) != 0 {
		if off+4 > len(recData) {
			return xlsxCFRule{}, dxfStyle{}, false
		}
		p1 := binary.LittleEndian.Uint16(recData[off : off+2])
		p2 := binary.LittleEndian.Uint16(recData[off+2 : off+4])
		off += 4
		pat := (p1 >> 10) & 0x3F
		fgIdx := int(p2 & 0x7F)
		bgIdx := int((p2 >> 7) & 0x7F)
		if (flags&(1<<16)) == 0 && pat == 1 {
			if (flags & (1 << 17)) == 0 {
				dxf.FillColor = resolveColor(fgIdx)
			}
		} else {
			if (flags & (1 << 18)) == 0 {
				dxf.FillColor = resolveColor(bgIdx)
			}
			if dxf.FillColor == "" && (flags&(1<<17)) == 0 {
				dxf.FillColor = resolveColor(fgIdx)
			}
		}
	}
	if (flags & (1 << 30)) != 0 {
		if off+2 > len(recData) {
			return xlsxCFRule{}, dxfStyle{}, false
		}
		off += 2
	}

	var formulas []string
	if cce1 > 0 && off+cce1 <= len(recData) {
		if f1 := decompileBIFFFormula(recData[off:off+cce1], nil, baseRow, baseCol, false, links, false); f1 != "" {
			formulas = append(formulas, strings.TrimPrefix(f1, "="))
		}
		off += cce1
	}
	if cce2 > 0 && off+cce2 <= len(recData) {
		if f2 := decompileBIFFFormula(recData[off:off+cce2], nil, baseRow, baseCol, false, links, false); f2 != "" {
			formulas = append(formulas, strings.TrimPrefix(f2, "="))
		}
	}

	rule := xlsxCFRule{
		Sqref:    sqref,
		Priority: 1,
		Formulas: formulas,
	}
	if kind == 2 {
		rule.RuleType = "expression"
	} else {
		rule.RuleType = "cellIs"
		ops := []string{"", "between", "notBetween", "equal", "notEqual", "greaterThan", "lessThan", "greaterThanOrEqual", "lessThanOrEqual"}
		if int(opCode) < len(ops) {
			rule.Operator = ops[opCode]
		}
	}
	return rule, dxf, true
}
