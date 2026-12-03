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
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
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
	cryptUnsupported
)

type securityHandler struct {
	doc             *Document
	v               int
	r               int
	key             []byte
	permissions     int32
	stmMethod       cryptMethod
	strMethod       cryptMethod
	efMethod        cryptMethod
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

	if filter, ok := AsName(resolveObj(enc.Get("Filter"))); ok && filter != "" && filter != "Standard" {
		return nil, fmt.Errorf("%w: filter %s", ErrEncryptedPDF, filter)
	}

	v, hasV := AsInt(resolveObj(enc.Get("V")))
	r, _ := AsInt(resolveObj(enc.Get("R")))
	if !hasV && r == 0 {
		// Standard dict without /V or /R is unencrypted/unknown.
		return nil, nil
	}
	lengthBits, hasLength := AsInt(resolveObj(enc.Get("Length")))
	if !hasLength || lengthBits <= 0 {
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
	switch v {
	case 0:
		if lengthBits%8 != 0 || keyLen < 5 || keyLen > 16 {
			keyLen = 5
		}
	case 1:
		keyLen = 5
	case 2, 4:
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
		doc:             doc,
		v:               int(v),
		r:               int(r),
		permissions:     int32(pVal),
		encryptMetadata: encryptMetadata,
		encryptObjNum:   encryptObjNum,
	}

	switch {
	case v == 0 || v == 1 || v == 2 || v == 4:
		cfRes, err := resolveCryptFilters(doc, enc, int(v))
		if err != nil {
			return nil, err
		}
		sh.cfMethods = cfRes.methods
		sh.stmMethod = cfRes.stmMethod
		sh.strMethod = cfRes.strMethod
		sh.efMethod = cfRes.efMethod
		if v == 4 && !hasLength {
			if cfRes.strKeyLen > 0 {
				keyLen = cfRes.strKeyLen
			} else if cfRes.stmKeyLen > 0 {
				keyLen = cfRes.stmKeyLen
			} else if cfRes.efKeyLen > 0 {
				keyLen = cfRes.efKeyLen
			} else if cfRes.strMethod == cryptAES128 || cfRes.stmMethod == cryptAES128 || cfRes.efMethod == cryptAES128 {
				// ISO 32000-1 Table 25: AESV2 requires 128-bit (16-byte) key
				keyLen = 16
			}
		}
		key, ok := authenticateLegacy(password, oBytes, uBytes, int32(pVal), fileID, int(r), keyLen, encryptMetadata)
		if !ok && v == 4 && hasLength {
			// Fallback: honor /CF/<name>/Length or 16 bytes when /AESV2 is declared with stale /Length.
			aesFallback := 0
			if cfRes.strMethod == cryptAES128 || cfRes.stmMethod == cryptAES128 || cfRes.efMethod == cryptAES128 {
				aesFallback = 16
			}
			for _, cfLen := range []int{cfRes.strKeyLen, cfRes.stmKeyLen, cfRes.efKeyLen, aesFallback} {
				if cfLen > 0 && cfLen != keyLen {
					if k2, ok2 := authenticateLegacy(password, oBytes, uBytes, int32(pVal), fileID, int(r), cfLen, encryptMetadata); ok2 {
						key, ok = k2, true
						keyLen = cfLen
						break
					}
				}
			}
		}
		if !ok && int(r) >= 4 && !encryptMetadata {
			// Quirk retry: some generators hash without 0xFFFFFFFF even when /EncryptMetadata is false.
			key, ok = authenticateLegacy(password, oBytes, uBytes, int32(pVal), fileID, int(r), keyLen, true)
		}
		if !ok && password == "" && v >= 4 && sh.strMethod == cryptNone && sh.stmMethod == cryptNone && isEFOpenOnly(doc, enc) {
			sh.key = nil
			return sh, nil
		}
		if !ok {
			return nil, ErrEncryptedPDF
		}
		sh.key = key
		return sh, nil

	case v == 5 && (r == 5 || r == 6):
		cfRes, err := resolveCryptFilters(doc, enc, int(v))
		if err != nil {
			return nil, err
		}
		sh.cfMethods = cfRes.methods
		sh.stmMethod = cfRes.stmMethod
		sh.strMethod = cfRes.strMethod
		sh.efMethod = cfRes.efMethod
		ueBytes, _ := AsString(resolveObj(enc.Get("UE")))
		oeBytes, _ := AsString(resolveObj(enc.Get("OE")))
		key, ok := deriveKeyV5(password, int(r), uBytes, ueBytes, oBytes, oeBytes)
		if !ok && password == "" && sh.strMethod == cryptNone && sh.stmMethod == cryptNone && isEFOpenOnly(doc, enc) {
			sh.key = nil
			return sh, nil
		}
		if !ok {
			return nil, ErrEncryptedPDF
		}
		sh.key = key
		if r == 6 {
			if permsBytes, okPerms := AsString(resolveObj(enc.Get("Perms"))); okPerms && len(permsBytes) >= 16 {
				if plain, err := aesCBCDecryptNoPad(key, make([]byte, 16), permsBytes[:16]); err == nil && len(plain) == 16 && bytes.Equal(plain[9:12], []byte("adb")) {
					sh.permissions &= int32(binary.LittleEndian.Uint32(plain[:4]))
				}
			}
		}
		return sh, nil

	default:
		return nil, fmt.Errorf("%w: V=%d R=%d", ErrEncryptedPDF, v, r)
	}
}

type resolvedCryptFilters struct {
	methods   map[string]cryptMethod
	keyLens   map[string]int
	stmMethod cryptMethod
	strMethod cryptMethod
	efMethod  cryptMethod
	stmKeyLen int
	strKeyLen int
	efKeyLen  int
}

func resolveCryptFilters(doc *Document, enc Dict, v int) (resolvedCryptFilters, error) {
	if v < 4 {
		return resolvedCryptFilters{stmMethod: cryptRC4, strMethod: cryptRC4, efMethod: cryptRC4}, nil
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
	keyLens := make(map[string]int)
	if cfDict, ok := AsDict(resolveObj(enc.Get("CF"))); ok && cfDict != nil {
		for k, val := range cfDict {
			if cfd, ok := AsDict(resolveObj(val)); ok && cfd != nil {
				cfm, _ := AsName(resolveObj(cfd.Get("CFM")))
				switch cfm {
				case "", "None":
					methods[string(k)] = cryptNone
				case "V2":
					methods[string(k)] = cryptRC4
				case "AESV2":
					methods[string(k)] = cryptAES128
				case "AESV3":
					methods[string(k)] = cryptAES256
				default:
					methods[string(k)] = cryptUnsupported
				}
				if cfLen, ok := AsInt(resolveObj(cfd.Get("Length"))); ok && cfLen > 0 {
					if cfLen >= 5 && cfLen <= 16 {
						keyLens[string(k)] = int(cfLen)
					} else if cfLen >= 40 && cfLen <= 128 && cfLen%8 == 0 {
						keyLens[string(k)] = int(cfLen / 8)
					}
				}
			}
		}
	}

	defaultMethod := cryptNone
	if v == 5 {
		defaultMethod = cryptAES256
	}
	lookup := func(key Name) (cryptMethod, int, error) {
		name, ok := AsName(resolveObj(enc.Get(key)))
		if !ok || name == "" {
			if v == 5 {
				return cryptAES256, 32, nil
			}
			return cryptNone, 0, nil // ISO 32000-1 §7.6.1: default for /StmF and /StrF is Identity
		}
		if name == "Identity" {
			return cryptNone, 0, nil
		}
		if m, exists := methods[name]; exists {
			if m == cryptUnsupported {
				return 0, 0, fmt.Errorf("%w: unsupported /%s crypt filter %q", ErrEncryptedPDF, key, name)
			}
			return m, keyLens[name], nil
		}
		return defaultMethod, 0, nil
	}

	stmM, stmKL, err := lookup("StmF")
	if err != nil {
		return resolvedCryptFilters{}, err
	}
	strM, strKL, err := lookup("StrF")
	if err != nil {
		return resolvedCryptFilters{}, err
	}
	efM, efKL := stmM, stmKL
	if efName, ok := AsName(resolveObj(enc.Get("EFF"))); ok && efName != "" {
		efM, efKL, err = lookup("EFF")
		if err != nil {
			return resolvedCryptFilters{}, err
		}
	}
	return resolvedCryptFilters{
		methods:   methods,
		keyLens:   keyLens,
		stmMethod: stmM,
		strMethod: strM,
		efMethod:  efM,
		stmKeyLen: stmKL,
		strKeyLen: strKL,
		efKeyLen:  efKL,
	}, nil
}

func isEFOpenOnly(doc *Document, enc Dict) bool {
	if enc == nil {
		return false
	}
	resolveObj := func(obj Object) Object {
		if doc != nil {
			return doc.Resolve(obj)
		}
		return obj
	}
	cfDict, ok := AsDict(resolveObj(enc.Get("CF")))
	if !ok || cfDict == nil {
		return false
	}
	encryptingCount := 0
	for _, val := range cfDict {
		cfd, ok := AsDict(resolveObj(val))
		if !ok || cfd == nil {
			continue
		}
		cfm, _ := AsName(resolveObj(cfd.Get("CFM")))
		if cfm != "V2" && cfm != "AESV2" && cfm != "AESV3" {
			continue
		}
		authEvent, _ := AsName(resolveObj(cfd.Get("AuthEvent")))
		if authEvent != "EFOpen" {
			return false
		}
		encryptingCount++
	}
	return encryptingCount > 0
}

func authenticateLegacy(password string, oBytes, uBytes []byte, pVal int32, fileID []byte, r, keyLen int, encryptMetadata bool) ([]byte, bool) {
	pdfDocRaw := encodePDFDocPassword(password)
	candidates := [][]byte{pdfDocRaw}
	rawUTF8 := []byte(password)
	if !bytes.Equal(rawUTF8, pdfDocRaw) {
		candidates = append(candidates, rawUTF8)
	}
	for _, cand := range candidates {
		padded := padPasswordBytes(cand)
		if key, ok := deriveKeyLegacyWithPadded(padded, oBytes, uBytes, pVal, fileID, r, keyLen, encryptMetadata); ok {
			return key, true
		}
	}
	for _, cand := range candidates {
		if key, ok := deriveKeyLegacyOwnerBytes(cand, oBytes, uBytes, pVal, fileID, r, keyLen, encryptMetadata); ok {
			return key, true
		}
	}
	return nil, false
}

var pdfDocReverse = func() map[rune]byte {
	m := make(map[rune]byte, 256)
	for b, r := range pdfDocEncoding {
		if r != 0 {
			m[r] = byte(b)
		}
	}
	return m
}()

func encodePDFDocPassword(password string) []byte {
	out := make([]byte, 0, len(password))
	for _, r := range password {
		if r == '\uFFFD' {
			out = append(out, 0x9F)
			continue
		}
		if b, ok := pdfDocReverse[r]; ok {
			out = append(out, b)
		}
	}
	return out
}

func padPasswordBytes(raw []byte) []byte {
	out := make([]byte, 32)
	if len(raw) >= 32 {
		copy(out, raw[:32])
		return out
	}
	copy(out, raw)
	copy(out[len(raw):], pdfPadding[:32-len(raw)])
	return out
}

func padPassword(password string) []byte {
	return padPasswordBytes([]byte(password))
}

// deriveKeyLegacyOwnerBytes authenticates an R2-R4 Owner password using Algorithm 3 then Algorithm 2/4/5.
func deriveKeyLegacyOwnerBytes(ownerRaw, oBytes, uBytes []byte, pVal int32, fileID []byte, r, keyLen int, encryptMetadata bool) ([]byte, bool) {
	if len(oBytes) < 32 || len(uBytes) < 32 || keyLen <= 0 || keyLen > 16 {
		return nil, false
	}
	tryOwnerHash := func(hashSliceLen int) ([]byte, bool) {
		sum := md5.Sum(padPasswordBytes(ownerRaw))
		ownerKey := sum[:]
		if r >= 3 {
			for i := 0; i < 50; i++ {
				s := md5.Sum(ownerKey[:hashSliceLen])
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

	// ISO 32000-1 Algorithm 3 step c hashes all 16 MD5 bytes even when keyLen < 16;
	// some legacy writers hash keyLen bytes instead, so try 16 first then keyLen.
	if r >= 3 && keyLen < 16 {
		if key, ok := tryOwnerHash(16); ok {
			return key, true
		}
	}
	return tryOwnerHash(keyLen)
}

func deriveKeyLegacyWithPadded(padded, oBytes, uBytes []byte, pVal int32, fileID []byte, r, keyLen int, encryptMetadata bool) ([]byte, bool) {
	minULen := 32
	if r >= 3 {
		minULen = 16
	}
	if len(oBytes) < 32 || len(uBytes) < minULen || keyLen <= 0 || keyLen > 16 {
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

func saslPrepPassword(pw string) []byte {
	// RFC 4013 SASLprep (used by ISO 32000-2 §7.6.4.3.4 Algorithm 2.A/2.B):
	// map B.1 commonly-mapped-to-nothing codepoints out and non-ASCII spaces (C.1.2) to ' ', then NFKC.
	var b strings.Builder
	b.Grow(len(pw))
	for _, r := range pw {
		switch r {
		case 0x00AD, 0x034F, 0x1806, 0x180B, 0x180C, 0x180D, 0x200B, 0x200C, 0x200D, 0x2060,
			0xFE00, 0xFE01, 0xFE02, 0xFE03, 0xFE04, 0xFE05, 0xFE06, 0xFE07,
			0xFE08, 0xFE09, 0xFE0A, 0xFE0B, 0xFE0C, 0xFE0D, 0xFE0E, 0xFE0F, 0xFEFF:
			continue
		}
		if unicode.IsSpace(r) && r > 0x7F {
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(r)
	}
	prepped := []byte(norm.NFKC.String(b.String()))
	if len(prepped) > 127 {
		prepped = prepped[:127]
	}
	return prepped
}

func deriveKeyV5(password string, r int, uBytes, ueBytes, oBytes, oeBytes []byte) ([]byte, bool) {
	prepped := saslPrepPassword(password)
	candidates := [][]byte{prepped}
	raw := []byte(password)
	if len(raw) > 127 {
		raw = raw[:127]
	}
	if !bytes.Equal(raw, prepped) {
		candidates = append(candidates, raw)
	}
	for _, pw := range candidates {
		if key, ok := deriveKeyV5WithBytes(pw, r, uBytes, ueBytes, oBytes, oeBytes); ok {
			return key, true
		}
	}
	return nil, false
}

func deriveKeyV5WithBytes(pw []byte, r int, uBytes, ueBytes, oBytes, oeBytes []byte) ([]byte, bool) {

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
	var tmp [64]byte
	baseLen := len(s.key)
	var pos int
	if !isAES && s.v == 4 && baseLen < 16 {
		pos = 16
		copy(tmp[:16], s.key)
	} else {
		if baseLen > 32 {
			baseLen = 32
		}
		pos = baseLen
		copy(tmp[:pos], s.key[:baseLen])
	}
	tmp[pos] = byte(objNum)
	tmp[pos+1] = byte(objNum >> 8)
	tmp[pos+2] = byte(objNum >> 16)
	tmp[pos+3] = byte(gen)
	tmp[pos+4] = byte(gen >> 8)
	pos += 5
	if isAES {
		tmp[pos] = 's'
		tmp[pos+1] = 'A'
		tmp[pos+2] = 'l'
		tmp[pos+3] = 'T'
		pos += 4
	}
	sum := md5.Sum(tmp[:pos])
	n := baseLen + 5
	if !isAES && s.v == 4 && baseLen < 16 {
		n = 16 + 5
	}
	if n > 16 {
		n = 16
	}
	out := make([]byte, n)
	copy(out, sum[:n])
	return out
}

func (s *securityHandler) decryptBytes(data []byte, objNum, gen int, method cryptMethod) ([]byte, error) {
	if s == nil || len(s.key) == 0 || method == cryptNone || len(data) == 0 {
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
		if method == cryptAES128 || (method == cryptAES256 && s.v < 5 && s.r < 5 && len(s.key) < 32) {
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
	if dict != nil {
		tpObj := dict.Get("Type")
		if s != nil && s.doc != nil && tpObj != nil {
			tpObj = s.doc.Resolve(tpObj)
		}
		if tp, _ := AsName(tpObj); tp == "EmbeddedFile" {
			method = s.efMethod
		}
	}
	resolvedDict := dict
	cloned := false
	if s.doc != nil && dict != nil {
		if fObj := dict.Get("Filter"); fObj != nil {
			if resolved := s.doc.resolveObjectTreeShallow(fObj); resolved != nil {
				resolvedDict = resolvedDict.Clone()
				cloned = true
				resolvedDict["Filter"] = resolved
			}
		}
		if dpObj := dict.Get("DecodeParms"); dpObj != nil {
			if resolved := s.doc.resolveObjectTreeShallow(dpObj); resolved != nil {
				if !cloned {
					resolvedDict = resolvedDict.Clone()
				}
				resolvedDict["DecodeParms"] = resolved
			}
		}
	}
	filters, parms := extractFilterPipeline(resolvedDict)
	for i, f := range filters {
		if f == "Crypt" {
			method = s.stmMethod
			if i < len(parms) && parms[i] != nil {
				if name, ok := parms[i].GetName("Name"); ok && name != "" {
					if name == "Identity" {
						return cryptNone
					}
					if m, ok := s.cfMethods[name]; ok {
						return m
					}
				}
			}
			break
		}
	}
	return method
}

func (s *securityHandler) decryptObject(obj Object, objNum, gen, depth int) (Object, error) {
	if s == nil || objNum == s.encryptObjNum || depth > 64 {
		return obj, nil
	}
	switch v := obj.(type) {
	case String:
		dec, err := s.decryptBytes(v.Bytes, objNum, gen, s.strMethod)
		if err != nil {
			return nil, err
		}
		return String{Bytes: dec, IsHex: v.IsHex}, nil
	case Array:
		out := make(Array, len(v))
		for i, item := range v {
			decItem, err := s.decryptObject(item, objNum, gen, depth+1)
			if err != nil {
				return nil, err
			}
			out[i] = decItem
		}
		return out, nil
	case Dict:
		isSig := s.isSignatureDict(v, depth == 0)
		out := make(Dict, len(v))
		for k, val := range v {
			if isSig && k == "Contents" {
				// Signature and DocTimeStamp /Contents strings are never encrypted (ISO 32000-1 §7.6.1).
				out[k] = val
				continue
			}
			decVal, err := s.decryptObject(val, objNum, gen, depth+1)
			if err != nil {
				return nil, err
			}
			out[k] = decVal
		}
		return out, nil
	case *Stream:
		if v == nil {
			return v, nil
		}
		decDictObj, err := s.decryptObject(v.Dict, objNum, gen, depth+1)
		if err != nil {
			return nil, err
		}
		decDict := decDictObj.(Dict)
		tp, _ := decDict.GetName("Type")
		// Never decrypt /Type /XRef streams, and honor /EncryptMetadata false for /Type /Metadata streams.
		skipRaw := tp == "XRef" || (tp == "Metadata" && !s.encryptMetadata)
		raw := v.Raw
		if !skipRaw {
			method := s.streamMethod(decDict)
			if method == cryptUnsupported {
				return nil, fmt.Errorf("%w: unsupported stream crypt filter", ErrEncryptedPDF)
			}
			dec, err := s.decryptBytes(v.Raw, objNum, gen, method)
			if err != nil {
				return nil, err
			}
			raw = dec
		}
		return &Stream{Dict: decDict, Raw: raw, Obj: v.Obj}, nil
	default:
		return obj, nil
	}
}

func (s *securityHandler) isSignatureDict(d Dict, allowResolve bool) bool {
	if d == nil {
		return false
	}
	if _, ok := d.Get("Contents").(String); !ok {
		return false
	}
	entry := func(key Name) Object {
		v := d.Get(key)
		if v == nil {
			return nil
		}
		if allowResolve && s != nil && s.doc != nil {
			v = s.doc.Resolve(v)
		}
		if _, isNull := v.(Null); isNull {
			return nil
		}
		return v
	}
	if entry("Subtype") != nil {
		return false
	}
	if tpObj := entry("Type"); tpObj != nil {
		tp, _ := AsName(tpObj)
		return tp == "Sig" || tp == "DocTimeStamp"
	}
	_, isArr := entry("ByteRange").(Array)
	return isArr
}
