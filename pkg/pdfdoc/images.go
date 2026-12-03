package pdfdoc

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
)

// ExtractedImage represents a decoded image XObject in document/page order.
type ExtractedImage struct {
	Filename string
	MIMEType string
	Width    int
	Height   int
	Data     []byte
	Ref      Ref
}

// ExtractImages extracts unique Image XObjects across all pages (Page 1 first).
func (d *Document) ExtractImages() ([]ExtractedImage, error) {
	out, _ := d.extractImagesWithKeys()
	return out, nil
}

func (d *Document) extractImagesWithKeys() ([]ExtractedImage, map[string]string) {
	var out []ExtractedImage
	seen := make(map[string]bool)
	keyToName := make(map[string]string)

	for _, page := range d.pages {
		pc, err := page.ExtractContent()
		if err != nil {
			continue
		}
		for _, pim := range pc.Images {
			key := imageDedupKey(pim)
			if seen[key] {
				continue
			}
			seen[key] = true
			img, ok := d.decodeImageStream(pim.Obj, pim.Ref, pim.Resources, len(out)+1)
			if ok {
				out = append(out, img)
				keyToName[key] = img.Filename
			}
		}
	}
	return out, keyToName
}

// ExtractCoverImage scans up to maxPages lazily and returns the first image accepted by accept,
// avoiding decoding or PNG-encoding images across the rest of the document.
func (d *Document) ExtractCoverImage(maxPages int, accept func(ExtractedImage) bool) (*ExtractedImage, bool) {
	if maxPages <= 0 || maxPages > len(d.pages) {
		maxPages = len(d.pages)
	}
	seen := make(map[string]bool)
	idx := 0
	for p := 0; p < maxPages; p++ {
		pc, err := d.pages[p].ExtractContent()
		if err != nil {
			continue
		}
		for _, pim := range pc.Images {
			key := imageDedupKey(pim)
			if seen[key] {
				continue
			}
			seen[key] = true
			idx++
			img, ok := d.decodeImageStream(pim.Obj, pim.Ref, pim.Resources, idx)
			if !ok {
				continue
			}
			if accept == nil || accept(img) {
				return &img, true
			}
		}
	}
	return nil, false
}

func imageDedupKey(pim PlacedImage) string {
	if pim.Ref.Num > 0 {
		return fmt.Sprintf("ref:%d:%d", pim.Ref.Num, pim.Ref.Gen)
	}
	if pim.Obj != nil {
		return fmt.Sprintf("ptr:%p", pim.Obj)
	}
	return "name:" + pim.Name
}

func (d *Document) resolveStreamFilters(dict Dict) []string {
	if dict == nil {
		return nil
	}
	fObj := d.Resolve(dict.Get("Filter"))
	switch f := fObj.(type) {
	case Name:
		return []string{strings.TrimPrefix(string(f), "/")}
	case Array:
		var out []string
		for _, item := range f {
			if n, ok := AsName(d.Resolve(item)); ok {
				out = append(out, strings.TrimPrefix(n, "/"))
			}
		}
		return out
	default:
		return nil
	}
}

func (d *Document) decodeImageStream(stm *Stream, ref Ref, pageRes Dict, idx int) (ExtractedImage, bool) {
	if stm == nil || stm.Dict == nil {
		return ExtractedImage{}, false
	}
	w, ok1 := AsInt(d.Resolve(stm.Dict.Get("Width")))
	h, ok2 := AsInt(d.Resolve(stm.Dict.Get("Height")))
	if !ok1 || !ok2 || w <= 1 || h <= 1 {
		return ExtractedImage{}, false
	}
	if err := d.budget.checkImagePixels(w, h); err != nil {
		return ExtractedImage{}, false
	}

	isImageMask := false
	if b, ok := AsBool(d.Resolve(stm.Dict.Get("ImageMask"))); ok && b {
		isImageMask = true
	}
	inverted := d.isDecodeInverted(stm.Dict.Get("Decode"))

	var (
		alpha     []byte
		hasSMask  bool
		matteVals []byte
		colorKey  [][2]uint32
	)
	if !isImageMask {
		if smaskObj := stm.Dict.Get("SMask"); smaskObj != nil {
			if smaskStm, ok := AsStream(d.Resolve(smaskObj)); ok && smaskStm != nil {
				if a := d.decodeGrayMask(smaskStm, int(w), int(h)); a != nil {
					alpha = a
					hasSMask = true
					matteVals = d.parseMatteArray(smaskStm.Dict.Get("Matte"))
				}
			}
		}
		if alpha == nil {
			if maskObj := stm.Dict.Get("Mask"); maskObj != nil {
				resolvedMask := d.Resolve(maskObj)
				if maskStm, ok := AsStream(resolvedMask); ok && maskStm != nil {
					// Stencil /Mask 1-samples hide the image and 0-samples paint (ISO 32000-2 §8.9.6.3).
					if a := d.decodeGrayMask(maskStm, int(w), int(h)); a != nil {
						for i := range a {
							a[i] = 255 - a[i]
						}
						alpha = a
					}
				} else if maskArr, ok := AsArray(resolvedMask); ok {
					colorKey = d.parseColorKeyMask(maskArr)
				}
			}
		}
	}

	var csKind colorSpaceKind
	var palette [][3]byte
	var dnComps int
	if isImageMask {
		csKind = csGray
	} else {
		csKind, palette, dnComps = d.resolveColorSpace(stm.Dict.Get("ColorSpace"), pageRes, 0)
	}
	comps := colorSpaceComponents(csKind, dnComps)
	validColorKey := !isImageMask && alpha == nil && len(colorKey) == comps && comps > 0

	filters := d.resolveStreamFilters(stm.Dict)
	if len(filters) > 0 {
		switch filters[len(filters)-1] {
		case "DCTDecode", "DCT":
			// DecodeStream runs any preceding filters (e.g. ASCII85Decode/FlateDecode) and stops at DCTDecode.
			jpegBytes, err := d.DecodeStream(stm)
			if err != nil || len(jpegBytes) == 0 {
				return ExtractedImage{}, false
			}
			asIsNegative := !inverted && csKind == csCMYK && !isImageMask
			if alpha == nil && !validColorKey && !asIsNegative && !isImageMask {
				return ExtractedImage{
					Filename: fmt.Sprintf("images/pdf-img-%04d.jpg", idx),
					MIMEType: "image/jpeg",
					Width:    int(w),
					Height:   int(h),
					Data:     jpegBytes,
					Ref:      ref,
				}, true
			}
			rgba := decodeJPEGToNRGBA(jpegBytes, int(w), int(h), csKind, inverted, isImageMask, alpha, colorKey, validColorKey)
			if rgba == nil {
				if !asIsNegative && !isImageMask {
					return ExtractedImage{
						Filename: fmt.Sprintf("images/pdf-img-%04d.jpg", idx),
						MIMEType: "image/jpeg",
						Width:    int(w),
						Height:   int(h),
						Data:     jpegBytes,
						Ref:      ref,
					}, true
				}
				return ExtractedImage{}, false
			}
			if hasSMask && len(matteVals) > 0 {
				applyMatteUnpremultiply(rgba, matteVals, csKind, alpha)
			}
			var buf bytes.Buffer
			if err := png.Encode(&buf, rgba); err != nil {
				return ExtractedImage{}, false
			}
			return ExtractedImage{
				Filename: fmt.Sprintf("images/pdf-img-%04d.png", idx),
				MIMEType: "image/png",
				Width:    int(w),
				Height:   int(h),
				Data:     buf.Bytes(),
				Ref:      ref,
			}, true
		case "JPXDecode":
			jpxBytes, err := d.DecodeStream(stm)
			if err != nil || len(jpxBytes) == 0 {
				return ExtractedImage{}, false
			}
			return ExtractedImage{
				Filename: fmt.Sprintf("images/pdf-img-%04d.jp2", idx),
				MIMEType: "image/jp2",
				Width:    int(w),
				Height:   int(h),
				Data:     jpxBytes,
				Ref:      ref,
			}, true
		}
	}

	decoded, err := d.DecodeStream(stm)
	if err != nil || len(decoded) == 0 {
		return ExtractedImage{}, false
	}

	bpc := 8
	if isImageMask || (len(filters) > 0 && strings.TrimPrefix(filters[len(filters)-1], "/") == "JBIG2Decode") {
		bpc = 1
	}
	if v, ok := AsInt(d.Resolve(stm.Dict.Get("BitsPerComponent"))); ok && v > 0 {
		bpc = int(v)
	}
	if bpc != 1 && bpc != 2 && bpc != 4 && bpc != 8 && bpc != 16 {
		return ExtractedImage{}, false
	}

	var decodeArr [][2]float64
	if isImageMask {
		if inverted {
			decodeArr = [][2]float64{{0, 1}}
		} else {
			decodeArr = [][2]float64{{1, 0}}
		}
	} else {
		decodeArr = d.parseDecodeArray(stm.Dict.Get("Decode"), comps, bpc, csKind)
	}
	if alpha == nil && validColorKey {
		alpha = buildColorKeyAlpha(decoded, int(w), int(h), bpc, comps, colorKey)
	}

	rgba := pixelsToNRGBA(decoded, int(w), int(h), bpc, csKind, dnComps, palette, decodeArr, alpha)
	if rgba == nil {
		return ExtractedImage{}, false
	}
	if hasSMask && len(matteVals) > 0 {
		applyMatteUnpremultiply(rgba, matteVals, csKind, alpha)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, rgba); err != nil {
		return ExtractedImage{}, false
	}
	return ExtractedImage{
		Filename: fmt.Sprintf("images/pdf-img-%04d.png", idx),
		MIMEType: "image/png",
		Width:    int(w),
		Height:   int(h),
		Data:     buf.Bytes(),
		Ref:      ref,
	}, true
}

type colorSpaceKind int

const (
	csGray colorSpaceKind = iota
	csRGB
	csCMYK
	csIndexed
	csSeparation
	csDeviceN
)

func colorSpaceComponents(cs colorSpaceKind, dnComps int) int {
	switch cs {
	case csGray, csIndexed, csSeparation:
		return 1
	case csCMYK:
		return 4
	case csDeviceN:
		if dnComps > 0 {
			return dnComps
		}
		return 1
	default:
		return 3
	}
}

func (d *Document) resolveColorSpace(csObj Object, pageRes Dict, depth int) (colorSpaceKind, [][3]byte, int) {
	if depth > 8 || csObj == nil {
		return csRGB, nil, 0
	}
	resolved := d.Resolve(csObj)
	if name, ok := AsName(resolved); ok {
		switch name {
		case "DeviceGray", "G", "CalGray":
			return csGray, nil, 0
		case "DeviceRGB", "RGB", "CalRGB":
			return csRGB, nil, 0
		case "DeviceCMYK", "CMYK":
			return csCMYK, nil, 0
		default:
			if pageRes != nil {
				if csMap, ok := AsDict(d.Resolve(pageRes.Get("ColorSpace"))); ok && csMap != nil {
					if target := csMap.Get(Name(name)); target != nil {
						return d.resolveColorSpace(target, pageRes, depth+1)
					}
				}
			}
			return csRGB, nil, 0
		}
	}
	if arr, ok := AsArray(resolved); ok && len(arr) >= 1 {
		name, _ := AsName(d.Resolve(arr[0]))
		switch name {
		case "Indexed", "I":
			if len(arr) >= 4 {
				baseKind, _, baseDN := d.resolveColorSpace(arr[1], pageRes, depth+1)
				hival, _ := AsInt(d.Resolve(arr[2]))
				var lut []byte
				switch lobj := d.Resolve(arr[3]).(type) {
				case String:
					lut = lobj.Bytes
				case *Stream:
					lut, _ = d.DecodeStream(lobj)
				}
				comps := colorSpaceComponents(baseKind, baseDN)
				nEntries := int(hival) + 1
				if nEntries <= 0 || nEntries > 256 {
					nEntries = 256
				}
				pal := make([][3]byte, nEntries)
				for i := 0; i < nEntries && i*comps+comps-1 < len(lut); i++ {
					off := i * comps
					switch {
					case baseKind == csSeparation || baseKind == csDeviceN:
						v := byte(255 - lut[off])
						pal[i] = [3]byte{v, v, v}
					case comps == 1:
						pal[i] = [3]byte{lut[off], lut[off], lut[off]}
					case comps == 3:
						pal[i] = [3]byte{lut[off], lut[off+1], lut[off+2]}
					case comps == 4:
						rgb := cmykToRGB(float64(lut[off])/255, float64(lut[off+1])/255, float64(lut[off+2])/255, float64(lut[off+3])/255)
						pal[i] = [3]byte{byte(rgb[0] * 255), byte(rgb[1] * 255), byte(rgb[2] * 255)}
					}
				}
				return csIndexed, pal, 0
			}
		case "ICCBased":
			if len(arr) >= 2 {
				if stm, ok := AsStream(d.Resolve(arr[1])); ok {
					n, _ := AsInt(d.Resolve(stm.Dict.Get("N")))
					switch n {
					case 1:
						return csGray, nil, 0
					case 4:
						return csCMYK, nil, 0
					}
				}
			}
		case "CalGray":
			return csGray, nil, 0
		case "CalRGB", "Lab":
			return csRGB, nil, 0
		case "Separation":
			return csSeparation, nil, 0
		case "DeviceN":
			if len(arr) >= 2 {
				if namesArr, ok := AsArray(d.Resolve(arr[1])); ok && len(namesArr) > 0 {
					n := len(namesArr)
					if n == 1 {
						return csSeparation, nil, 0
					}
					if n == 4 {
						return csCMYK, nil, 0
					}
					if n > 16 {
						n = 16
					}
					return csDeviceN, nil, n
				}
			}
			return csSeparation, nil, 0
		}
	}
	return csRGB, nil, 0
}

func (d *Document) parseDecodeArray(obj Object, comps, bpc int, cs colorSpaceKind) [][2]float64 {
	out := make([][2]float64, comps)
	maxIdx := float64((uint32(1) << bpc) - 1)
	for i := 0; i < comps; i++ {
		if cs == csIndexed {
			out[i] = [2]float64{0, maxIdx}
		} else {
			out[i] = [2]float64{0, 1}
		}
	}
	if obj == nil {
		return out
	}
	arr, ok := AsArray(d.Resolve(obj))
	if !ok {
		return out
	}
	for i := 0; i < comps && 2*i+1 < len(arr); i++ {
		dMin, ok1 := AsFloat(d.Resolve(arr[2*i]))
		dMax, ok2 := AsFloat(d.Resolve(arr[2*i+1]))
		if ok1 && ok2 {
			out[i] = [2]float64{dMin, dMax}
		}
	}
	return out
}

func (d *Document) isDecodeInverted(obj Object) bool {
	if obj == nil {
		return false
	}
	arr, ok := AsArray(d.Resolve(obj))
	if !ok || len(arr) < 2 {
		return false
	}
	d0, ok0 := AsFloat(d.Resolve(arr[0]))
	d1, ok1 := AsFloat(d.Resolve(arr[1]))
	return ok0 && ok1 && !math.IsNaN(d0) && !math.IsInf(d0, 0) && !math.IsNaN(d1) && !math.IsInf(d1, 0) && d0 > d1
}

func (d *Document) parseColorKeyMask(arr Array) [][2]uint32 {
	if len(arr) == 0 || len(arr)%2 != 0 {
		return nil
	}
	out := make([][2]uint32, len(arr)/2)
	for i := 0; i < len(out); i++ {
		loF, ok0 := AsFloat(d.Resolve(arr[2*i]))
		hiF, ok1 := AsFloat(d.Resolve(arr[2*i+1]))
		if !ok0 || !ok1 || math.IsNaN(loF) || math.IsInf(loF, 0) || math.IsNaN(hiF) || math.IsInf(hiF, 0) {
			return nil
		}
		if loF < 0 {
			loF = 0
		} else if loF > 65535 {
			loF = 65535
		}
		if hiF < 0 {
			hiF = 0
		} else if hiF > 65535 {
			hiF = 65535
		}
		out[i] = [2]uint32{uint32(loF), uint32(hiF)}
	}
	return out
}

func buildColorKeyAlpha(data []byte, w, h, bpc, comps int, colorKey [][2]uint32) []byte {
	if comps <= 0 || len(colorKey) != comps {
		return nil
	}
	rowBytes := (w*comps*bpc + 7) / 8
	if len(data) < rowBytes*h {
		return nil
	}
	alpha := make([]byte, w*h)
	for y := 0; y < h; y++ {
		row := data[y*rowBytes:]
		bitPos := 0
		base := y * w
		for x := 0; x < w; x++ {
			masked := true
			for k := 0; k < comps; k++ {
				s := uint32(readSampleBits(row, bitPos, bpc))
				bitPos += bpc
				if s < colorKey[k][0] || s > colorKey[k][1] {
					masked = false
				}
			}
			if masked {
				alpha[base+x] = 0
			} else {
				alpha[base+x] = 255
			}
		}
	}
	return alpha
}

func (d *Document) parseMatteArray(obj Object) []byte {
	if obj == nil {
		return nil
	}
	arr, ok := AsArray(d.Resolve(obj))
	if !ok || len(arr) == 0 {
		return nil
	}
	out := make([]byte, len(arr))
	for i, item := range arr {
		f, ok := AsFloat(d.Resolve(item))
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil
		}
		out[i] = clampByte(f * 255.0)
	}
	return out
}

func applyMatteUnpremultiply(img *image.NRGBA, matte []byte, cs colorSpaceKind, alpha []byte) {
	if img == nil || len(alpha) == 0 {
		return
	}
	var m [3]byte
	switch cs {
	case csGray:
		if len(matte) != 1 {
			return
		}
		m = [3]byte{matte[0], matte[0], matte[0]}
	case csRGB:
		if len(matte) != 3 {
			return
		}
		m = [3]byte{matte[0], matte[1], matte[2]}
	default:
		return
	}
	pix := img.Pix
	for i := 0; i+3 < len(pix); i += 4 {
		a := int(pix[i+3])
		if a == 0 || a == 255 {
			continue
		}
		for c := 0; c < 3; c++ {
			mc := int(m[c])
			v := mc + (int(pix[i+c])-mc)*255/a
			if v < 0 {
				v = 0
			} else if v > 255 {
				v = 255
			}
			pix[i+c] = byte(v)
		}
	}
}

func ensureAdobeAPP14CMYK(jpegBytes []byte) []byte {
	if len(jpegBytes) < 4 || jpegBytes[0] != 0xFF || jpegBytes[1] != 0xD8 {
		return jpegBytes
	}
	pos := 2
	for pos+1 < len(jpegBytes) {
		if jpegBytes[pos] != 0xFF {
			pos++
			continue
		}
		for pos < len(jpegBytes) && jpegBytes[pos] == 0xFF {
			pos++
		}
		if pos >= len(jpegBytes) {
			break
		}
		marker := jpegBytes[pos]
		pos++
		if marker == 0x00 || (marker >= 0xD0 && marker <= 0xD7) || marker == 0xD8 {
			continue
		}
		if marker == 0xDA || marker == 0xD9 || pos+2 > len(jpegBytes) {
			break
		}
		segLen := int(jpegBytes[pos])<<8 | int(jpegBytes[pos+1])
		if segLen < 2 || pos+segLen > len(jpegBytes) {
			break
		}
		if marker == 0xEE && segLen >= 14 && string(jpegBytes[pos+2:pos+8]) == "Adobe\x00" {
			return jpegBytes
		}
		pos += segLen
	}
	// Inject minimal Adobe APP14 marker (transform=0) so Go's image/jpeg accepts 4-component CMYK JPEGs.
	out := make([]byte, 0, len(jpegBytes)+16)
	out = append(out, 0xFF, 0xD8)
	out = append(out, 0xFF, 0xEE, 0x00, 0x0E, 'A', 'd', 'o', 'b', 'e', 0x00, 0x64, 0x00, 0x00, 0x00, 0x00, 0x00)
	out = append(out, jpegBytes[2:]...)
	return out
}

func decodeJPEGToNRGBA(jpegBytes []byte, w, h int, cs colorSpaceKind, inverted, isImageMask bool, alpha []byte, colorKey [][2]uint32, validColorKey bool) *image.NRGBA {
	srcBytes := jpegBytes
	if cs == csCMYK && !isImageMask {
		srcBytes = ensureAdobeAPP14CMYK(jpegBytes)
	}
	decodedImg, err := jpeg.Decode(bytes.NewReader(srcBytes))
	if err != nil {
		return nil
	}
	b := decodedImg.Bounds()
	if b.Dx() != w || b.Dy() != h {
		return nil
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	invertChans := inverted != isImageMask

	if cmykImg, ok := decodedImg.(*image.CMYK); ok {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				off := cmykImg.PixOffset(b.Min.X+x, b.Min.Y+y)
				c, m, yy, k := cmykImg.Pix[off], cmykImg.Pix[off+1], cmykImg.Pix[off+2], cmykImg.Pix[off+3]
				// Go's image/jpeg already applies Adobe inversion on CMYK/YCCK output; invert when /Decode is default [0 1].
				if !inverted {
					c, m, yy, k = 255-c, 255-m, 255-yy, 255-k
				}
				a := alphaAt(alpha, y*w+x)
				if validColorKey {
					if uint32(c) >= colorKey[0][0] && uint32(c) <= colorKey[0][1] &&
						uint32(m) >= colorKey[1][0] && uint32(m) <= colorKey[1][1] &&
						uint32(yy) >= colorKey[2][0] && uint32(yy) <= colorKey[2][1] &&
						uint32(k) >= colorKey[3][0] && uint32(k) <= colorKey[3][1] {
						a = 0
					} else {
						a = 255
					}
				}
				rgb := cmykToRGB(float64(c)/255.0, float64(m)/255.0, float64(yy)/255.0, float64(k)/255.0)
				dOff := y*out.Stride + x*4
				out.Pix[dOff] = clampByte(rgb[0] * 255.0)
				out.Pix[dOff+1] = clampByte(rgb[1] * 255.0)
				out.Pix[dOff+2] = clampByte(rgb[2] * 255.0)
				out.Pix[dOff+3] = a
			}
		}
		return out
	}

	if grayImg, ok := decodedImg.(*image.Gray); ok {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				v := grayImg.GrayAt(b.Min.X+x, b.Min.Y+y).Y
				a := alphaAt(alpha, y*w+x)
				if validColorKey && len(colorKey) == 1 {
					if uint32(v) >= colorKey[0][0] && uint32(v) <= colorKey[0][1] {
						a = 0
					} else {
						a = 255
					}
				}
				if invertChans {
					v = 255 - v
				}
				dOff := y*out.Stride + x*4
				out.Pix[dOff] = v
				out.Pix[dOff+1] = v
				out.Pix[dOff+2] = v
				out.Pix[dOff+3] = a
			}
		}
		return out
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			cr, cg, cb, _ := decodedImg.At(b.Min.X+x, b.Min.Y+y).RGBA()
			r, g, bl := byte(cr>>8), byte(cg>>8), byte(cb>>8)
			a := alphaAt(alpha, y*w+x)
			if validColorKey {
				if len(colorKey) == 1 {
					if uint32(r) >= colorKey[0][0] && uint32(r) <= colorKey[0][1] {
						a = 0
					} else {
						a = 255
					}
				} else if len(colorKey) >= 3 {
					if uint32(r) >= colorKey[0][0] && uint32(r) <= colorKey[0][1] &&
						uint32(g) >= colorKey[1][0] && uint32(g) <= colorKey[1][1] &&
						uint32(bl) >= colorKey[2][0] && uint32(bl) <= colorKey[2][1] {
						a = 0
					} else {
						a = 255
					}
				}
			}
			if invertChans {
				r, g, bl = 255-r, 255-g, 255-bl
			}
			dOff := y*out.Stride + x*4
			out.Pix[dOff] = r
			out.Pix[dOff+1] = g
			out.Pix[dOff+2] = bl
			out.Pix[dOff+3] = a
		}
	}
	return out
}

func (d *Document) decodeGrayMask(stm *Stream, targetW, targetH int) []byte {
	if stm == nil || stm.Dict == nil {
		return nil
	}
	sw64, ok1 := AsInt(d.Resolve(stm.Dict.Get("Width")))
	sh64, ok2 := AsInt(d.Resolve(stm.Dict.Get("Height")))
	if !ok1 || !ok2 || sw64 <= 0 || sh64 <= 0 {
		return nil
	}
	if err := d.budget.checkImagePixels(sw64, sh64); err != nil {
		return nil
	}
	sw, sh := int(sw64), int(sh64)
	filters := d.resolveStreamFilters(stm.Dict)
	lastFilter := ""
	if len(filters) > 0 {
		lastFilter = filters[len(filters)-1]
	}
	if lastFilter == "JPXDecode" {
		return nil
	}

	var samples []byte
	if lastFilter == "DCTDecode" || lastFilter == "DCT" {
		jpegBytes, err := d.DecodeStream(stm)
		if err != nil || len(jpegBytes) == 0 {
			return nil
		}
		img, err := jpeg.Decode(bytes.NewReader(jpegBytes))
		if err != nil {
			return nil
		}
		b := img.Bounds()
		if b.Dx() != sw || b.Dy() != sh {
			return nil
		}
		decodeArr := d.parseDecodeArray(stm.Dict.Get("Decode"), 1, 8, csGray)
		lo, hi := decodeArr[0][0], decodeArr[0][1]
		hasCustomDecode := lo != 0 || hi != 1
		samples = make([]byte, sw*sh)
		if gImg, ok := img.(*image.Gray); ok {
			for y := 0; y < sh; y++ {
				for x := 0; x < sw; x++ {
					v := gImg.GrayAt(b.Min.X+x, b.Min.Y+y).Y
					if hasCustomDecode {
						t := float64(v) / 255.0
						v = clampByte(((1.0-t)*lo + t*hi) * 255.0)
					}
					samples[y*sw+x] = v
				}
			}
		} else {
			for y := 0; y < sh; y++ {
				for x := 0; x < sw; x++ {
					cr, cg, cb, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
					r, g, bl := int(cr>>8), int(cg>>8), int(cb>>8)
					v := byte((2126*r + 7152*g + 722*bl + 5000) / 10000)
					if hasCustomDecode {
						t := float64(v) / 255.0
						v = clampByte(((1.0-t)*lo + t*hi) * 255.0)
					}
					samples[y*sw+x] = v
				}
			}
		}
	} else {
		raw, err := d.DecodeStream(stm)
		if err != nil || len(raw) == 0 {
			return nil
		}
		bpc := 8
		if lastFilter == "JBIG2Decode" {
			bpc = 1
		} else if isMask, ok := AsBool(d.Resolve(stm.Dict.Get("ImageMask"))); ok && isMask {
			bpc = 1
		}
		if v, ok := AsInt(d.Resolve(stm.Dict.Get("BitsPerComponent"))); ok && v > 0 {
			bpc = int(v)
		}
		if bpc != 1 && bpc != 2 && bpc != 4 && bpc != 8 && bpc != 16 {
			return nil
		}
		decodeArr := d.parseDecodeArray(stm.Dict.Get("Decode"), 1, bpc, csGray)
		samples = unpackGrayRowSamples(raw, sw, sh, bpc, decodeArr[0])
		if samples == nil {
			return nil
		}
	}

	if sw == targetW && sh == targetH {
		return samples
	}
	// Nearest-neighbor resample when mask dimensions differ from parent image.
	resampled := make([]byte, targetW*targetH)
	for y := 0; y < targetH; y++ {
		sy := (y * sh) / targetH
		for x := 0; x < targetW; x++ {
			sx := (x * sw) / targetW
			resampled[y*targetW+x] = samples[sy*sw+sx]
		}
	}
	return resampled
}

func unpackGrayRowSamples(raw []byte, w, h, bpc int, dec [2]float64) []byte {
	rowBytes := (w*bpc + 7) / 8
	if len(raw) < rowBytes*h {
		return nil
	}
	out := make([]byte, w*h)
	maxSample := float64((uint32(1) << bpc) - 1)
	if maxSample <= 0 {
		maxSample = 1
	}
	for y := 0; y < h; y++ {
		row := raw[y*rowBytes:]
		bitPos := 0
		for x := 0; x < w; x++ {
			s := readSampleBits(row, bitPos, bpc)
			bitPos += bpc
			v := dec[0] + (float64(s)/maxSample)*(dec[1]-dec[0])
			out[y*w+x] = clampByte(v * 255.0)
		}
	}
	return out
}

func readSampleBits(row []byte, bitPos, bpc int) int {
	switch bpc {
	case 8:
		return int(row[bitPos>>3])
	case 16:
		off := bitPos >> 3
		return (int(row[off]) << 8) | int(row[off+1])
	case 1:
		b := row[bitPos>>3]
		return int((b >> uint(7-(bitPos&7))) & 1)
	case 2:
		b := row[bitPos>>3]
		return int((b >> uint(6-(bitPos&7))) & 0x3)
	case 4:
		b := row[bitPos>>3]
		return int((b >> uint(4-(bitPos&7))) & 0xF)
	default:
		return 0
	}
}

func clampByte(v float64) byte {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return byte(math.Round(v))
}

func pixelsToNRGBA(data []byte, w, h, bpc int, cs colorSpaceKind, dnComps int, palette [][3]byte, decodeArr [][2]float64, alpha []byte) *image.NRGBA {
	comps := colorSpaceComponents(cs, dnComps)
	rowBits := w * comps * bpc
	rowBytes := (rowBits + 7) / 8
	if len(data) < rowBytes*h {
		return nil
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	pix := img.Pix
	stride := img.Stride

	// Integer fast-path for standard 8bpc images with default [0 1] Decode arrays.
	isDefaultDecode := func(n int) bool {
		if len(decodeArr) < n {
			return false
		}
		for k := 0; k < n; k++ {
			if decodeArr[k][0] != 0 || decodeArr[k][1] != 1 {
				return false
			}
		}
		return true
	}
	if bpc == 8 {
		switch cs {
		case csGray:
			if isDefaultDecode(1) {
				for y := 0; y < h; y++ {
					src := data[y*rowBytes:]
					dstOff := y * stride
					aBase := y * w
					for x := 0; x < w; x++ {
						g := src[x]
						pix[dstOff] = g
						pix[dstOff+1] = g
						pix[dstOff+2] = g
						pix[dstOff+3] = alphaAt(alpha, aBase+x)
						dstOff += 4
					}
				}
				return img
			}
		case csIndexed:
			if len(palette) > 0 && isDefaultDecode(1) {
				maxP := len(palette)
				for y := 0; y < h; y++ {
					src := data[y*rowBytes:]
					dstOff := y * stride
					aBase := y * w
					for x := 0; x < w; x++ {
						pIdx := int(src[x])
						if pIdx >= maxP {
							pIdx = 0
						}
						p := palette[pIdx]
						pix[dstOff] = p[0]
						pix[dstOff+1] = p[1]
						pix[dstOff+2] = p[2]
						pix[dstOff+3] = alphaAt(alpha, aBase+x)
						dstOff += 4
					}
				}
				return img
			}
		case csRGB:
			if isDefaultDecode(3) {
				for y := 0; y < h; y++ {
					src := data[y*rowBytes:]
					dstOff := y * stride
					aBase := y * w
					sOff := 0
					for x := 0; x < w; x++ {
						pix[dstOff] = src[sOff]
						pix[dstOff+1] = src[sOff+1]
						pix[dstOff+2] = src[sOff+2]
						pix[dstOff+3] = alphaAt(alpha, aBase+x)
						dstOff += 4
						sOff += 3
					}
				}
				return img
			}
		}
	}

	maxSample := float64((uint32(1) << bpc) - 1)
	if maxSample <= 0 {
		maxSample = 1
	}

	for y := 0; y < h; y++ {
		row := data[y*rowBytes:]
		bitPos := 0
		dstOff := y * stride
		aBase := y * w
		for x := 0; x < w; x++ {
			a := alphaAt(alpha, aBase+x)
			var r8, g8, b8 byte
			switch cs {
			case csGray:
				s := readSampleBits(row, bitPos, bpc)
				bitPos += bpc
				v := decodeArr[0][0] + (float64(s)/maxSample)*(decodeArr[0][1]-decodeArr[0][0])
				g := clampByte(v * 255.0)
				r8, g8, b8 = g, g, g

			case csSeparation:
				s := readSampleBits(row, bitPos, bpc)
				bitPos += bpc
				tint := decodeArr[0][0] + (float64(s)/maxSample)*(decodeArr[0][1]-decodeArr[0][0])
				g := clampByte((1.0 - tint) * 255.0)
				r8, g8, b8 = g, g, g

			case csDeviceN:
				maxTint := 0.0
				for k := 0; k < comps; k++ {
					s := readSampleBits(row, bitPos, bpc)
					bitPos += bpc
					t := decodeArr[k][0] + (float64(s)/maxSample)*(decodeArr[k][1]-decodeArr[k][0])
					if t > maxTint {
						maxTint = t
					}
				}
				g := clampByte((1.0 - maxTint) * 255.0)
				r8, g8, b8 = g, g, g

			case csIndexed:
				if len(palette) == 0 {
					return nil
				}
				s := readSampleBits(row, bitPos, bpc)
				bitPos += bpc
				mapped := decodeArr[0][0] + (float64(s)/maxSample)*(decodeArr[0][1]-decodeArr[0][0])
				pIdx := int(math.Round(mapped))
				if pIdx < 0 || pIdx >= len(palette) {
					pIdx = 0
				}
				p := palette[pIdx]
				r8, g8, b8 = p[0], p[1], p[2]

			case csCMYK:
				var cVal [4]float64
				for k := 0; k < 4; k++ {
					s := readSampleBits(row, bitPos, bpc)
					bitPos += bpc
					cVal[k] = decodeArr[k][0] + (float64(s)/maxSample)*(decodeArr[k][1]-decodeArr[k][0])
				}
				rgb := cmykToRGB(cVal[0], cVal[1], cVal[2], cVal[3])
				r8 = clampByte(rgb[0] * 255.0)
				g8 = clampByte(rgb[1] * 255.0)
				b8 = clampByte(rgb[2] * 255.0)

			default: // csRGB
				var rgb [3]float64
				for k := 0; k < 3; k++ {
					s := readSampleBits(row, bitPos, bpc)
					bitPos += bpc
					rgb[k] = decodeArr[k][0] + (float64(s)/maxSample)*(decodeArr[k][1]-decodeArr[k][0])
				}
				r8 = clampByte(rgb[0] * 255.0)
				g8 = clampByte(rgb[1] * 255.0)
				b8 = clampByte(rgb[2] * 255.0)
			}
			pix[dstOff] = r8
			pix[dstOff+1] = g8
			pix[dstOff+2] = b8
			pix[dstOff+3] = a
			dstOff += 4
		}
	}
	return img
}

func alphaAt(alpha []byte, idx int) byte {
	if idx >= 0 && idx < len(alpha) {
		return alpha[idx]
	}
	return 255
}
