package pdfdoc

import (
	"fmt"
	"sync"
)

type ccittCode struct {
	bits string
	val  int
}

const (
	ccittModePass = -1
	ccittModeHorz = -2
	ccittModeV0   = -3
	ccittModeVR1  = -4
	ccittModeVR2  = -5
	ccittModeVR3  = -6
	ccittModeVL1  = -7
	ccittModeVL2  = -8
	ccittModeVL3  = -9
	ccittCodeEOL  = -100
)

var whiteRunCodes = []ccittCode{
	// Terminating codes 0..63 (ITU-T T.4 Table 1)
	{"00110101", 0}, {"000111", 1}, {"0111", 2}, {"1000", 3},
	{"1011", 4}, {"1100", 5}, {"1110", 6}, {"1111", 7},
	{"10011", 8}, {"10100", 9}, {"00111", 10}, {"01000", 11},
	{"001000", 12}, {"000011", 13}, {"110100", 14}, {"110101", 15},
	{"101010", 16}, {"101011", 17}, {"0100111", 18}, {"0001100", 19},
	{"0001000", 20}, {"0010111", 21}, {"0000011", 22}, {"0000100", 23},
	{"0101000", 24}, {"0101011", 25}, {"0010011", 26}, {"0100100", 27},
	{"0011000", 28}, {"00000010", 29}, {"00000011", 30}, {"00011010", 31},
	{"00011011", 32}, {"00010010", 33}, {"00010011", 34}, {"00010100", 35},
	{"00010101", 36}, {"00010110", 37}, {"00010111", 38}, {"00101000", 39},
	{"00101001", 40}, {"00101010", 41}, {"00101011", 42}, {"00101100", 43},
	{"00101101", 44}, {"00000100", 45}, {"00000101", 46}, {"00001010", 47},
	{"00001011", 48}, {"01010010", 49}, {"01010011", 50}, {"01010100", 51},
	{"01010101", 52}, {"00100100", 53}, {"00100101", 54}, {"01011000", 55},
	{"01011001", 56}, {"01011010", 57}, {"01011011", 58}, {"01001010", 59},
	{"01001011", 60}, {"00110010", 61}, {"00110011", 62}, {"00110100", 63},
	// Make-up codes 64..2560
	{"11011", 64}, {"10010", 128}, {"010111", 192}, {"0110111", 256},
	{"00110110", 320}, {"00110111", 384}, {"01100100", 448}, {"01100101", 512},
	{"01101000", 576}, {"01100111", 640}, {"011001100", 704}, {"011001101", 768},
	{"011010010", 832}, {"011010011", 896}, {"011010100", 960}, {"011010101", 1024},
	{"011010110", 1088}, {"011010111", 1152}, {"011011000", 1216}, {"011011001", 1280},
	{"011011010", 1344}, {"011011011", 1408}, {"010011000", 1472}, {"010011001", 1536},
	{"010011010", 1600}, {"011000", 1664}, {"010011011", 1728},
	// Extended make-up codes (shared ITU-T T.4)
	{"00000001000", 1792}, {"00000001100", 1856}, {"00000001101", 1920},
	{"000000010010", 1984}, {"000000010011", 2048}, {"000000010100", 2112},
	{"000000010101", 2176}, {"000000010110", 2240}, {"000000010111", 2304},
	{"000000011100", 2368}, {"000000011101", 2432}, {"000000011110", 2496},
	{"000000011111", 2560},
	// EOL
	{"000000000001", ccittCodeEOL},
}

var blackRunCodes = []ccittCode{
	// Terminating codes 0..63 (ITU-T T.4 Table 2)
	{"0000110111", 0}, {"010", 1}, {"11", 2}, {"10", 3},
	{"011", 4}, {"0011", 5}, {"0010", 6}, {"00011", 7},
	{"000101", 8}, {"000100", 9}, {"0000100", 10}, {"0000101", 11},
	{"0000111", 12}, {"00000100", 13}, {"00000111", 14}, {"000011000", 15},
	{"0000010111", 16}, {"0000011000", 17}, {"0000001000", 18}, {"00001100111", 19},
	{"00001101000", 20}, {"00001101100", 21}, {"00000110111", 22}, {"00000101000", 23},
	{"00000010111", 24}, {"00000011000", 25}, {"000011001010", 26}, {"000011001011", 27},
	{"000011001100", 28}, {"000011001101", 29}, {"000001101000", 30}, {"000001101001", 31},
	{"000001101010", 32}, {"000001101011", 33}, {"000011010010", 34}, {"000011010011", 35},
	{"000011010100", 36}, {"000011010101", 37}, {"000011010110", 38}, {"000011010111", 39},
	{"000001101100", 40}, {"000001101101", 41}, {"000011011010", 42}, {"000011011011", 43},
	{"000001010100", 44}, {"000001010101", 45}, {"000001010110", 46}, {"000001010111", 47},
	{"000001100100", 48}, {"000001100101", 49}, {"000001010010", 50}, {"000001010011", 51},
	{"000000100100", 52}, {"000000110111", 53}, {"000000111000", 54}, {"000000100111", 55},
	{"000000101000", 56}, {"000001011000", 57}, {"000001011001", 58}, {"000000101011", 59},
	{"000000101100", 60}, {"000001011010", 61}, {"000001100110", 62}, {"000001100111", 63},
	// Make-up codes 64..2560
	{"0000001111", 64}, {"000011001000", 128}, {"000011001001", 192}, {"000001011011", 256},
	{"000000110011", 320}, {"000000110100", 384}, {"000000110101", 448}, {"0000001101100", 512},
	{"0000001101101", 576}, {"0000001001010", 640}, {"0000001001011", 704}, {"0000001001100", 768},
	{"0000001001101", 832}, {"0000001110010", 896}, {"0000001110011", 960}, {"0000001110100", 1024},
	{"0000001110101", 1088}, {"0000001110110", 1152}, {"0000001110111", 1216}, {"0000001010010", 1280},
	{"0000001010011", 1344}, {"0000001010100", 1408}, {"0000001010101", 1472}, {"0000001011010", 1536},
	{"0000001011011", 1600}, {"0000001100100", 1664}, {"0000001100101", 1728},
	// Extended make-up codes
	{"00000001000", 1792}, {"00000001100", 1856}, {"00000001101", 1920},
	{"000000010010", 1984}, {"000000010011", 2048}, {"000000010100", 2112},
	{"000000010101", 2176}, {"000000010110", 2240}, {"000000010111", 2304},
	{"000000011100", 2368}, {"000000011101", 2432}, {"000000011110", 2496},
	{"000000011111", 2560},
	// EOL
	{"000000000001", ccittCodeEOL},
}

var mode2DCodes = []ccittCode{
	{"1", ccittModeV0},
	{"011", ccittModeVR1},
	{"010", ccittModeVL1},
	{"001", ccittModeHorz},
	{"0001", ccittModePass},
	{"000011", ccittModeVR2},
	{"000010", ccittModeVL2},
	{"0000011", ccittModeVR3},
	{"0000010", ccittModeVL3},
	{"000000000001", ccittCodeEOL},
}

type huffNode struct {
	child [2]*huffNode
	has   bool
	val   int
}

func buildHuffTree(codes []ccittCode) *huffNode {
	root := &huffNode{}
	for _, c := range codes {
		cur := root
		for i := 0; i < len(c.bits); i++ {
			b := int(c.bits[i] - '0')
			if cur.child[b] == nil {
				cur.child[b] = &huffNode{}
			}
			cur = cur.child[b]
		}
		cur.has = true
		cur.val = c.val
	}
	return root
}

var (
	ccittTreesOnce sync.Once
	whiteHuffTree  *huffNode
	blackHuffTree  *huffNode
	mode2DHuffTree *huffNode
)

func getCCITTTrees() (*huffNode, *huffNode, *huffNode) {
	ccittTreesOnce.Do(func() {
		whiteHuffTree = buildHuffTree(whiteRunCodes)
		blackHuffTree = buildHuffTree(blackRunCodes)
		mode2DHuffTree = buildHuffTree(mode2DCodes)
	})
	return whiteHuffTree, blackHuffTree, mode2DHuffTree
}

type ccittBitReader struct {
	data   []byte
	bitPos int
	total  int
}

func newCCITTBitReader(data []byte) *ccittBitReader {
	return &ccittBitReader{data: data, total: len(data) * 8}
}

func (r *ccittBitReader) eof() bool {
	return r.bitPos >= r.total
}

func (r *ccittBitReader) readBit() (int, bool) {
	if r.bitPos >= r.total {
		return 0, false
	}
	b := (r.data[r.bitPos>>3] >> uint(7-(r.bitPos&7))) & 1
	r.bitPos++
	return int(b), true
}

func (r *ccittBitReader) alignByte() {
	if mod := r.bitPos & 7; mod != 0 {
		r.bitPos += 8 - mod
	}
}

func (r *ccittBitReader) decodeTree(root *huffNode) (int, bool) {
	cur := root
	for cur != nil {
		if cur.has {
			return cur.val, true
		}
		bit, ok := r.readBit()
		if !ok {
			return 0, false
		}
		cur = cur.child[bit]
	}
	return 0, false
}

func (r *ccittBitReader) decodeRun(tree *huffNode) (int, bool, bool) {
	total := 0
	for {
		val, ok := r.decodeTree(tree)
		if !ok {
			return 0, false, false
		}
		if val == ccittCodeEOL {
			return 0, true, true
		}
		total += val
		if val < 64 {
			return total, false, true
		}
	}
}

func decodeCCITTFax(raw []byte, parms Dict, budget *budgetTracker) ([]byte, error) {
	wTree, bTree, mTree := getCCITTTrees()

	k := int64(0)
	cols := int64(1728)
	rows := int64(0)
	encodedByteAlign := false
	endOfLine := false
	endOfBlock := true
	blackIs1 := false

	if parms != nil {
		if v, ok := parms.GetInt("K"); ok {
			k = v
		}
		if v, ok := parms.GetInt("Columns"); ok && v > 0 {
			cols = v
		}
		if v, ok := parms.GetInt("Rows"); ok && v >= 0 {
			rows = v
		}
		if b, ok := AsBool(parms.Get("EncodedByteAlign")); ok {
			encodedByteAlign = b
		}
		if b, ok := AsBool(parms.Get("EndOfLine")); ok {
			endOfLine = b
		}
		if b, ok := AsBool(parms.Get("EndOfBlock")); ok {
			endOfBlock = b
		}
		if b, ok := AsBool(parms.Get("BlackIs1")); ok {
			blackIs1 = b
		}
	}

	const maxCCITTColumns = 1 << 18 // 262,144 pixels per scanline
	if cols <= 0 || cols > maxCCITTColumns {
		return nil, fmt.Errorf("%w: invalid CCITTFax Columns=%d", ErrDecodeBudget, cols)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	maxOut := maxStreamBytesFor(budget)
	if cols*2 > maxOut {
		return nil, fmt.Errorf("%w: CCITTFax scanline buffers exceed %d bytes", ErrDecodeBudget, maxOut)
	}
	if budget != nil {
		if err := budget.checkAlloc(cols * 2); err != nil {
			return nil, err
		}
	}

	width := int(cols)
	br := newCCITTBitReader(raw)

	// Reference line holds white=0, black=1 pixel values (one per column).
	refLine := make([]byte, width)
	curLine := make([]byte, width)
	var out []byte
	rowCount := 0

	appendRow := func(pixels []byte) error {
		rowBuf := make([]byte, (width+7)/8)
		for x := 0; x < width; x++ {
			isBlack := pixels[x] != 0
			var bit byte
			if blackIs1 {
				if isBlack {
					bit = 1
				}
			} else {
				// Default PDF CCITT: BlackIs1=false means white=1, black=0.
				if !isBlack {
					bit = 1
				}
			}
			if bit != 0 {
				rowBuf[x>>3] |= 1 << uint(7-(x&7))
			}
		}
		out = append(out, rowBuf...)
		if err := checkStreamOutLimit(budget, int64(len(out)), maxOut, "CCITTFax"); err != nil {
			return err
		}
		copy(refLine, pixels)
		rowCount++
		return nil
	}

	decode1DRow := func() (eof bool, err error) {
		clear(curLine)
		x := 0
		color := byte(0) // 0=white, 1=black
		for x < width {
			tree := wTree
			if color != 0 {
				tree = bTree
			}
			runLen, isEOL, ok := br.decodeRun(tree)
			if !ok {
				if x == 0 {
					return true, nil
				}
				break
			}
			if isEOL {
				if x == 0 {
					continue
				}
				break
			}
			end := x + runLen
			if end > width {
				end = width
			}
			if color != 0 {
				for i := x; i < end; i++ {
					curLine[i] = 1
				}
			}
			x = end
			color ^= 1
		}
		return false, appendRow(curLine)
	}

	decode2DRow := func() (eof bool, err error) {
		clear(curLine)
		a0 := -1
		color := byte(0) // 0=white, 1=black

		for {
			curPos := a0
			if curPos < 0 {
				curPos = 0
			}
			if curPos >= width {
				break
			}

			mode, ok := br.decodeTree(mTree)
			if !ok {
				if a0 < 0 {
					return true, nil
				}
				break
			}
			if mode == ccittCodeEOL {
				if a0 < 0 {
					// Check for Group 4 EOFB (two consecutive EOLs).
					if k < 0 && endOfBlock {
						nextMode, ok2 := br.decodeTree(mTree)
						if ok2 && nextMode == ccittCodeEOL {
							return true, nil
						}
						return true, nil
					}
					continue
				}
				break
			}

			findB1 := func() int {
				start := a0 + 1
				if a0 < 0 {
					if width > 0 && refLine[0] != color {
						return 0
					}
					start = 1
				}
				for p := start; p < width; p++ {
					prev := byte(0)
					if p > 0 {
						prev = refLine[p-1]
					}
					if refLine[p] != prev && refLine[p] != color {
						return p
					}
				}
				return width
			}

			findB2 := func(b1 int) int {
				if b1 >= width {
					return width
				}
				c := refLine[b1]
				p := b1 + 1
				for p < width && refLine[p] == c {
					p++
				}
				return p
			}

			fillSpan := func(from, to int, val byte) {
				if from < 0 {
					from = 0
				}
				if to > width {
					to = width
				}
				if val != 0 {
					for i := from; i < to; i++ {
						curLine[i] = 1
					}
				}
			}

			switch mode {
			case ccittModePass:
				b1 := findB1()
				b2 := findB2(b1)
				fillSpan(curPos, b2, color)
				a0 = b2
				if a0 >= width {
					goto doneRow
				}

			case ccittModeHorz:
				t1 := wTree
				t2 := bTree
				if color != 0 {
					t1, t2 = bTree, wTree
				}
				r1, eol1, ok1 := br.decodeRun(t1)
				if !ok1 || eol1 {
					goto doneRow
				}
				r2, eol2, ok2 := br.decodeRun(t2)
				if !ok2 || eol2 {
					r2 = 0
				}
				fillSpan(curPos, curPos+r1, color)
				p2 := curPos + r1
				fillSpan(p2, p2+r2, color^1)
				a0 = p2 + r2
				if a0 >= width {
					goto doneRow
				}

			default:
				offset := 0
				switch mode {
				case ccittModeV0:
					offset = 0
				case ccittModeVR1:
					offset = 1
				case ccittModeVR2:
					offset = 2
				case ccittModeVR3:
					offset = 3
				case ccittModeVL1:
					offset = -1
				case ccittModeVL2:
					offset = -2
				case ccittModeVL3:
					offset = -3
				}
				b1 := findB1()
				a1 := b1 + offset
				if a1 < curPos {
					a1 = curPos
				}
				if a1 > width {
					a1 = width
				}
				fillSpan(curPos, a1, color)
				a0 = a1
				color ^= 1
				if a0 >= width {
					goto doneRow
				}
			}
		}

	doneRow:
		return false, appendRow(curLine)
	}

	const maxUnboundedRows = 200_000
	rowLimit := int(rows)
	if rowLimit <= 0 {
		rowLimit = maxUnboundedRows
	}

	skipLeadingEOLs := func() (hitEOF bool) {
		eolCount := 0
		for !br.eof() {
			if encodedByteAlign {
				br.alignByte()
			}
			savedPos := br.bitPos
			zeros := 0
			for {
				bit, ok := br.readBit()
				if !ok {
					br.bitPos = savedPos
					return eolCount > 0
				}
				if bit == 0 {
					zeros++
					continue
				}
				break
			}
			if zeros >= 11 {
				eolCount++
				if endOfBlock && eolCount >= 6 {
					return true
				}
				continue
			}
			br.bitPos = savedPos
			return false
		}
		return false
	}

	for rowCount < rowLimit && !br.eof() {
		if encodedByteAlign && rowCount > 0 {
			br.alignByte()
		}
		var isEOF bool
		var err error
		if k < 0 {
			if endOfLine && skipLeadingEOLs() {
				break
			}
			isEOF, err = decode2DRow()
		} else if k == 0 {
			if endOfLine && skipLeadingEOLs() {
				break
			}
			isEOF, err = decode1DRow()
		} else {
			// Group 3 2D: skip any leading EOL / fill-zeros (11+ zeros followed by 1), then read 1-bit 1D/2D tag.
			isEOF = skipLeadingEOLs()
			if !isEOF {
				tag, ok := br.readBit()
				if !ok {
					break
				}
				if tag == 1 {
					isEOF, err = decode1DRow()
				} else {
					isEOF, err = decode2DRow()
				}
			}
		}
		if err != nil {
			return nil, err
		}
		if isEOF {
			break
		}
	}

	if budget != nil && len(out) > 0 {
		if err := budget.reserveStreamBytes(int64(len(out))); err != nil {
			return nil, err
		}
	}
	return out, nil
}
