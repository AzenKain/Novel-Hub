package worddoc

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
)

const (
	oaMaxDepth    = 12
	oaMaxRecords  = 200_000
	oaMaxBSE      = 10_000
	oaMaxDrawings = 8
	oaMaxPictures = 5_000
	oaMaxMetafile = 32 << 20

	oaRT_DGGContainer    = 0xF000
	oaRT_BStoreContainer = 0xF001
	oaRT_DGContainer     = 0xF002
	oaRT_SPGRContainer   = 0xF003
	oaRT_SPContainer     = 0xF004
	oaRT_FBSE            = 0xF007
	oaRT_FSP             = 0xF00A
	oaRT_FOPT            = 0xF00B
	oaRT_SecondaryFOPT   = 0xF121
	oaRT_TertiaryFOPT    = 0xF122
	oaRT_BlipEMF         = 0xF01A
	oaRT_BlipWMF         = 0xF01B
	oaRT_BlipPICT        = 0xF01C
	oaRT_BlipJPEG        = 0xF01D
	oaRT_BlipPNG         = 0xF01E
	oaRT_BlipDIB         = 0xF01F
	oaRT_BlipTIFF        = 0xF029
	oaRT_BlipJPEG_CMYK   = 0xF02A

	picfCBHeader  = 0x44
	picfMMShape   = 0x0064
	picfMMShpFile = 0x0066
)

type oaRecord struct {
	ver  uint16
	inst uint16
	typ  uint16
	body []byte
}

func parseOARecord(buf []byte) (oaRecord, int, bool) {
	if len(buf) < 8 {
		return oaRecord{}, 0, false
	}
	verInst := binary.LittleEndian.Uint16(buf[0:2])
	typ := binary.LittleEndian.Uint16(buf[2:4])
	rlen := int(binary.LittleEndian.Uint32(buf[4:8]))
	rest := buf[8:]
	if rlen < 0 {
		return oaRecord{}, 0, false
	}
	if rlen > len(rest) {
		rlen = len(rest)
	}
	return oaRecord{
		ver:  verInst & 0x000F,
		inst: verInst >> 4,
		typ:  typ,
		body: rest[:rlen],
	}, 8 + rlen, true
}

func oaChildren(body []byte, budget *int) []oaRecord {
	var out []oaRecord
	at := 0
	for *budget > 0 && at < len(body) {
		rec, used, ok := parseOARecord(body[at:])
		if !ok || used <= 0 {
			break
		}
		*budget--
		out = append(out, rec)
		at += used
	}
	return out
}

type oaShapeProps struct {
	pib uint32
	hasPib bool
	alt string
}

type oaShape struct {
	spid  uint32
	flags uint32
	props oaShapeProps
}

func (s oaShape) deleted() bool {
	return s.flags&(1<<3) != 0
}

type oaContent struct {
	bstore [][]byte
	main   map[uint32]oaShape
	header map[uint32]oaShape
}

func parseOAContent(blob []byte) oaContent {
	out := oaContent{
		main:   make(map[uint32]oaShape),
		header: make(map[uint32]oaShape),
	}
	budget := oaMaxRecords
	dgg, at, ok := parseOARecord(blob)
	if !ok {
		return out
	}
	if dgg.typ == oaRT_DGGContainer {
		for _, rec := range oaChildren(dgg.body, &budget) {
			if rec.typ == oaRT_BStoreContainer {
				for _, b := range oaChildren(rec.body, &budget) {
					if b.typ == oaRT_FBSE {
						out.bstore = append(out.bstore, b.body)
						if len(out.bstore) >= oaMaxBSE {
							break
						}
					}
				}
			}
		}
	}
	for d := 0; d < oaMaxDrawings && at < len(blob); d++ {
		label := blob[at]
		if at+1 >= len(blob) {
			break
		}
		dg, used, okDG := parseOARecord(blob[at+1:])
		if !okDG || used <= 0 {
			break
		}
		at += 1 + used
		if dg.typ != oaRT_DGContainer {
			continue
		}
		into := out.main
		if label != 0 {
			into = out.header
		}
		for _, rec := range oaChildren(dg.body, &budget) {
			if rec.typ == oaRT_SPGRContainer {
				collectOAShapesFromGroup(rec.body, 0, true, &budget, into)
			} else if rec.typ == oaRT_SPContainer {
				sp := parseOAShape(rec.body, &budget)
				if !sp.deleted() && sp.spid != 0 {
					if _, exists := into[sp.spid]; !exists {
						into[sp.spid] = sp
					}
				}
			}
		}
	}
	return out
}

func collectOAShapesFromGroup(body []byte, depth int, isTopPatriarch bool, budget *int, into map[uint32]oaShape) {
	if depth >= oaMaxDepth || *budget <= 0 {
		return
	}
	recs := oaChildren(body, budget)
	skippedHead := false
	for _, rec := range recs {
		if !skippedHead && rec.typ == oaRT_SPContainer {
			skippedHead = true
			if !isTopPatriarch {
				sp := parseOAShape(rec.body, budget)
				if !sp.deleted() && sp.spid != 0 {
					if _, exists := into[sp.spid]; !exists {
						into[sp.spid] = sp
					}
				}
			}
			continue
		}
		switch rec.typ {
		case oaRT_SPContainer:
			sp := parseOAShape(rec.body, budget)
			if !sp.deleted() && sp.spid != 0 {
				if _, exists := into[sp.spid]; !exists {
					into[sp.spid] = sp
				}
			}
		case oaRT_SPGRContainer:
			collectOAShapesFromGroup(rec.body, depth+1, false, budget, into)
		}
	}
}

func parseOAShape(body []byte, budget *int) oaShape {
	var sp oaShape
	for _, rec := range oaChildren(body, budget) {
		switch rec.typ {
		case oaRT_FSP:
			if len(rec.body) >= 8 {
				sp.spid = binary.LittleEndian.Uint32(rec.body[0:4])
				sp.flags = binary.LittleEndian.Uint32(rec.body[4:8])
			} else if len(rec.body) >= 4 {
				sp.spid = binary.LittleEndian.Uint32(rec.body[0:4])
			}
		case oaRT_FOPT, oaRT_SecondaryFOPT, oaRT_TertiaryFOPT:
			sp.props.apply(rec.body, rec.inst)
		}
	}
	return sp
}

func (p *oaShapeProps) apply(body []byte, count uint16) {
	n := int(count)
	if n > len(body)/6 {
		n = len(body) / 6
	}
	complexAt := n * 6
	for i := 0; i < n; i++ {
		opid := binary.LittleEndian.Uint16(body[i*6 : i*6+2])
		op := binary.LittleEndian.Uint32(body[i*6+2 : i*6+6])
		pid := opid & 0x3FFF
		if opid&0x8000 != 0 {
			start := complexAt
			complexAt += int(op)
			if pid == 0x0381 && start < complexAt && start >= 0 && start < len(body) {
				end := complexAt
				if end > len(body) {
					end = len(body)
				}
				p.alt = decodeUTF16Z(body[start:end])
			}
			continue
		}
		if pid == 0x0104 {
			p.pib = op
			p.hasPib = true
		}
	}
}

func oaFBSERecord(fbse []byte, delay []byte) (oaRecord, int, int, bool) {
	if len(fbse) < 36 {
		return oaRecord{}, 0, 0, false
	}
	foDelay := int(binary.LittleEndian.Uint32(fbse[28:32]))
	cbName := int(fbse[33])
	at := 36 + cbName
	if at <= len(fbse) {
		if rec, _, ok := parseOARecord(fbse[at:]); ok {
			return rec, -1, 0, true
		}
	}
	if foDelay >= 0 && foDelay < len(delay) {
		if rec, used, ok := parseOARecord(delay[foDelay:]); ok {
			return rec, foDelay, used, true
		}
	}
	return oaRecord{}, 0, 0, false
}

func wrapDIBAsBMP(dib []byte, limit int) ([]byte, bool) {
	if len(dib) < 12 || 14+len(dib) > limit {
		return nil, false
	}
	header := int(binary.LittleEndian.Uint32(dib[0:4]))
	if header < 12 || header > 124 || header > len(dib) {
		return nil, false
	}
	var bits, used int
	var compression uint32
	if header == 12 {
		bits = int(binary.LittleEndian.Uint16(dib[10:12]))
	} else if len(dib) >= 36 {
		bits = int(binary.LittleEndian.Uint16(dib[14:16]))
		used = int(binary.LittleEndian.Uint32(dib[32:36]))
		compression = binary.LittleEndian.Uint32(dib[16:20])
	} else {
		return nil, false
	}
	entry := 4
	if header == 12 {
		entry = 3
	}
	colors := 0
	if used > 0 {
		colors = minInt(used, 256)
	} else if bits <= 8 {
		if bits == 0 {
			colors = 1
		} else {
			colors = 1 << bits
		}
	}
	masks := 0
	if header == 40 {
		if compression == 3 {
			masks = 12
		} else if compression == 6 {
			masks = 16
		}
	}
	offBits := 14 + header + colors*entry + masks
	fileSize := 14 + len(dib)
	if offBits > fileSize {
		offBits = 14 + header
	}
	bmp := make([]byte, fileSize)
	bmp[0] = 'B'
	bmp[1] = 'M'
	binary.LittleEndian.PutUint32(bmp[2:6], uint32(fileSize))
	binary.LittleEndian.PutUint32(bmp[10:14], uint32(offBits))
	copy(bmp[14:], dib)
	return bmp, true
}

func decodeOABlip(rec oaRecord, limit int) ([]byte, string, bool) {
	uids := 16
	if rec.inst&1 == 1 {
		uids = 32
	}
	switch rec.typ {
	case oaRT_BlipPNG, oaRT_BlipJPEG, oaRT_BlipJPEG_CMYK, oaRT_BlipDIB, oaRT_BlipTIFF:
		if len(rec.body) <= uids+1 {
			return nil, "", false
		}
		data := rec.body[uids+1:]
		if len(data) == 0 || len(data) > limit {
			return nil, "", false
		}
		switch rec.typ {
		case oaRT_BlipPNG:
			return append([]byte(nil), data...), "png", true
		case oaRT_BlipJPEG, oaRT_BlipJPEG_CMYK:
			return append([]byte(nil), data...), "jpg", true
		case oaRT_BlipTIFF:
			return append([]byte(nil), data...), "tiff", true
		case oaRT_BlipDIB:
			if bmp, ok := wrapDIBAsBMP(data, limit); ok {
				return bmp, "bmp", true
			}
			return nil, "", false
		}
	case oaRT_BlipEMF, oaRT_BlipWMF, oaRT_BlipPICT:
		if len(rec.body) <= uids+34 {
			return nil, "", false
		}
		hdr := rec.body[uids : uids+34]
		cbSize := int(binary.LittleEndian.Uint32(hdr[0:4]))
		cbSave := int(binary.LittleEndian.Uint32(hdr[28:32]))
		compression := hdr[32]
		raw := rec.body[uids+34:]
		if cbSave < len(raw) {
			raw = raw[:cbSave]
		}
		capLim := minInt(limit, oaMaxMetafile)
		var out []byte
		if compression == 0 {
			want := capLim
			if cbSize > 0 && cbSize < capLim {
				want = cbSize
			}
			zr, err := zlib.NewReader(bytes.NewReader(raw))
			if err != nil {
				return nil, "", false
			}
			decompressed, readErr := io.ReadAll(io.LimitReader(zr, int64(want)+1))
			_ = zr.Close()
			if readErr != nil || len(decompressed) == 0 || len(decompressed) > capLim {
				return nil, "", false
			}
			out = decompressed
		} else {
			if len(raw) == 0 || len(raw) > capLim {
				return nil, "", false
			}
			out = append([]byte(nil), raw...)
		}
		switch rec.typ {
		case oaRT_BlipEMF:
			return out, "emf", true
		case oaRT_BlipWMF:
			return out, "wmf", true
		case oaRT_BlipPICT:
			return out, "pict", true
		}
	}
	return nil, "", false
}

type docMediaKey struct {
	streamKind byte // 'W' = WordDocument, 'D' = Data
	foDelay    int
	recLen     int
}

type docMediaStore struct {
	doc       *Document
	streams   *docOLEStreams
	bstore    [][]byte
	byFC      map[uint32]string
	byBSE     map[uint32]string
	byDelay   map[docMediaKey]string
	resolved  map[uint32]bool
	bseTried  map[uint32]bool
	limit     int
	totalBytes int
	counter   int
}

func newDocMediaStore(doc *Document, streams *docOLEStreams, bstore [][]byte) *docMediaStore {
	return &docMediaStore{
		doc:      doc,
		streams:  streams,
		bstore:   bstore,
		byFC:     make(map[uint32]string),
		byBSE:    make(map[uint32]string),
		byDelay:  make(map[docMediaKey]string),
		resolved: make(map[uint32]bool),
		bseTried: make(map[uint32]bool),
		limit:    MaxFileBytes,
	}
}

func (m *docMediaStore) insertBytes(data []byte, ext string) string {
	if len(data) == 0 || len(data) > MaxImageBytes {
		return ""
	}
	if m.totalBytes+len(data) > m.limit {
		return ""
	}
	if len(m.doc.Images) >= oaMaxPictures {
		return ""
	}
	m.counter++
	path := fmt.Sprintf("images/image-%03d.%s", m.counter, ext)
	m.totalBytes += len(data)
	m.doc.AddImage(EmbeddedImage{
		Path:      path,
		MediaType: MediaTypeForExt(path),
		Data:      data,
	})
	return path
}

func (m *docMediaStore) resolveFBSE(fbse []byte, delay []byte, streamKind byte) string {
	rec, foDelay, used, ok := oaFBSERecord(fbse, delay)
	if !ok {
		return ""
	}
	var key docMediaKey
	if foDelay >= 0 {
		key = docMediaKey{streamKind: streamKind, foDelay: foDelay, recLen: used}
		if hit, exists := m.byDelay[key]; exists {
			return hit
		}
	}
	room := minInt(MaxImageBytes, m.limit-m.totalBytes)
	if room <= 0 {
		return ""
	}
	bytesOut, ext, decoded := decodeOABlip(rec, room)
	path := ""
	if decoded {
		path = m.insertBytes(bytesOut, ext)
	}
	if foDelay >= 0 {
		m.byDelay[key] = path
	}
	return path
}

func (m *docMediaStore) ResolveBStore(pib uint32) string {
	if m == nil || pib == 0 || int(pib) > len(m.bstore) {
		return ""
	}
	if m.bseTried[pib] {
		return m.byBSE[pib]
	}
	m.bseTried[pib] = true
	if len(m.resolved)+len(m.bseTried) > oaMaxPictures {
		return ""
	}
	path := m.resolveFBSE(m.bstore[pib-1], m.streams.word, 'W')
	m.byBSE[pib] = path
	return path
}

func sniffLegacyRasterAt(body []byte) (int, string, int) {
	offsets := []int{0, 8, 12, 16, 20, 22, 24, 32}
	for _, at := range offsets {
		if at+4 > len(body) {
			continue
		}
		sub := body[at:]
		if ext, sz := detectRasterImageAt(sub); ext != "" && sz > 0 {
			return at, ext, sz
		}
		if len(sub) >= 18 && sub[0] == 'B' && sub[1] == 'M' {
			bmpSz := int(binary.LittleEndian.Uint32(sub[2:6]))
			if bmpSz >= 18 && bmpSz <= len(sub) && bmpSz <= MaxImageBytes {
				return at, "bmp", bmpSz
			}
			return at, "bmp", len(sub)
		}
	}
	return -1, "", 0
}

func (m *docMediaStore) ResolveInline(fcPic uint32) string {
	if m == nil || m.streams == nil {
		return ""
	}
	if m.resolved[fcPic] {
		return m.byFC[fcPic]
	}
	m.resolved[fcPic] = true
	data := m.streams.data
	if int(fcPic)+8 > len(data) {
		return ""
	}
	if len(m.resolved)+len(m.bseTried) > oaMaxPictures {
		return ""
	}
	pic := data[fcPic:]
	lcb := int(binary.LittleEndian.Uint32(pic[0:4]))
	cbHeader := int(binary.LittleEndian.Uint16(pic[4:6]))
	if cbHeader < 0x20 || cbHeader > 0x100 {
		cbHeader = picfCBHeader
	}
	mm := binary.LittleEndian.Uint16(pic[6:8])
	end := len(pic)
	if lcb > 0 && lcb < end {
		end = lcb
	}
	var path string
	if mm == picfMMShape || mm == picfMMShpFile {
		at := cbHeader
		if mm == picfMMShpFile {
			if at >= len(pic) {
				return ""
			}
			at += 1 + int(pic[at])
		}
		if at < end {
			budget := 10_000
			recs := oaChildren(pic[at:end], &budget)
			var hasSp bool
			var sp oaShape
			var fbses [][]byte
			for _, rec := range recs {
				if rec.typ == oaRT_SPContainer && !hasSp {
					sp = parseOAShape(rec.body, &budget)
					hasSp = true
				} else if rec.typ == oaRT_FBSE {
					fbses = append(fbses, rec.body)
				}
			}
			if hasSp && len(fbses) > 0 {
				idx := 0
				if sp.props.hasPib && sp.props.pib >= 1 && int(sp.props.pib) <= len(fbses) {
					idx = int(sp.props.pib - 1)
				}
				path = m.resolveFBSE(fbses[idx], data, 'D')
			}
		}
	} else if cbHeader < end {
		body := pic[cbHeader:end]
		at, ext, sz := sniffLegacyRasterAt(body)
		if at >= 0 && at+sz <= len(body) {
			raw := append([]byte(nil), body[at:at+sz]...)
			path = m.insertBytes(raw, ext)
		}
	}
	m.byFC[fcPic] = path
	return path
}
