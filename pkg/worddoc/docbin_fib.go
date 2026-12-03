package worddoc

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"

	"github.com/richardlehane/mscfb"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

// FIB offsets and constants matching craft-libs/crates/doc-binary/src/fib.rs.
const (
	fibIdentWord97 = 0xA5EC
	fibIdentWord6  = 0xA5DC

	fibOffFlags       = 0x0A
	fibFlagComplex    = 0x0004
	fibFlagEncrypted  = 0x0100
	fibFlagTable1     = 0x0200
	fibFlagExtChar    = 0x1000 // Word 6/95 fExtChar
	fibFlagObfuscated = 0x8000

	fibOffCSW  = 0x20
	fibOffCSLW = 0x3E
	fibOffRgLW = 0x40
)

// FibRgFcLcb97 pair indices (0-based, 8 bytes per pair: fc u32 + lcb u32).
const (
	fibPairSTSHF           = 1
	fibPairPlcfFndRef      = 2
	fibPairPlcfFndTxt      = 3
	fibPairPlcfAndRef      = 4
	fibPairPlcfAndTxt      = 5
	fibPairPlcfSed         = 6
	fibPairPlcfHdd         = 11
	fibPairPlcfBteChp      = 12
	fibPairPlcfBtePap      = 13
	fibPairSttbfFfn        = 15
	fibPairGrpXstAtnOwners = 18
	fibPairSttbfBkmk       = 21
	fibPairPlcfBkf         = 22
	fibPairPlcfBkl         = 23
	fibPairClx             = 33
	fibPairPlcSpaMom       = 40
	fibPairPlcSpaHdr       = 41
	fibPairPlcfEndRef      = 46
	fibPairPlcfEndTxt      = 47
	fibPairDggInfo         = 50
	fibPairPlcfTxbx        = 56
	fibPairPlcfHdrTxbx     = 58
	fibPairPlfLst          = 73
	fibPairPlfLfo          = 74
)

type fibPair struct {
	fc  uint32
	lcb uint32
}

type docSubDocs struct {
	ccpText    uint32
	ccpFtn     uint32
	ccpHdd     uint32
	ccpAtn     uint32
	ccpEdn     uint32
	ccpTxbx    uint32
	ccpHdrTxbx uint32
}

func (s docSubDocs) ftnStart() uint32 { return s.ccpText }
func (s docSubDocs) hddStart() uint32 { return s.ccpText + s.ccpFtn }
func (s docSubDocs) atnStart() uint32 { return s.ccpText + s.ccpFtn + s.ccpHdd }

// In [MS-DOC], subdocument CP starts:
// main: 0 .. ccpText
// footnote: ccpText .. +ccpFtn
// header: +ccpHdd
// macro (unused in Word97): 0
// comment/annotation: +ccpAtn
// endnote: +ccpEdn
func (s docSubDocs) endnoteBaseCP() uint32 {
	return s.ccpText + s.ccpFtn + s.ccpHdd + s.ccpAtn
}

func (s docSubDocs) txbxStart() uint32 {
	return s.endnoteBaseCP() + s.ccpEdn
}

func (s docSubDocs) hdrTxbxStart() uint32 {
	return s.txbxStart() + s.ccpTxbx
}

type docFib struct {
	wIdent    uint16
	nFib      uint16
	lid       uint16
	flags     uint16
	lKey      uint32
	tableName string
	encrypted bool
	isWord6   bool
	extChar   bool
	subdocs   docSubDocs
	pairs     []fibPair
}

func (f *docFib) pair(idx int) (uint32, uint32, bool) {
	if idx < 0 || idx >= len(f.pairs) {
		return 0, 0, false
	}
	p := f.pairs[idx]
	if p.lcb == 0 {
		return 0, 0, false
	}
	return p.fc, p.lcb, true
}

func parseFib(word []byte) (*docFib, error) {
	return parseFibMode(word, false)
}

func parseFibMode(word []byte, afterDecrypt bool) (*docFib, error) {
	if len(word) < 0x44 {
		return nil, fmt.Errorf("WordDocument stream too small (%d bytes)", len(word))
	}
	wIdent := binary.LittleEndian.Uint16(word[0:2])
	nFib := binary.LittleEndian.Uint16(word[2:4])
	lid := binary.LittleEndian.Uint16(word[6:8])
	flags := binary.LittleEndian.Uint16(word[fibOffFlags : fibOffFlags+2])

	if wIdent != fibIdentWord97 && wIdent != fibIdentWord6 {
		return nil, fmt.Errorf("unexpected MS-DOC wIdent 0x%04X", wIdent)
	}

	encrypted := !afterDecrypt && (flags&fibFlagEncrypted != 0)
	isWord6 := wIdent == fibIdentWord6 || (nFib > 0 && nFib < 0x00C0)
	if isWord6 && flags&fibFlagEncrypted != 0 {
		return nil, fmt.Errorf("password-protected Word 6.0/95 files are not supported")
	}

	fib := &docFib{
		wIdent:    wIdent,
		nFib:      nFib,
		lid:       lid,
		flags:     flags,
		lKey:      binary.LittleEndian.Uint32(word[0x0E:0x12]),
		tableName: "0Table",
		encrypted: encrypted,
		isWord6:   isWord6,
		extChar:   flags&fibFlagExtChar != 0,
	}
	if flags&fibFlagTable1 != 0 {
		fib.tableName = "1Table"
	}

	if fib.encrypted {
		// Wait for caller to decrypt WordDocument/Table/Data before reading encrypted FIB tables.
		return fib, nil
	}

	if fib.isWord6 {
		// Word 6.0 / 95 layout
		if len(word) >= 0x40 {
			fib.subdocs.ccpText = binary.LittleEndian.Uint32(word[0x34:0x38])
		}
		return fib, nil
	}

	if len(word) < fibOffRgLW+4 {
		return nil, fmt.Errorf("truncated WordDocument FIB header")
	}
	cslw := int(binary.LittleEndian.Uint16(word[fibOffCSLW : fibOffCSLW+2]))
	lwStart := fibOffRgLW
	lwEnd := lwStart + cslw*4
	readLW := func(idx int) uint32 {
		off := lwStart + idx*4
		if idx >= cslw || off+4 > len(word) {
			return 0
		}
		return binary.LittleEndian.Uint32(word[off : off+4])
	}
	fib.subdocs = docSubDocs{
		ccpText:    readLW(3),
		ccpFtn:     readLW(4),
		ccpHdd:     readLW(5),
		ccpAtn:     readLW(7),
		ccpEdn:     readLW(8),
		ccpTxbx:    readLW(9),
		ccpHdrTxbx: readLW(10),
	}

	// FibRgFcLcb follows FibRgLw after cbRgFcLcb (2 bytes).
	if lwEnd+2 <= len(word) {
		cbRgFcLcb := int(binary.LittleEndian.Uint16(word[lwEnd : lwEnd+2]))
		pairsStart := lwEnd + 2
		maxPairs := cbRgFcLcb
		if maxPairs > 512 {
			maxPairs = 512
		}
		fib.pairs = make([]fibPair, maxPairs)
		for i := 0; i < maxPairs; i++ {
			off := pairsStart + i*8
			if off+8 > len(word) {
				break
			}
			fib.pairs[i] = fibPair{
				fc:  binary.LittleEndian.Uint32(word[off : off+4]),
				lcb: binary.LittleEndian.Uint32(word[off+4 : off+8]),
			}
		}
	}
	return fib, nil
}

type docPiece struct {
	cpStart    uint32
	cpEnd      uint32
	fcRaw      uint32
	byteOffset uint32
	compressed bool
	prm        uint16
	codePage   uint16 // optional per-piece single-byte codepage (Word 6.0/95)
}

type docCodePageRun struct {
	lo       uint32
	hi       uint32
	codePage uint16
}

type docPieceTable struct {
	pieces          []docPiece
	prcGrpprls      [][]byte
	totalCP         uint32
	word6           bool
	defaultCodePage uint16
	codePages       []docCodePageRun
}

func (pt *docPieceTable) codePageAt(fc uint32) uint16 {
	if len(pt.codePages) > 0 {
		lo, hi := 0, len(pt.codePages)
		for lo < hi {
			mid := (lo + hi) / 2
			if pt.codePages[mid].lo <= fc {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		if lo > 0 {
			r := pt.codePages[lo-1]
			if fc < r.hi {
				return r.codePage
			}
		}
	}
	if pt.word6 {
		return pt.defaultCodePage
	}
	if pt.defaultCodePage != 0 {
		return pt.defaultCodePage
	}
	return 1252
}

const maxDocPieces = 1_000_000

func parsePieceTableClx(table []byte, fc uint32, lcb uint32) (*docPieceTable, error) {
	if uint64(fc)+uint64(lcb) > uint64(len(table)) {
		return nil, fmt.Errorf("CLX at %d+%d exceeds table stream length %d", fc, lcb, len(table))
	}
	clx := table[fc : fc+lcb]
	pt := &docPieceTable{}
	i := 0
	for i < len(clx) {
		clxt := clx[i]
		switch clxt {
		case 0x01:
			if i+3 > len(clx) {
				return nil, fmt.Errorf("truncated Prc in CLX")
			}
			cb := int(binary.LittleEndian.Uint16(clx[i+1 : i+3]))
			stop := i + 3 + cb
			if stop > len(clx) {
				return nil, fmt.Errorf("truncated Prc grpprl")
			}
			if len(pt.prcGrpprls) < maxDocPieces {
				pt.prcGrpprls = append(pt.prcGrpprls, clx[i+3:stop])
			}
			i = stop
		case 0x02:
			if i+5 > len(clx) {
				return nil, fmt.Errorf("truncated Pcdt in CLX")
			}
			lcbPlc := int(binary.LittleEndian.Uint32(clx[i+1 : i+5]))
			plcStart := i + 5
			if plcStart+lcbPlc > len(clx) || lcbPlc < 4 || (lcbPlc-4)%12 != 0 {
				return nil, fmt.Errorf("invalid Pcdt plc size %d", lcbPlc)
			}
			n := (lcbPlc - 4) / 12
			if n > maxDocPieces {
				n = maxDocPieces
			}
			pt.pieces = make([]docPiece, 0, n)
			cpArray := clx[plcStart : plcStart+(n+1)*4]
			pcdArray := clx[plcStart+(n+1)*4 : plcStart+lcbPlc]
			for j := 0; j < n; j++ {
				cpStart := binary.LittleEndian.Uint32(cpArray[j*4 : j*4+4])
				cpEnd := binary.LittleEndian.Uint32(cpArray[(j+1)*4 : (j+1)*4+4])
				if cpEnd <= cpStart {
					continue
				}
				pcdOff := j * 8
				fcRaw := binary.LittleEndian.Uint32(pcdArray[pcdOff+2 : pcdOff+6])
				prm := binary.LittleEndian.Uint16(pcdArray[pcdOff+6 : pcdOff+8])
				compressed := (fcRaw & 0x40000000) != 0
				rawOff := fcRaw & 0x3FFFFFFF
				byteOff := rawOff
				if compressed {
					byteOff = rawOff / 2
				}
				pt.pieces = append(pt.pieces, docPiece{
					cpStart:    cpStart,
					cpEnd:      cpEnd,
					fcRaw:      rawOff,
					byteOffset: byteOff,
					compressed: compressed,
					prm:        prm,
				})
				if cpEnd > pt.totalCP {
					pt.totalCP = cpEnd
				}
			}
			return pt, nil
		default:
			return nil, fmt.Errorf("unexpected CLX entry type 0x%02X", clxt)
		}
	}
	return nil, fmt.Errorf("CLX ended without Pcdt")
}

// decodeCPRange reads [cpFrom, cpTo) runes together with the byte FC and piece Prm of every rune.
func (pt *docPieceTable) decodeCPRange(word []byte, cpFrom uint32, cpTo uint32) (runes []rune, fcs []uint32, prms []uint16) {
	if cpTo <= cpFrom {
		return nil, nil, nil
	}
	for _, p := range pt.pieces {
		if p.cpEnd <= cpFrom {
			continue
		}
		if p.cpStart >= cpTo {
			break
		}
		s := maxU32(p.cpStart, cpFrom)
		e := minU32(p.cpEnd, cpTo)
		for cp := s; cp < e; cp++ {
			delta := cp - p.cpStart
			if p.compressed {
				off := int(p.byteOffset + delta)
				if off >= 0 && off < len(word) {
					var r rune
					if pt.word6 {
						cpNum := p.codePage
						if cpNum == 0 {
							cpNum = pt.codePageAt(uint32(off))
						}
						r = decodeCodePageByte(word[off], cpNum)
					} else {
						r = decodeCP1252Byte(word[off])
					}
					runes = append(runes, r)
					fcs = append(fcs, uint32(off))
					prms = append(prms, p.prm)
				}
			} else {
				off := int(p.byteOffset + delta*2)
				if off >= 0 && off+2 <= len(word) {
					u := binary.LittleEndian.Uint16(word[off : off+2])
					runes = append(runes, rune(u))
					fcs = append(fcs, uint32(off))
					prms = append(prms, p.prm)
				}
			}
		}
	}
	return runes, fcs, prms
}

var cp1252CtrlTable = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

func decodeCP1252Byte(b byte) rune {
	if b >= 0x80 && b <= 0x9F {
		return cp1252CtrlTable[b-0x80]
	}
	return rune(b)
}

const wordSymbolCodePage uint16 = 42

func decodeCodePageByte(b byte, cp uint16) rune {
	if cp == wordSymbolCodePage {
		if b >= 0x20 {
			return rune(0xF000 + uint16(b))
		}
		return rune(b)
	}
	if b < 0x80 {
		return rune(b)
	}
	var cm *charmap.Charmap
	switch cp {
	case 0:
		return '\uFFFD'
	case 437:
		cm = charmap.CodePage437
	case 850:
		cm = charmap.CodePage850
	case 874:
		cm = charmap.Windows874
	case 1250:
		cm = charmap.Windows1250
	case 1251:
		cm = charmap.Windows1251
	case 1252:
		return decodeCP1252Byte(b)
	case 1253:
		cm = charmap.Windows1253
	case 1254:
		cm = charmap.Windows1254
	case 1255:
		cm = charmap.Windows1255
	case 1256:
		cm = charmap.Windows1256
	case 1257:
		cm = charmap.Windows1257
	case 1258:
		cm = charmap.Windows1258
	case 10000:
		cm = charmap.Macintosh
	default:
		return decodeCP1252Byte(b)
	}
	r := cm.DecodeByte(b)
	return r
}

func decodeSingleByteCodepage(b []byte, cp uint16) string {
	var enc encoding.Encoding
	switch cp {
	case 437:
		enc = charmap.CodePage437
	case 850:
		enc = charmap.CodePage850
	case 874:
		enc = charmap.Windows874
	case 932:
		enc = japanese.ShiftJIS
	case 936:
		enc = simplifiedchinese.GBK
	case 949:
		enc = korean.EUCKR
	case 950:
		enc = traditionalchinese.Big5
	case 1250:
		enc = charmap.Windows1250
	case 1251:
		enc = charmap.Windows1251
	case 1252:
		enc = charmap.Windows1252
	case 1253:
		enc = charmap.Windows1253
	case 1254:
		enc = charmap.Windows1254
	case 1255:
		enc = charmap.Windows1255
	case 1256:
		enc = charmap.Windows1256
	case 1257:
		enc = charmap.Windows1257
	case 1258:
		enc = charmap.Windows1258
	case 10000:
		enc = charmap.Macintosh
	default:
		enc = charmap.Windows1252
	}
	dec := enc.NewDecoder()
	out, err := dec.Bytes(b)
	if err != nil {
		return string(b)
	}
	return string(out)
}

type docOLEStreams struct {
	word        []byte
	table0      []byte
	table1      []byte
	data        []byte
	summaryInfo []byte
}

func readOLEStreams(r io.ReaderAt) (*docOLEStreams, error) {
	cf, err := mscfb.New(r)
	if err != nil {
		return nil, fmt.Errorf("open OLE container: %w", err)
	}
	streams := &docOLEStreams{}
	var hasEncryptedPkg bool
	for entry, err := cf.Next(); err == nil; entry, err = cf.Next() {
		name := entry.Name
		switch {
		case name == "EncryptedPackage" || name == "EncryptionInfo":
			hasEncryptedPkg = true
		case name == "WordDocument":
			b, _ := io.ReadAll(io.LimitReader(entry, 128<<20))
			streams.word = b
		case name == "0Table":
			b, _ := io.ReadAll(io.LimitReader(entry, 128<<20))
			streams.table0 = b
		case name == "1Table":
			b, _ := io.ReadAll(io.LimitReader(entry, 128<<20))
			streams.table1 = b
		case name == "Data":
			b, _ := io.ReadAll(io.LimitReader(entry, 128<<20))
			streams.data = b
		case strings.Contains(name, "SummaryInformation") && !strings.Contains(name, "DocumentSummaryInformation"):
			b, _ := io.ReadAll(io.LimitReader(entry, 2<<20))
			streams.summaryInfo = b
		}
	}
	if hasEncryptedPkg && len(streams.word) == 0 {
		return nil, fmt.Errorf("encrypted OOXML document is not supported")
	}
	if len(streams.word) == 0 {
		return nil, fmt.Errorf("OLE file missing WordDocument stream")
	}
	return streams, nil
}

// parseSummaryInformation parses [MS-OLEPS] SummaryInformation per craft-libs/crates/doc-binary/src/metadata.rs.
func parseSummaryInformation(meta *Metadata, raw []byte) {
	if len(raw) < 48 || meta == nil {
		return
	}
	if raw[0] != 0xFE || raw[1] != 0xFF {
		return
	}
	summaryFmtID := []byte{0xe0, 0x85, 0x9f, 0xf2, 0xf9, 0x4f, 0x68, 0x10, 0xab, 0x91, 0x08, 0x00, 0x2b, 0x27, 0xb3, 0xd9}
	if !bytes.Equal(raw[28:44], summaryFmtID) {
		return
	}
	numProps := binary.LittleEndian.Uint32(raw[24:28])
	if numProps < 1 {
		return
	}
	offset := int(binary.LittleEndian.Uint32(raw[44:48]))
	if offset < 48 || offset%4 != 0 || offset+8 > len(raw) {
		return
	}
	setSize := int(binary.LittleEndian.Uint32(raw[offset : offset+4]))
	setEnd := offset + setSize
	if setEnd > len(raw) {
		setEnd = len(raw)
	}
	set := raw[offset:setEnd]
	if len(set) < 8 {
		return
	}
	count := int(binary.LittleEndian.Uint32(set[4:8]))
	if count > 4096 {
		return
	}
	tableEnd := 8 + count*8
	if tableEnd > len(set) {
		return
	}

	propOffsets := make(map[uint32]int, count)
	var allOffsets []int
	for i := 0; i < count; i++ {
		eOff := 8 + i*8
		pid := binary.LittleEndian.Uint32(set[eOff : eOff+4])
		pOff := int(binary.LittleEndian.Uint32(set[eOff+4 : eOff+8]))
		propOffsets[pid] = pOff
		allOffsets = append(allOffsets, pOff)
	}

	readProp := func(pid uint32) []byte {
		start, ok := propOffsets[pid]
		if !ok || start < tableEnd || start >= len(set) {
			return nil
		}
		end := len(set)
		for _, o := range allOffsets {
			if o > start && o < end {
				end = o
			}
		}
		return set[start:end]
	}

	codepage := uint16(1252)
	if cpBytes := readProp(1); len(cpBytes) >= 6 {
		vt := binary.LittleEndian.Uint32(cpBytes[0:4])
		if vt == 2 || vt == 3 {
			codepage = binary.LittleEndian.Uint16(cpBytes[4:6])
		}
	}

	readText := func(pid uint32) string {
		val := readProp(pid)
		if len(val) < 8 {
			return ""
		}
		kind := binary.LittleEndian.Uint32(val[0:4])
		cnt := int(binary.LittleEndian.Uint32(val[4:8]))
		size := 0
		switch kind {
		case 30:
			size = cnt
		case 31:
			size = cnt * 2
		default:
			return ""
		}
		if size <= 0 || size > 64<<10 || 8+size > len(val) {
			return ""
		}
		b := val[8 : 8+size]
		if kind == 31 || codepage == 1200 {
			u16 := make([]uint16, 0, len(b)/2)
			for i := 0; i+1 < len(b); i += 2 {
				u := binary.LittleEndian.Uint16(b[i : i+2])
				if u == 0 {
					break
				}
				u16 = append(u16, u)
			}
			return strings.TrimSpace(string(utf16.Decode(u16)))
		}
		if idx := bytes.IndexByte(b, 0); idx >= 0 {
			b = b[:idx]
		}
		if codepage == 65001 {
			return strings.TrimSpace(string(b))
		}
		return strings.TrimSpace(decodeSingleByteCodepage(b, codepage))
	}

	if t := readText(2); t != "" {
		meta.Title = t
	}
	if s := readText(3); s != "" {
		meta.Subject = s
	}
	if a := readText(4); a != "" {
		meta.Author = a
	}
	if kw := readText(5); kw != "" {
		for _, k := range strings.FieldsFunc(kw, func(r rune) bool { return r == ',' || r == ';' }) {
			if tk := strings.TrimSpace(k); tk != "" {
				meta.Keywords = append(meta.Keywords, tk)
			}
		}
	}
	if d := readText(6); d != "" {
		meta.Description = d
	}
}

func maxU32(a, b uint32) uint32 {
	if a > b {
		return a
	}
	return b
}

func minU32(a, b uint32) uint32 {
	if a < b {
		return a
	}
	return b
}
