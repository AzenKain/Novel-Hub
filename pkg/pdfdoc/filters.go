package pdfdoc

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"novelhub/pkg/jbig2"
)

var (
	flateReaderPool = sync.Pool{
		New: func() any { return flate.NewReader(nil) },
	}
	zlibReaderPool sync.Pool
	lzwSingleBytes [256][1]byte
)

func init() {
	for i := 0; i < 256; i++ {
		lzwSingleBytes[i][0] = byte(i)
	}
}

func openZlibReader(data []byte) (io.ReadCloser, error) {
	if pooled := zlibReaderPool.Get(); pooled != nil {
		zr := pooled.(io.ReadCloser)
		if err := zr.(zlib.Resetter).Reset(bytes.NewReader(data), nil); err == nil {
			return zr, nil
		}
		_ = zr.Close()
	}
	return zlib.NewReader(bytes.NewReader(data))
}

func putZlibReader(zr io.ReadCloser) {
	if zr != nil {
		_ = zr.Close()
		zlibReaderPool.Put(zr)
	}
}

const maxFilterChainDepth = 8

func decodeFilters(raw []byte, dict Dict, budget *budgetTracker) ([]byte, error) {
	return decodeFiltersWithRows(raw, dict, budget, 0)
}

func decodeFiltersWithRows(raw []byte, dict Dict, budget *budgetTracker, rows int64) ([]byte, error) {
	return decodeFiltersWithOptions(raw, dict, budget, rows, nil)
}

func decodeFiltersWithOptions(raw []byte, dict Dict, budget *budgetTracker, rows int64, resolve func(Object) Object) ([]byte, error) {
	filters, parms := extractFilterPipeline(dict)
	if len(filters) == 0 {
		return raw, nil
	}
	if len(filters) > maxFilterChainDepth {
		return nil, fmt.Errorf("%w: filter chain depth %d exceeds limit %d", ErrDecodeBudget, len(filters), maxFilterChainDepth)
	}

	cur := raw
	for i, name := range filters {
		var p Dict
		if i < len(parms) {
			p = parms[i]
		}
		var err error
		switch strings.TrimPrefix(name, "/") {
		case "FlateDecode", "Fl":
			cur, err = decodeFlateWithRows(cur, p, budget, rows)
		case "ASCIIHexDecode", "AHx":
			cur, err = decodeASCIIHex(cur, budget)
		case "ASCII85Decode", "A85":
			cur, err = decodeASCII85(cur, budget)
		case "RunLengthDecode", "RL":
			cur, err = decodeRunLength(cur, budget)
		case "LZWDecode", "LZW":
			cur, err = decodeLZWWithRows(cur, p, budget, rows)
		case "CCITTFaxDecode", "CCF":
			cur, err = decodeCCITTFax(cur, p, budget)
		case "JBIG2Decode":
			cur, err = decodeJBIG2(cur, p, budget, resolve)
		case "Crypt":
			// Crypt filter decryption is handled at securityHandler / object load time.
		case "DCTDecode", "DCT", "JPXDecode":
			// Preceding filters (e.g. ASCII85Decode/FlateDecode) have already decoded cur;
			// return the JPEG / JPEG2000 codestream directly.
			return cur, nil
		default:
			return nil, fmt.Errorf("unsupported PDF filter %q", name)
		}
		if err != nil {
			return nil, err
		}
	}
	return cur, nil
}

func decodeJBIG2(raw []byte, params Dict, budget *budgetTracker, resolve func(Object) Object) ([]byte, error) {
	var globalsBytes []byte
	if params != nil {
		gObj := params.Get("JBIG2Globals")
		if gObj != nil && resolve != nil {
			gObj = resolve(gObj)
		}
		if gStm, ok := AsStream(gObj); ok && gStm != nil && gStm.Dict != nil {
			gDict := gStm.Dict
			if resolve != nil {
				if fObj := gDict.Get("Filter"); fObj != nil {
					if rf := resolve(fObj); rf != nil {
						gDict = gDict.Clone()
						gDict["Filter"] = rf
					}
				}
			}
			gFilters, _ := extractFilterPipeline(gDict)
			safeGlobals := true
			for _, gf := range gFilters {
				switch strings.TrimPrefix(gf, "/") {
				case "JBIG2Decode", "DCTDecode", "DCT", "JPXDecode", "CCITTFaxDecode", "CCF":
					safeGlobals = false
				}
			}
			if safeGlobals {
				if decGlobals, err := decodeFiltersWithOptions(gStm.Raw, gDict, budget, 0, nil); err == nil {
					globalsBytes = decGlobals
				}
			}
		}
	}
	lims := jbig2.DefaultLimits()
	if budget != nil && budget.limits.MaxImagePixels > 0 {
		lims.MaxImagePixels = budget.limits.MaxImagePixels
	}
	dec, err := jbig2.NewDecoderEmbeddedWithOptions(bytes.NewReader(raw), globalsBytes, lims)
	if err != nil {
		return nil, err
	}
	pp, err := dec.DecodePacked()
	if err != nil {
		return nil, err
	}
	if budget != nil {
		if err := budget.checkImagePixels(int64(pp.Width), int64(pp.Height)); err != nil {
			return nil, err
		}
	}
	maxOut := maxStreamBytesFor(budget)
	if err := checkStreamOutLimit(budget, int64(len(pp.Data)), maxOut, "JBIG2Decode"); err != nil {
		return nil, err
	}
	if budget != nil {
		if err := budget.reserveStreamBytes(int64(len(pp.Data))); err != nil {
			return nil, err
		}
	}
	// Invert bit polarity: JBIG2 PackedPage uses ink=1/paper=0; PDF 1-bpc samples use 0=black/1=white.
	out := make([]byte, len(pp.Data))
	for i, b := range pp.Data {
		out[i] = b ^ 0xFF
	}
	return out, nil
}

func extractFilterPipeline(dict Dict) ([]string, []Dict) {
	if dict == nil {
		return nil, nil
	}
	var filters []string
	switch f := dict.Get("Filter").(type) {
	case Name:
		filters = []string{string(f)}
	case Array:
		for _, item := range f {
			if n, ok := AsName(item); ok {
				filters = append(filters, n)
			}
		}
	}
	if len(filters) == 0 {
		return nil, nil
	}

	var parms []Dict
	switch dp := dict.Get("DecodeParms").(type) {
	case Dict:
		parms = []Dict{dp}
	case Array:
		for _, item := range dp {
			d, _ := AsDict(item)
			parms = append(parms, d)
		}
	}
	return filters, parms
}

func maxStreamBytesFor(budget *budgetTracker) int64 {
	if budget != nil {
		return budget.limits.MaxStreamDecodeBytes
	}
	return DefaultLimits().MaxStreamDecodeBytes
}

func checkStreamOutLimit(budget *budgetTracker, curLen, maxOut int64, label string) error {
	if curLen <= maxOut {
		return nil
	}
	if budget != nil {
		_ = budget.reserveStreamBytes(maxOut)
	}
	return fmt.Errorf("%w: %s exceeded %d bytes", ErrDecodeBudget, label, maxOut)
}

func readLimited(r io.Reader, budget *budgetTracker) ([]byte, error) {
	maxBytes := maxStreamBytesFor(budget)
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if err := checkStreamOutLimit(budget, int64(len(data)), maxBytes, "decompressed stream"); err != nil {
		return nil, err
	}
	if budget != nil {
		if err := budget.reserveStreamBytes(int64(len(data))); err != nil {
			return nil, err
		}
	}
	return data, nil
}

func readLimitedTolerant(r io.Reader, budget *budgetTracker) ([]byte, error) {
	maxBytes := maxStreamBytesFor(budget)
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	if errors.Is(err, io.ErrUnexpectedEOF) && len(data) == 0 {
		return nil, err
	}
	if err := checkStreamOutLimit(budget, int64(len(data)), maxBytes, "decompressed stream"); err != nil {
		return nil, err
	}
	if budget != nil {
		if err := budget.reserveStreamBytes(int64(len(data))); err != nil {
			return nil, err
		}
	}
	return data, nil
}

func decodeFlate(raw []byte, parms Dict, budget *budgetTracker) ([]byte, error) {
	return decodeFlateWithRows(raw, parms, budget, 0)
}

func decodeFlateWithRows(raw []byte, parms Dict, budget *budgetTracker, rows int64) ([]byte, error) {
	zr, err := openZlibReader(raw)
	var out []byte
	if err == nil {
		out, err = readLimitedTolerant(zr, budget)
		putZlibReader(zr)
	}
	if err != nil && !errors.Is(err, ErrDecodeBudget) {
		if trimmed := bytes.TrimLeft(raw, " \t\r\n"); len(trimmed) > 0 && len(trimmed) < len(raw) {
			if zr2, zerr := openZlibReader(trimmed); zerr == nil {
				out2, rerr := readLimitedTolerant(zr2, budget)
				putZlibReader(zr2)
				if rerr == nil {
					return applyPredictor(out2, parms, budget)
				}
				if errors.Is(rerr, ErrDecodeBudget) {
					return nil, rerr
				}
			}
			raw = trimmed
		}
		// Handle zlib streams whose trailing Adler-32 checksum is missing/corrupt by stripping the 2-byte zlib header first.
		var rawOut []byte
		rawErr := err
		if len(raw) >= 2 && (raw[0]&0x0F) == 8 && (int(raw[0])*256+int(raw[1]))%31 == 0 {
			if (raw[1] & 0x20) != 0 {
				return nil, fmt.Errorf("flate decode: unsupported zlib FDICT preset dictionary")
			}
			fr := flateReaderPool.Get().(io.ReadCloser)
			_ = fr.(flate.Resetter).Reset(bytes.NewReader(raw[2:]), nil)
			rawOut, rawErr = readLimitedTolerant(fr, budget)
			_ = fr.Close()
			flateReaderPool.Put(fr)
		}
		if rawErr != nil && !errors.Is(rawErr, ErrDecodeBudget) {
			fr := flateReaderPool.Get().(io.ReadCloser)
			_ = fr.(flate.Resetter).Reset(bytes.NewReader(raw), nil)
			rawOut, rawErr = readLimitedTolerant(fr, budget)
			_ = fr.Close()
			flateReaderPool.Put(fr)
		}
		if rawErr != nil {
			if errors.Is(rawErr, ErrDecodeBudget) {
				return nil, rawErr
			}
			return nil, fmt.Errorf("flate decode: %w", err)
		}
		out = rawOut
	}
	if err != nil && errors.Is(err, ErrDecodeBudget) {
		return nil, err
	}
	return applyPredictorWithRows(out, parms, budget, rows)
}

func applyPredictor(data []byte, parms Dict, budget *budgetTracker) ([]byte, error) {
	return applyPredictorWithRows(data, parms, budget, 0)
}

func applyPredictorWithRows(data []byte, parms Dict, budget *budgetTracker, rows int64) ([]byte, error) {
	if parms == nil {
		return data, nil
	}
	pred, ok := parms.GetInt("Predictor")
	if !ok || pred <= 1 {
		return data, nil
	}

	cols := int64(1)
	if c, ok := parms.GetInt("Columns"); ok && c > 0 {
		cols = c
	}
	colors := int64(1)
	if c, ok := parms.GetInt("Colors"); ok && c > 0 {
		colors = c
	}
	bpc := int64(8)
	if b, ok := parms.GetInt("BitsPerComponent"); ok && b > 0 {
		bpc = b
	}
	if cols <= 0 || colors <= 0 || colors > 255 || (bpc != 1 && bpc != 2 && bpc != 4 && bpc != 8 && bpc != 16) {
		return nil, fmt.Errorf("invalid predictor parameters cols=%d colors=%d bpc=%d", cols, colors, bpc)
	}
	if cols > (1<<28)/(colors*bpc) {
		return nil, fmt.Errorf("%w: predictor row width overflow", ErrDecodeBudget)
	}
	maxAlloc := DefaultLimits().MaxStreamDecodeBytes
	if budget != nil {
		maxAlloc = budget.limits.MaxStreamDecodeBytes
	}
	rowBytes64 := (cols*colors*bpc + 7) / 8
	if rowBytes64 > maxAlloc {
		return nil, fmt.Errorf("%w: allocation size %d exceeds limit %d", ErrDecodeBudget, rowBytes64, maxAlloc)
	}
	if budget != nil {
		if err := budget.checkAlloc(rowBytes64); err != nil {
			return nil, err
		}
	}

	if pred == 2 {
		if bpc < 8 {
			// Sub-byte TIFF predictor unpacks one byte per sample (cols*colors); bound before allocation.
			sampleBytes := cols * colors
			if sampleBytes > maxAlloc {
				return nil, fmt.Errorf("%w: predictor sample buffer %d exceeds limit %d", ErrDecodeBudget, sampleBytes, maxAlloc)
			}
			if budget != nil {
				if err := budget.checkAlloc(sampleBytes); err != nil {
					return nil, err
				}
			}
		}
		return applyTIFFPredictor2(data, int(cols), int(colors), int(bpc)), nil
	}
	if pred >= 10 && pred <= 15 {
		return applyPNGPredictorWithRows(data, int(cols), int(colors), int(bpc), budget, rows)
	}
	return data, nil
}

func applyTIFFPredictor2(data []byte, cols, colors, bpc int) []byte {
	if cols <= 0 || colors <= 0 {
		return data
	}
	rowBytes := (cols*colors*bpc + 7) / 8
	if rowBytes <= 0 {
		return data
	}
	out := append([]byte(nil), data...)
	switch bpc {
	case 8:
		for rowStart := 0; rowStart < len(out); rowStart += rowBytes {
			rowEnd := rowStart + rowBytes
			if rowEnd > len(out) {
				rowEnd = len(out)
			}
			for i := colors; rowStart+i < rowEnd; i++ {
				out[rowStart+i] += out[rowStart+i-colors]
			}
		}
	case 16:
		for rowStart := 0; rowStart < len(out); rowStart += rowBytes {
			rowEnd := rowStart + rowBytes
			if rowEnd > len(out) {
				rowEnd = len(out)
			}
			availSamples := (rowEnd - rowStart) / 2
			for s := colors; s < availSamples; s++ {
				curOff := rowStart + s*2
				prevOff := rowStart + (s-colors)*2
				cur := uint16(out[curOff])<<8 | uint16(out[curOff+1])
				prev := uint16(out[prevOff])<<8 | uint16(out[prevOff+1])
				sum := cur + prev
				out[curOff] = byte(sum >> 8)
				out[curOff+1] = byte(sum)
			}
		}
	case 1, 2, 4:
		mask := byte((1 << bpc) - 1)
		rowSamples := cols * colors
		samples := make([]byte, rowSamples)
		for rowStart := 0; rowStart < len(out); rowStart += rowBytes {
			rowEnd := rowStart + rowBytes
			if rowEnd > len(out) {
				rowEnd = len(out)
			}
			curBytes := rowEnd - rowStart
			availSamples := (curBytes * 8) / bpc
			if availSamples > rowSamples {
				availSamples = rowSamples
			}
			bitPos := 0
			for s := 0; s < availSamples; s++ {
				b := out[rowStart+(bitPos>>3)]
				shift := 8 - bpc - (bitPos & 7)
				samples[s] = byte(b>>uint(shift)) & mask
				bitPos += bpc
			}
			for s := colors; s < availSamples; s++ {
				samples[s] = (samples[s] + samples[s-colors]) & mask
			}
			for i := 0; i < curBytes; i++ {
				out[rowStart+i] = 0
			}
			bitPos = 0
			for s := 0; s < availSamples; s++ {
				shift := 8 - bpc - (bitPos & 7)
				out[rowStart+(bitPos>>3)] |= (samples[s] & mask) << uint(shift)
				bitPos += bpc
			}
		}
	}
	return out
}

func applyPNGPredictor(data []byte, cols, colors, bpc int, budget *budgetTracker) ([]byte, error) {
	return applyPNGPredictorWithRows(data, cols, colors, bpc, budget, 0)
}

func applyPNGPredictorWithRows(data []byte, cols, colors, bpc int, budget *budgetTracker, rows int64) ([]byte, error) {
	rowBytes64 := (int64(cols)*int64(colors)*int64(bpc) + 7) / 8
	if rowBytes64 <= 0 {
		return data, nil
	}
	if rows > 0 && int64(len(data)) == rows*rowBytes64 {
		// Producer declared PNG predictor in /DecodeParms without emitting per-row filter tags.
		return data, nil
	}
	maxOut := DefaultLimits().MaxStreamDecodeBytes
	if budget != nil {
		if err := budget.checkAlloc(rowBytes64); err != nil {
			return nil, err
		}
		maxOut = budget.limits.MaxStreamDecodeBytes
	}
	rowBytes := int(rowBytes64)
	bpp := (colors*bpc + 7) / 8
	if bpp < 1 {
		bpp = 1
	}

	stride := rowBytes + 1
	if rows <= 0 && rowBytes > 0 && len(data)%rowBytes == 0 && len(data)%stride != 0 {
		for off := 0; off < len(data); off += stride {
			if data[off] > 4 {
				return data, nil
			}
		}
	}
	numRows := (len(data) + stride - 1) / stride
	estOut := int64(numRows) * int64(rowBytes)
	if estOut > maxOut {
		return nil, fmt.Errorf("%w: PNG predictor output %d > %d", ErrDecodeBudget, estOut, maxOut)
	}
	out := make([]byte, 0, int(estOut))
	prevRow := make([]byte, rowBytes)

	for offset := 0; offset < len(data); offset += stride {
		end := offset + stride
		if end > len(data) {
			end = len(data)
		}
		if end-offset < 2 {
			break
		}
		filterByte := data[offset]
		src := data[offset+1 : end]
		base := len(out)
		out = out[:base+len(src)]
		curRow := out[base:]

		switch filterByte {
		case 0: // None
			copy(curRow, src)
		case 1: // Sub
			for i := 0; i < len(src); i++ {
				var left byte
				if i >= bpp {
					left = curRow[i-bpp]
				}
				curRow[i] = src[i] + left
			}
		case 2: // Up
			for i := 0; i < len(src); i++ {
				var up byte
				if i < len(prevRow) {
					up = prevRow[i]
				}
				curRow[i] = src[i] + up
			}
		case 3: // Average
			for i := 0; i < len(src); i++ {
				var left, up byte
				if i >= bpp {
					left = curRow[i-bpp]
				}
				if i < len(prevRow) {
					up = prevRow[i]
				}
				curRow[i] = src[i] + byte((int(left)+int(up))/2)
			}
		case 4: // Paeth
			for i := 0; i < len(src); i++ {
				var left, up, upLeft byte
				if i >= bpp {
					left = curRow[i-bpp]
				}
				if i < len(prevRow) {
					up = prevRow[i]
				}
				if i >= bpp && i-bpp < len(prevRow) {
					upLeft = prevRow[i-bpp]
				}
				curRow[i] = src[i] + paethPredictor(left, up, upLeft)
			}
		default:
			copy(curRow, src)
		}
		if len(curRow) == len(prevRow) {
			prevRow = curRow
		} else {
			prevRow = append(prevRow[:0], curRow...)
		}
	}
	return out, nil
}

func paethPredictor(a, b, c byte) byte {
	ia, ib, ic := int(a), int(b), int(c)
	p := ia + ib - ic
	pa := absInt(p - ia)
	pb := absInt(p - ib)
	pc := absInt(p - ic)
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func decodeASCIIHex(raw []byte, budget *budgetTracker) ([]byte, error) {
	maxOut := DefaultLimits().MaxStreamDecodeBytes
	if budget != nil {
		maxOut = budget.limits.MaxStreamDecodeBytes
	}
	capHint := len(raw) / 2
	if int64(capHint) > maxOut {
		capHint = int(maxOut)
	}
	out := make([]byte, 0, capHint)
	var high byte
	hasHigh := false
	for _, c := range raw {
		if c == '>' {
			break
		}
		if isPDFWhitespace(c) {
			continue
		}
		n, ok := hexNibble(c)
		if !ok {
			return nil, fmt.Errorf("invalid ASCIIHex character %q", c)
		}
		if !hasHigh {
			high = n
			hasHigh = true
		} else {
			out = append(out, (high<<4)|n)
			hasHigh = false
			if err := checkStreamOutLimit(budget, int64(len(out)), maxOut, "ASCIIHex"); err != nil {
				return nil, err
			}
		}
	}
	if hasHigh {
		out = append(out, high<<4)
		if err := checkStreamOutLimit(budget, int64(len(out)), maxOut, "ASCIIHex"); err != nil {
			return nil, err
		}
	}
	if budget != nil {
		if err := budget.reserveStreamBytes(int64(len(out))); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func decodeASCII85(raw []byte, budget *budgetTracker) ([]byte, error) {
	maxOut := maxStreamBytesFor(budget)
	start := 0
	for start < len(raw) && isPDFWhitespace(raw[start]) {
		start++
	}
	if start+1 < len(raw) && raw[start] == '<' && raw[start+1] == '~' {
		start += 2
	}
	capHint := len(raw) - start
	if int64(capHint) > maxOut {
		capHint = int(maxOut)
	}
	if capHint < 0 {
		capHint = 0
	}
	out := make([]byte, 0, capHint)
	var group [5]uint64
	count := 0

	for i := start; i < len(raw); i++ {
		c := raw[i]
		if isPDFWhitespace(c) {
			continue
		}
		if c == '~' {
			// Skip whitespace after '~' and accept '~> ' or bare trailing '~' at EOF.
			j := i + 1
			for j < len(raw) && isPDFWhitespace(raw[j]) {
				j++
			}
			if j < len(raw) && raw[j] != '>' {
				return nil, fmt.Errorf("malformed ASCII85 EOD marker")
			}
			break
		}
		if c == 'z' {
			if count != 0 {
				return nil, fmt.Errorf("ASCII85 'z' inside partial tuple")
			}
			out = append(out, 0, 0, 0, 0)
			if err := checkStreamOutLimit(budget, int64(len(out)), maxOut, "ASCII85"); err != nil {
				return nil, err
			}
			continue
		}
		if c < '!' || c > 'u' {
			return nil, fmt.Errorf("invalid ASCII85 character %q", c)
		}
		group[count] = uint64(c - '!')
		count++
		if count == 5 {
			val := (((group[0]*85+group[1])*85+group[2])*85+group[3])*85 + group[4]
			if val > 0xFFFFFFFF {
				return nil, fmt.Errorf("ASCII85 tuple overflow")
			}
			out = append(out, byte(val>>24), byte(val>>16), byte(val>>8), byte(val))
			if err := checkStreamOutLimit(budget, int64(len(out)), maxOut, "ASCII85"); err != nil {
				return nil, err
			}
			count = 0
		}
	}
	if count == 1 {
		return nil, fmt.Errorf("invalid ASCII85 single-byte trailing tuple")
	}
	if count >= 2 {
		for i := count; i < 5; i++ {
			group[i] = 84 // 'u' padding
		}
		val := (((group[0]*85+group[1])*85+group[2])*85+group[3])*85 + group[4]
		if val > 0xFFFFFFFF {
			return nil, fmt.Errorf("ASCII85 trailing tuple overflow")
		}
		for k := 0; k < count-1; k++ {
			out = append(out, byte(val>>(24-8*k)))
		}
		if err := checkStreamOutLimit(budget, int64(len(out)), maxOut, "ASCII85"); err != nil {
			return nil, err
		}
	}
	if budget != nil {
		if err := budget.reserveStreamBytes(int64(len(out))); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func decodeRunLength(raw []byte, budget *budgetTracker) ([]byte, error) {
	maxOut := maxStreamBytesFor(budget)
	var out []byte
	for i := 0; i < len(raw); {
		length := raw[i]
		i++
		if length == 128 {
			break // EOD
		}
		if length < 128 {
			n := int(length) + 1
			if i+n > len(raw) {
				n = len(raw) - i
			}
			out = append(out, raw[i:i+n]...)
			i += n
		} else {
			if i >= len(raw) {
				break
			}
			n := 257 - int(length)
			b := raw[i]
			i++
			for k := 0; k < n; k++ {
				out = append(out, b)
			}
		}
		if err := checkStreamOutLimit(budget, int64(len(out)), maxOut, "RunLength"); err != nil {
			return nil, err
		}
	}
	if budget != nil {
		if err := budget.reserveStreamBytes(int64(len(out))); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func decodeLZW(raw []byte, parms Dict, budget *budgetTracker) ([]byte, error) {
	return decodeLZWWithRows(raw, parms, budget, 0)
}

func decodeLZWWithRows(raw []byte, parms Dict, budget *budgetTracker, rows int64) ([]byte, error) {
	earlyChange := 1
	if parms != nil {
		if ec, ok := parms.GetInt("EarlyChange"); ok {
			earlyChange = int(ec)
		} else if ecBool, ok := AsBool(parms.Get("EarlyChange")); ok {
			if ecBool {
				earlyChange = 1
			} else {
				earlyChange = 0
			}
		}
	}

	const (
		clearCode = 256
		eodCode   = 257
		maxTable  = 4096
	)

	table := make([][]byte, maxTable)
	resetTable := func() int {
		for i := 0; i < 256; i++ {
			table[i] = lzwSingleBytes[i][:]
		}
		for i := 256; i < maxTable; i++ {
			table[i] = nil
		}
		return 258
	}

	nextCode := resetTable()
	bitWidth := 9
	byteIdx := 0
	var bitBuf uint64
	bitsInBuf := 0

	readCode := func(width int) (int, bool) {
		for bitsInBuf < width && byteIdx < len(raw) {
			bitBuf = (bitBuf << 8) | uint64(raw[byteIdx])
			byteIdx++
			bitsInBuf += 8
		}
		if bitsInBuf < width {
			return 0, false
		}
		val := int((bitBuf >> (bitsInBuf - width)) & ((1 << width) - 1))
		bitsInBuf -= width
		return val, true
	}

	maxOut := maxStreamBytesFor(budget)
	out := make([]byte, 0, len(raw)*2)
	var prev []byte

	for {
		code, ok := readCode(bitWidth)
		if !ok {
			break
		}
		if code == eodCode {
			break
		}
		if code == clearCode {
			nextCode = resetTable()
			bitWidth = 9
			prev = nil
			continue
		}

		var entry []byte
		if code < nextCode && table[code] != nil {
			entry = table[code]
		} else if code == nextCode && len(prev) > 0 {
			entry = make([]byte, len(prev)+1)
			copy(entry, prev)
			entry[len(prev)] = prev[0]
		} else {
			return nil, fmt.Errorf("invalid LZW code %d (nextCode=%d)", code, nextCode)
		}

		out = append(out, entry...)
		if err := checkStreamOutLimit(budget, int64(len(out)), maxOut, "LZW"); err != nil {
			return nil, err
		}

		if len(prev) > 0 && nextCode < maxTable {
			newEntry := make([]byte, len(prev)+1)
			copy(newEntry, prev)
			newEntry[len(prev)] = entry[0]
			table[nextCode] = newEntry
			nextCode++

			threshold := (1 << bitWidth) - earlyChange
			if nextCode >= threshold && bitWidth < 12 {
				bitWidth++
			}
		}
		prev = entry
	}

	if budget != nil {
		if err := budget.reserveStreamBytes(int64(len(out))); err != nil {
			return nil, err
		}
	}
	return applyPredictorWithRows(out, parms, budget, rows)
}
