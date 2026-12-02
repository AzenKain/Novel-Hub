package mobi

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/bits"
)

const (
	compressionNone    = 1
	compressionPalmDOC = 2
	compressionHuff    = 17480 // 'DH'
)

type huffDecoder struct {
	dict1     [256]uint32
	mincode   [33]uint32
	maxcode   [33]uint32
	cdicRecs  [][]byte
	codeLen   uint32
	entries   []cdicEntry
}

type cdicEntry struct {
	slice []byte
	term  bool
}

func newHuffDecoder(records [][]byte, huffOffset, huffCount int) (*huffDecoder, error) {
	if huffOffset <= 0 || huffCount < 2 || huffOffset+huffCount > len(records) {
		return nil, fmt.Errorf("invalid HUFF/CDIC record range [%d..%d]", huffOffset, huffOffset+huffCount)
	}
	huffRec := records[huffOffset]
	if len(huffRec) < 24 || string(huffRec[:4]) != "HUFF" {
		return nil, fmt.Errorf("invalid HUFF magic header")
	}

	off1 := int(binary.BigEndian.Uint32(huffRec[16:20]))
	off2 := int(binary.BigEndian.Uint32(huffRec[20:24]))
	if off1 < 0 || off1+256*4 > len(huffRec) || off2 < 0 || off2+64*4 > len(huffRec) {
		return nil, fmt.Errorf("truncated HUFF dictionary tables")
	}

	dec := &huffDecoder{}
	for i := 0; i < 256; i++ {
		dec.dict1[i] = binary.BigEndian.Uint32(huffRec[off1+i*4 : off1+i*4+4])
	}
	for i := 1; i < 33; i++ {
		base := off2 + (i-1)*8
		minc := binary.BigEndian.Uint32(huffRec[base : base+4])
		maxc := binary.BigEndian.Uint32(huffRec[base+4 : base+8])
		shift := uint(32 - i)
		dec.mincode[i] = minc << shift
		dec.maxcode[i] = ((maxc + 1) << shift) - 1
	}

	for rIdx := 1; rIdx < huffCount; rIdx++ {
		cdic := records[huffOffset+rIdx]
		if len(cdic) < 16 || string(cdic[:4]) != "CDIC" {
			return nil, fmt.Errorf("invalid CDIC header at record %d", huffOffset+rIdx)
		}
		if rIdx == 1 {
			codeLen := binary.BigEndian.Uint32(cdic[12:16])
			if codeLen == 0 || codeLen > 16 {
				return nil, fmt.Errorf("invalid CDIC code length %d", codeLen)
			}
			dec.codeLen = codeLen
		}
		numPhrases := int(binary.BigEndian.Uint32(cdic[8:12]))
		sliceSize := 1 << dec.codeLen
		if numPhrases < 0 {
			numPhrases = 0
		}
		// Parse phrase pointers for this CDIC record chunk.
		perRecord := sliceSize
		remaining := numPhrases - len(dec.entries)
		if remaining < perRecord {
			perRecord = remaining
		}
		for i := 0; i < perRecord; i++ {
			offPos := 16 + i*2
			if offPos+2 > len(cdic) {
				break
			}
			entryOff := int(binary.BigEndian.Uint16(cdic[offPos : offPos+2]))
			if 16+entryOff+2 > len(cdic) {
				dec.entries = append(dec.entries, cdicEntry{})
				continue
			}
			blen := int(binary.BigEndian.Uint16(cdic[16+entryOff : 16+entryOff+2]))
			sliceLen := blen & 0x7fff
			term := (blen & 0x8000) != 0
			start := 16 + entryOff + 2
			end := start + sliceLen
			if end > len(cdic) {
				end = len(cdic)
			}
			dec.entries = append(dec.entries, cdicEntry{
				slice: cdic[start:end],
				term:  term,
			})
		}
	}
	return dec, nil
}

func (d *huffDecoder) decompress(data []byte) ([]byte, error) {
	var out bytes.Buffer
	out.Grow(len(data) * 2)
	if err := d.unpackBits(data, &out, 0); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (d *huffDecoder) unpackBits(data []byte, out *bytes.Buffer, depth int) error {
	if depth > 32 {
		return fmt.Errorf("exceeded maximum HUFF/CDIC recursion depth")
	}
	totalBits := len(data) * 8
	byteOff := 0
	var bitBuf uint64
	var avail uint

	fill := func() {
		for avail <= 56 && byteOff < len(data) {
			bitBuf |= uint64(data[byteOff]) << (56 - avail)
			byteOff++
			avail += 8
		}
	}

	bitPos := 0
	for bitPos < totalBits {
		fill()
		dw := uint32(bitBuf >> 32)
		top8 := dw >> 24
		v := d.dict1[top8]
		codeLen := int(v & 0x1f)
		term := (v & 0x80) != 0
		dictIdx := int(v >> 8)

		if !term {
			// Find actual code length using maxcode table (32-bit unsigned comparison).
			for codeLen < 32 && dw < d.mincode[codeLen] {
				codeLen++
			}
			if codeLen <= 0 || codeLen > 32 {
				return fmt.Errorf("invalid HUFF code length %d", codeLen)
			}
			maxC := d.maxcode[codeLen]
			shift := uint(32 - codeLen)
			dictIdx = int((maxC >> shift) - (dw >> shift))
		}
		if codeLen <= 0 {
			return fmt.Errorf("zero HUFF code length")
		}
		bitPos += codeLen
		if bitPos > totalBits {
			break
		}
		cl := uint(codeLen)
		if cl == 32 {
			bitBuf = 0
		} else {
			bitBuf <<= cl
		}
		if avail >= cl {
			avail -= cl
		} else {
			avail = 0
		}

		if dictIdx < 0 || dictIdx >= len(d.entries) {
			return fmt.Errorf("CDIC index %d out of range (%d)", dictIdx, len(d.entries))
		}
		entry := d.entries[dictIdx]
		if entry.term {
			out.Write(entry.slice)
		} else {
			if err := d.unpackBits(entry.slice, out, depth+1); err != nil {
				return err
			}
		}
	}
	_ = bits.Len32
	return nil
}

// trimMOBIRecordTrailing removes multibyte overlap and extra trailing metadata entries
// encoded per header ExtraDataFlags before PalmDOC/HUFF decompression.
func trimMOBIRecordTrailing(rec []byte, extraFlags uint32) []byte {
	if extraFlags == 0 || len(rec) == 0 {
		return rec
	}
	r := rec
	f := extraFlags >> 1
	for f != 0 {
		if f&1 != 0 && len(r) > 0 {
			n := int(trailingVarIntSize(r))
			if n > 0 && n <= len(r) {
				r = r[:len(r)-n]
			}
		}
		f >>= 1
	}
	if extraFlags&1 != 0 && len(r) > 0 {
		n := int(r[len(r)-1]&0x03) + 1
		if n > 0 && n <= len(r) {
			r = r[:len(r)-n]
		}
	}
	return r
}

func trailingVarIntSize(data []byte) uint32 {
	var size uint32
	bitpos := 0
	for i := len(data) - 1; i >= 0; i-- {
		v := data[i]
		size |= uint32(v&0x7f) << bitpos
		bitpos += 7
		if (v&0x80) != 0 || bitpos >= 28 {
			break
		}
	}
	return size
}

// parseFDSTFlows parses the KF8 Flow Data Section Table returning byte [start, end) spans
// inside the uncompressed text stream. Flow 0 is HTML; flows >= 1 are CSS/JS/SVG resources.
func parseFDSTFlows(records [][]byte, fdstIdx int) [][2]int {
	if fdstIdx <= 0 || fdstIdx >= len(records) {
		return nil
	}
	rec := records[fdstIdx]
	if len(rec) < 12 || string(rec[:4]) != "FDST" {
		return nil
	}
	secStart := int(binary.BigEndian.Uint32(rec[4:8]))
	numFlows := int(binary.BigEndian.Uint32(rec[8:12]))
	if secStart < 12 || numFlows <= 0 || secStart+numFlows*8 > len(rec) {
		return nil
	}
	flows := make([][2]int, 0, numFlows)
	for i := 0; i < numFlows; i++ {
		s := int(binary.BigEndian.Uint32(rec[secStart+i*8 : secStart+i*8+4]))
		e := int(binary.BigEndian.Uint32(rec[secStart+i*8+4 : secStart+i*8+8]))
		if s < 0 || e < s {
			flows = append(flows, [2]int{0, 0})
			continue
		}
		flows = append(flows, [2]int{s, e})
	}
	return flows
}
