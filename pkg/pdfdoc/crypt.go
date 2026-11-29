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
)

var (
	ErrEncryptedPDF = errors.New("pdf requires a password or uses unsupported encryption")
)

var pdfPadding = []byte{
	0x28, 0xBF, 0x4E, 0x5E, 0x4E, 0x75, 0x8A, 0x41,
	0x64, 0x00, 0x4E, 0x56, 0xFF, 0xFA, 0x01, 0x08,
	0x2E, 0x2E, 0x00, 0xB6, 0xD0, 0x68, 0x3E, 0x80,
	0x2F, 0x0C, 0xA9, 0xFE, 0x64, 0x53, 0x69, 0x7A,
}

type cryptMethod int

const (
	cryptNone cryptMethod = iota
	cryptRC4
	cryptAES128
	cryptAES256
)

type securityHandler struct {
	v               int
	r               int
	key             []byte
	stmMethod       cryptMethod
	strMethod       cryptMethod
	cfMethods       map[string]cryptMethod
	encryptMetadata bool
	encryptObjNum   int
}

func newSecurityHandler(doc *Document, enc Dict, encryptObjNum int, fileID []byte, password string) (*securityHandler, error) {
	if enc == nil {
		return nil, nil
	}
	resolveObj := func(obj Object) Object {
		if doc != nil {
			return doc.Resolve(obj)
		}
		return obj
	}

	if filter, ok := AsName(resolveObj(enc.Get("Filter"))); ok && filter != "Standard" {
		return nil, fmt.Errorf("%w: filter %s", ErrEncryptedPDF, filter)
	}

	v, _ := AsInt(resolveObj(enc.Get("V")))
	r, _ := AsInt(resolveObj(enc.Get("R")))
	lengthBits, ok := AsInt(resolveObj(enc.Get("Length")))
	if !ok || lengthBits <= 0 {
		if v <= 1 {
			lengthBits = 40
		} else {
			lengthBits = 128
		}
	}
	if v == 5 {
		lengthBits = 256
	}
	keyLen := int(lengthBits) / 8
	if v == 1 {
		keyLen = 5
	} else if v == 2 || v == 4 {
		if lengthBits%8 != 0 || keyLen < 5 || keyLen > 16 {
			return nil, fmt.Errorf("%w: invalid key length %d bits", ErrEncryptedPDF, lengthBits)
		}
	}

	encryptMetadata := true
	if em, ok := AsBool(resolveObj(enc.Get("EncryptMetadata"))); ok {
		encryptMetadata = em
	}

	oBytes, _ := AsString(resolveObj(enc.Get("O")))
	uBytes, _ := AsString(resolveObj(enc.Get("U")))
	pVal, _ := AsInt(resolveObj(enc.Get("P")))

	sh := &securityHandler{
		v:               int(v),
		r:               int(r),
		encryptMetadata: encryptMetadata,
		encryptObjNum:   encryptObjNum,
	}

	switch {
	case v == 1 || v == 2 || v == 4:
		sh.cfMethods, sh.stmMethod, sh.strMethod = resolveCryptFilters(doc, enc, int(v))
		key, ok := authenticateLegacy(password, oBytes, uBytes, int32(pVal), fileID, int(r), keyLen, encryptMetadata)
		if !ok && int(r) >= 4 && !encryptMetadata {
			// Quirk retry: some generators hash without 0xFFFFFFFF even when /EncryptMetadata is false.
			key, ok = authenticateLegacy(password, oBytes, uBytes, int32(pVal), fileID, int(r), keyLen, true)
		}
		if !ok {
			return nil, ErrEncryptedPDF
		}
		sh.key = key
		return sh, nil

	case v == 5 && (r == 5 || r == 6):
		sh.cfMethods, sh.stmMethod, sh.strMethod = resolveCryptFilters(doc, enc, int(v))
		ueBytes, _ := AsString(resolveObj(enc.Get("UE")))
		oeBytes, _ := AsString(resolveObj(enc.Get("OE")))
		key, ok := deriveKeyV5(password, int(r), uBytes, ueBytes, oBytes, oeBytes)
		if !ok {
			return nil, ErrEncryptedPDF
		}
		sh.key = key
		return sh, nil

	default:
		return nil, fmt.Errorf("%w: V=%d R=%d", ErrEncryptedPDF, v, r)
	}
}

func resolveCryptFilters(doc *Document, enc Dict, v int) (map[string]cryptMethod, cryptMethod, cryptMethod) {
	if v < 4 {
		return nil, cryptRC4, cryptRC4
	}
	resolveObj := func(obj Object) Object {
		if doc != nil {
			return doc.Resolve(obj)
		}
		return obj
	}

	methods := map[string]cryptMethod{
		"Identity": cryptNone,
	}
	if cfDict, ok := AsDict(resolveObj(enc.Get("CF"))); ok && cfDict != nil {
		for k, val := range cfDict {
			if cfd, ok := AsDict(resolveObj(val)); ok && cfd != nil {
				cfm, _ := AsName(resolveObj(cfd.Get("CFM")))
				switch cfm {
				case "None":
					methods[string(k)] = cryptNone
				case "V2":
					methods[string(k)] = cryptRC4
				case "AESV2":
					methods[string(k)] = cryptAES128
				case "AESV3":
					methods[string(k)] = cryptAES256
				default:
					methods[string(k)] = cryptNone
				}
			}
		}
	}

	defaultMethod := cryptNone
	if v == 5 {
		defaultMethod = cryptAES256
	}
	lookup := func(key Name) cryptMethod {
		name, ok := AsName(resolveObj(enc.Get(key)))
		if !ok || name == "" {
			if v == 5 {
				return cryptAES256
			}
			return cryptNone // ISO 32000-1 §7.6.1: default for /StmF and /StrF is Identity
		}
		if name == "Identity" {
			return cryptNone
		}
		if m, exists := methods[name]; exists {
			return m
		}
		return defaultMethod
	}

	return methods, lookup("StmF"), lookup("StrF")
}

func authenticateLegacy(password string, oBytes, uBytes []byte, pVal int32, fileID []byte, r, keyLen int, encryptMetadata bool) ([]byte, bool) {
	if key, ok := deriveKeyLegacy(password, oBytes, uBytes, pVal, fileID, r, keyLen, encryptMetadata); ok {
		return key, true
	}
	return deriveKeyLegacyOwner(password, oBytes, uBytes, pVal, fileID, r, keyLen, encryptMetadata)
}

func padPassword(password string) []byte {
	raw := []byte(password)
	out := make([]byte, 32)
	if len(raw) >= 32 {
		copy(out, raw[:32])
		return out
	}
	copy(out, raw)
	copy(out[len(raw):], pdfPadding[:32-len(raw)])
	return out
}

func deriveKeyLegacy(password string, oBytes, uBytes []byte, pVal int32, fileID []byte, r, keyLen int, encryptMetadata bool) ([]byte, bool) {
	return deriveKeyLegacyWithPadded(padPassword(password), oBytes, uBytes, pVal, fileID, r, keyLen, encryptMetadata)
}

// deriveKeyLegacyOwner authenticates an R2-R4 Owner password using Algorithm 3 (reverse owner hash + decrypt /O) then Algorithm 2/4/5.
func deriveKeyLegacyOwner(ownerPassword string, oBytes, uBytes []byte, pVal int32, fileID []byte, r, keyLen int, encryptMetadata bool) ([]byte, bool) {
	if len(oBytes) < 32 || len(uBytes) < 32 || keyLen <= 0 || keyLen > 16 {
		return nil, false
	}
	sum := md5.Sum(padPassword(ownerPassword))
	ownerKey := sum[:]
	if r >= 3 {
		for i := 0; i < 50; i++ {
			s := md5.Sum(ownerKey)
			ownerKey = s[:]
		}
	}
	rec := append([]byte(nil), oBytes[:32]...)
	if r == 2 {
		c, err := rc4.NewCipher(ownerKey[:keyLen])
		if err != nil {
			return nil, false
		}
		c.XORKeyStream(rec, rec)
	} else {
		for i := 19; i >= 0; i-- {
			iterKey := make([]byte, keyLen)
			for j := 0; j < keyLen; j++ {
				iterKey[j] = ownerKey[j] ^ byte(i)
			}
			c, err := rc4.NewCipher(iterKey)
			if err != nil {
				return nil, false
			}
			c.XORKeyStream(rec, rec)
		}
	}
	return deriveKeyLegacyWithPadded(rec, oBytes, uBytes, pVal, fileID, r, keyLen, encryptMetadata)
}

func deriveKeyLegacyWithPadded(padded, oBytes, uBytes []byte, pVal int32, fileID []byte, r, keyLen int, encryptMetadata bool) ([]byte, bool) {
	if len(oBytes) < 32 || len(uBytes) < 32 || keyLen <= 0 || keyLen > 16 {
		return nil, false
	}
	h := md5.New()
	_, _ = h.Write(padded)
	_, _ = h.Write(oBytes[:32])
	var pBuf [4]byte
	binary.LittleEndian.PutUint32(pBuf[:], uint32(pVal))
	_, _ = h.Write(pBuf[:])
	_, _ = h.Write(fileID)
	if r >= 4 && !encryptMetadata {
		_, _ = h.Write([]byte{0xFF, 0xFF, 0xFF, 0xFF})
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
		c, err := rc4.NewCipher(fileKey)
		if err != nil {
			return nil, false
		}
		buf := append([]byte(nil), pdfPadding...)
		c.XORKeyStream(buf, buf)
		return fileKey, bytes.Equal(buf, uBytes[:32])
	}

	// R3 / R4 verification: Algorithm 5
	uh := md5.New()
	_, _ = uh.Write(pdfPadding)
	_, _ = uh.Write(fileID)
	uDigest := uh.Sum(nil)
	buf := append([]byte(nil), uDigest[:16]...)
	for i := 0; i < 20; i++ {
		iterKey := make([]byte, len(fileKey))
		for j := range fileKey {
			iterKey[j] = fileKey[j] ^ byte(i)
		}
		c, err := rc4.NewCipher(iterKey)
		if err != nil {
			return nil, false
		}
		c.XORKeyStream(buf, buf)
	}
	return fileKey, bytes.Equal(buf, uBytes[:16])
}

func deriveKeyV5(password string, r int, uBytes, ueBytes, oBytes, oeBytes []byte) ([]byte, bool) {
	pw := []byte(password)
	if len(pw) > 127 {
		pw = pw[:127]
	}

	// Try User password first
	if len(uBytes) >= 48 && len(ueBytes) >= 32 {
		valSalt := uBytes[32:40]
		keySalt := uBytes[40:48]
		var hash []byte
		if r == 5 {
			s := sha256.Sum256(append(append([]byte(nil), pw...), valSalt...))
			hash = s[:]
		} else {
			hash = algo2A(pw, valSalt, nil)
		}
		if bytes.Equal(hash, uBytes[:32]) {
			var unwrapKey []byte
			if r == 5 {
				s := sha256.Sum256(append(append([]byte(nil), pw...), keySalt...))
				unwrapKey = s[:]
			} else {
				unwrapKey = algo2A(pw, keySalt, nil)
			}
			if key, err := aesCBCDecryptNoPad(unwrapKey, make([]byte, 16), ueBytes[:32]); err == nil {
				return key, true
			}
		}
	}

	// Try Owner password fallback
	if len(oBytes) >= 48 && len(oeBytes) >= 32 && len(uBytes) >= 48 {
		valSalt := oBytes[32:40]
		keySalt := oBytes[40:48]
		var hash []byte
		if r == 5 {
			buf := append(append([]byte(nil), pw...), valSalt...)
			buf = append(buf, uBytes[:48]...)
			s := sha256.Sum256(buf)
			hash = s[:]
		} else {
			hash = algo2A(pw, valSalt, uBytes[:48])
		}
		if bytes.Equal(hash, oBytes[:32]) {
			var unwrapKey []byte
			if r == 5 {
				buf := append(append([]byte(nil), pw...), keySalt...)
				buf = append(buf, uBytes[:48]...)
				s := sha256.Sum256(buf)
				unwrapKey = s[:]
			} else {
				unwrapKey = algo2A(pw, keySalt, uBytes[:48])
			}
			if key, err := aesCBCDecryptNoPad(unwrapKey, make([]byte, 16), oeBytes[:32]); err == nil {
				return key, true
			}
		}
	}
	return nil, false
}

// ISO 32000-2 §7.6.4.3.4 Algorithm 2.A (PDF 2.0 / R6 hardened KDF).
func algo2A(password, salt, udata []byte) []byte {
	init := make([]byte, 0, len(password)+len(salt)+len(udata))
	init = append(init, password...)
	init = append(init, salt...)
	init = append(init, udata...)
	kSum := sha256.Sum256(init)
	k := kSum[:]

	round := 0
	for {
		k1Unit := make([]byte, 0, len(password)+len(k)+len(udata))
		k1Unit = append(k1Unit, password...)
		k1Unit = append(k1Unit, k...)
		k1Unit = append(k1Unit, udata...)

		k1 := make([]byte, 0, len(k1Unit)*64)
		for i := 0; i < 64; i++ {
			k1 = append(k1, k1Unit...)
		}

		block, err := aes.NewCipher(k[:16])
		if err != nil {
			return k
		}
		e := make([]byte, len(k1))
		cipher.NewCBCEncrypter(block, k[16:32]).CryptBlocks(e, k1)

		var mod uint64
		for i := 0; i < 16; i++ {
			mod = (mod*256 + uint64(e[i])) % 3
		}
		switch mod {
		case 0:
			s := sha256.Sum256(e)
			k = s[:]
		case 1:
			s := sha512.Sum384(e)
			k = s[:]
		case 2:
			s := sha512.Sum512(e)
			k = s[:]
		}

		round++
		if round >= 64 && int(e[len(e)-1]) <= round-32 {
			break
		}
		if round > 4096 {
			break
		}
	}
	return k[:32]
}

func (s *securityHandler) objectKey(objNum, gen int, isAES bool) []byte {
	h := md5.New()
	_, _ = h.Write(s.key)
	var b [5]byte
	b[0] = byte(objNum)
	b[1] = byte(objNum >> 8)
	b[2] = byte(objNum >> 16)
	b[3] = byte(gen)
	b[4] = byte(gen >> 8)
	_, _ = h.Write(b[:])
	if isAES {
		_, _ = h.Write([]byte("sAlT"))
	}
	sum := h.Sum(nil)
	n := len(s.key) + 5
	if n > 16 {
		n = 16
	}
	return sum[:n]
}

func (s *securityHandler) decryptBytes(data []byte, objNum, gen int, method cryptMethod) ([]byte, error) {
	if s == nil || method == cryptNone || len(data) == 0 {
		return data, nil
	}
	switch method {
	case cryptRC4:
		key := s.objectKey(objNum, gen, false)
		c, err := rc4.NewCipher(key)
		if err != nil {
			return nil, err
		}
		out := make([]byte, len(data))
		c.XORKeyStream(out, data)
		return out, nil
	case cryptAES128, cryptAES256:
		if len(data) < 16 {
			return nil, fmt.Errorf("invalid AES encrypted payload shorter than IV (%d bytes)", len(data))
		}
		if len(data) == 16 {
			// IV-only encrypted empty string/stream.
			return []byte{}, nil
		}
		key := s.key
		if method == cryptAES128 {
			key = s.objectKey(objNum, gen, true)
		}
		iv := data[:16]
		ciphertext := data[16:]
		if len(ciphertext)%aes.BlockSize != 0 {
			return nil, fmt.Errorf("invalid AES encrypted length %d", len(ciphertext))
		}
		plain, err := aesCBCDecryptNoPad(key, iv, ciphertext)
		if err != nil {
			return nil, err
		}
		return pkcs7Unpad(plain)
	default:
		return data, nil
	}
}

func aesCBCDecryptNoPad(key, iv, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(iv) != aes.BlockSize || len(ciphertext)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("invalid AES block size")
	}
	out := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, ciphertext)
	return out, nil
}

func pkcs7Unpad(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	pad := int(data[len(data)-1])
	if pad == 0 || pad > aes.BlockSize || pad > len(data) {
		return data, nil
	}
	for i := len(data) - pad; i < len(data); i++ {
		if int(data[i]) != pad {
			return data, nil
		}
	}
	return data[:len(data)-pad], nil
}

func (s *securityHandler) streamMethod(dict Dict) cryptMethod {
	method := s.stmMethod
	filters, parms := extractFilterPipeline(dict)
	if len(filters) > 0 && filters[0] == "Crypt" {
		method = s.stmMethod
		if len(parms) > 0 && parms[0] != nil {
			if name, ok := parms[0].GetName("Name"); ok && name != "" {
				if name == "Identity" {
					return cryptNone
				}
				if m, ok := s.cfMethods[name]; ok {
					return m
				}
			}
		}
	}
	return method
}

func (s *securityHandler) decryptObject(obj Object, objNum, gen, depth int) Object {
	if s == nil || objNum == s.encryptObjNum || depth > 64 {
		return obj
	}
	switch v := obj.(type) {
	case String:
		dec, err := s.decryptBytes(v.Bytes, objNum, gen, s.strMethod)
		if err == nil {
			return String{Bytes: dec, IsHex: v.IsHex}
		}
		return v
	case Array:
		out := make(Array, len(v))
		for i, item := range v {
			out[i] = s.decryptObject(item, objNum, gen, depth+1)
		}
		return out
	case Dict:
		isSig := false
		if tp, ok := v.GetName("Type"); ok && tp == "Sig" {
			isSig = true
		}
		out := make(Dict, len(v))
		for k, val := range v {
			if isSig && k == "Contents" {
				// Signature /Contents strings are never encrypted (ISO 32000-1 §7.6.1).
				out[k] = val
				continue
			}
			out[k] = s.decryptObject(val, objNum, gen, depth+1)
		}
		return out
	case *Stream:
		if v == nil {
			return v
		}
		decDict := s.decryptObject(v.Dict, objNum, gen, depth+1).(Dict)
		tp, _ := decDict.GetName("Type")
		// Never decrypt /Type /XRef streams, and honor /EncryptMetadata false for /Type /Metadata streams.
		skipRaw := tp == "XRef" || (tp == "Metadata" && !s.encryptMetadata)
		raw := v.Raw
		if !skipRaw {
			method := s.streamMethod(decDict)
			if dec, err := s.decryptBytes(v.Raw, objNum, gen, method); err == nil {
				raw = dec
			}
		}
		return &Stream{Dict: decDict, Raw: raw, Obj: v.Obj}
	default:
		return obj
	}
}
