package worddoc

import (
	"crypto/md5"
	"crypto/rc4"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"unicode/utf16"
)

const (
	docFibPlainBytes   = 68
	docMaxXORPassword  = 15
	docMaxRC4PassChars = 255
	docRC4BlockBytes   = 512

	rc4FlagCryptoAPI = 0x04
	rc4FlagExternal  = 0x10
	rc4FlagAES       = 0x20
)

var (
	// ErrWrongPassword reports a wrong password for an encrypted MS-DOC file.
	ErrWrongPassword = errors.New("wrong password for encrypted MS-DOC document")
)

var (
	docXORPadArray = [15]byte{
		0xBB, 0xFF, 0xFF, 0xBA, 0xFF, 0xFF, 0xB9, 0x80, 0x00, 0xBE, 0x0F, 0x00, 0xBF, 0x0F, 0x00,
	}
	docXORInitialCode = [15]uint16{
		0xE1F0, 0x1D0F, 0xCC9C, 0x84C0, 0x110C, 0x0E10, 0xF1CE, 0x313E, 0x1872, 0xE139, 0xD40F, 0x84F9, 0x280C, 0xA96A, 0x4EC3,
	}
	docXORMatrix = [105]uint16{
		0xAEFC, 0x4DD9, 0x9BB2, 0x2745, 0x4E8A, 0x9D14, 0x2A09, 0x7B61, 0xF6C2, 0xFDA5, 0xEB6B, 0xC6F7, 0x9DCF, 0x2BBF, 0x4563, 0x8AC6, 0x05AD, 0x0B5A,
		0x16B4, 0x2D68, 0x5AD0, 0x0375, 0x06EA, 0x0DD4, 0x1BA8, 0x3750, 0x6EA0, 0xDD40, 0xD849, 0xA0B3, 0x5147, 0xA28E, 0x553D, 0xAA7A, 0x44D5, 0x6F45,
		0xDE8A, 0xAD35, 0x4A4B, 0x9496, 0x390D, 0x721A, 0xEB23, 0xC667, 0x9CEF, 0x29FF, 0x53FE, 0xA7FC, 0x5FD9, 0x47D3, 0x8FA6, 0x0F6D, 0x1EDA, 0x3DB4,
		0x7B68, 0xF6D0, 0xB861, 0x60E3, 0xC1C6, 0x93AD, 0x377B, 0x6EF6, 0xDDEC, 0x45A0, 0x8B40, 0x06A1, 0x0D42, 0x1A84, 0x3508, 0x6A10, 0xAA51, 0x4483,
		0x8906, 0x022D, 0x045A, 0x08B4, 0x1168, 0x76B4, 0xED68, 0xCAF1, 0x85C3, 0x1BA7, 0x374E, 0x6E9C, 0x3730, 0x6E60, 0xDCC0, 0xA9A1, 0x4363, 0x86C6,
		0x1DAD, 0x3331, 0x6662, 0xCCC4, 0x89A9, 0x0373, 0x06E6, 0x0DCC, 0x1021, 0x2042, 0x4084, 0x8108, 0x1231, 0x2462, 0x48C4,
	}
)

type docCipher struct {
	isXOR     bool
	xorArray  [16]byte
	base      []byte
	cryptoAPI bool
	keyLen    int
	tableSkip int
}

func (c *docCipher) close() {
	for i := range c.xorArray {
		c.xorArray[i] = 0
	}
	for i := range c.base {
		c.base[i] = 0
	}
}

func xorKey(pw []byte) uint16 {
	if len(pw) == 0 || len(pw) > len(docXORInitialCode) {
		return 0
	}
	key := docXORInitialCode[len(pw)-1]
	current := 0x68
	for i := len(pw) - 1; i >= 0; i-- {
		ch := pw[i]
		for bit := 0; bit < 7; bit++ {
			if ch&0x40 != 0 && current >= 0 && current < len(docXORMatrix) {
				key ^= docXORMatrix[current]
			}
			ch <<= 1
			current--
		}
	}
	return key
}

func xorVerifierMethod1(pw []byte) uint16 {
	var v uint16
	// [MS-OFFCRYPTO] CreatePasswordVerifier_Method1 iterates len(pw), pw[len-1]..pw[0]
	seq := make([]byte, 0, len(pw)+1)
	seq = append(seq, byte(len(pw)))
	for i := len(pw) - 1; i >= 0; i-- {
		seq = append(seq, pw[i])
	}
	// Matches crypt.rs: pw.iter().rev().chain(once(len)): wait! Notice crypt.rs order!
	// Wait: let's match crypt.rs verbatim:
	// `for &b in pw.iter().rev().chain(std::iter::once(&(pw.len() as u8)))`
	v = 0
	for i := len(pw) - 1; i >= 0; i-- {
		i1 := uint16(0)
		if v&0x4000 != 0 {
			i1 = 1
		}
		i2 := (v << 1) & 0x7FFF
		v = (i1 | i2) ^ uint16(pw[i])
	}
	i1 := uint16(0)
	if v&0x4000 != 0 {
		i1 = 1
	}
	i2 := (v << 1) & 0x7FFF
	v = (i1 | i2) ^ uint16(len(pw))
	_ = seq
	return v ^ 0xCE4B
}

func docXORVerifier(pw []byte) uint32 {
	return (uint32(xorKey(pw)) << 16) | uint32(xorVerifierMethod1(pw))
}

func docXORArray(pw []byte) [16]byte {
	key := uint16(docXORVerifier(pw) >> 16)
	high, low := byte(key>>8), byte(key)
	var arr [16]byte
	for i := 0; i < 16; i++ {
		if i < len(pw) {
			arr[i] = pw[i]
		} else {
			idx := i - len(pw)
			if idx < len(docXORPadArray) {
				arr[i] = docXORPadArray[idx]
			}
		}
	}
	for i := 0; i < 16; i += 2 {
		arr[i] = bits.RotateLeft8(arr[i]^low, -1)
		arr[i+1] = bits.RotateLeft8(arr[i+1]^high, -1)
	}
	return arr
}

func docXORCandidates(password string) [][]byte {
	var out [][]byte
	// Latin-1 form if every rune <= 0xFF, capped at 15 chars.
	latin := make([]byte, 0, docMaxXORPassword)
	latinOK := true
	count := 0
	for _, r := range password {
		if count >= docMaxXORPassword {
			break
		}
		if r > 0xFF {
			latinOK = false
			break
		}
		latin = append(latin, byte(r))
		count++
	}
	if latinOK && len(latin) > 0 {
		out = append(out, latin)
	}
	// UTF-16 low/high folded form, capped at 15 code units.
	u16 := utf16.Encode([]rune(password))
	if len(u16) > docMaxXORPassword {
		u16 = u16[:docMaxXORPassword]
	}
	if len(u16) > 0 {
		folded := make([]byte, len(u16))
		for i, u := range u16 {
			if u&0xFF == 0 {
				folded[i] = byte(u >> 8)
			} else {
				folded[i] = byte(u)
			}
		}
		dup := false
		for _, existing := range out {
			if len(existing) == len(folded) {
				same := true
				for i := range existing {
					if existing[i] != folded[i] {
						same = false
						break
					}
				}
				if same {
					dup = true
					break
				}
			}
		}
		if !dup {
			out = append(out, folded)
		}
	}
	return out
}

func passwordUTF16LE(password string) []byte {
	u16 := utf16.Encode([]rune(password))
	if len(u16) > docMaxRC4PassChars {
		u16 = u16[:docMaxRC4PassChars]
	}
	out := make([]byte, len(u16)*2)
	for i, u := range u16 {
		binary.LittleEndian.PutUint16(out[i*2:i*2+2], u)
	}
	return out
}

func openDocCipher(flags uint16, lKey uint32, table []byte, password string) (*docCipher, error) {
	if flags&fibFlagObfuscated != 0 {
		for _, pw := range docXORCandidates(password) {
			if docXORVerifier(pw) == lKey {
				return &docCipher{
					isXOR:    true,
					xorArray: docXORArray(pw),
				}, nil
			}
		}
		return nil, ErrWrongPassword
	}
	if len(table) < 4 {
		return nil, fmt.Errorf("encryption header is truncated")
	}
	major := binary.LittleEndian.Uint16(table[0:2])
	minor := binary.LittleEndian.Uint16(table[2:4])
	switch {
	case major == 1 && minor == 1:
		return openDocRC4Standard(table, password)
	case major >= 2 && major <= 4 && minor == 2:
		return openDocRC4CryptoAPI(table, password)
	default:
		return nil, fmt.Errorf("unsupported MS-DOC encryption version %d.%d", major, minor)
	}
}

func openDocRC4Standard(info []byte, password string) (*docCipher, error) {
	if len(info) < 52 {
		return nil, fmt.Errorf("RC4 encryption header is truncated")
	}
	salt := info[4:20]
	encVerifier := info[20:36]
	encHash := info[36:52]

	pwBytes := passwordUTF16LE(password)
	h0 := md5.Sum(pwBytes)
	for i := range pwBytes {
		pwBytes[i] = 0
	}

	buf := make([]byte, 0, 16*(5+16))
	for i := 0; i < 16; i++ {
		buf = append(buf, h0[:5]...)
		buf = append(buf, salt...)
	}
	for i := range h0 {
		h0[i] = 0
	}
	h1 := md5.Sum(buf)
	for i := range buf {
		buf[i] = 0
	}

	key := &docCipher{
		base:      append([]byte(nil), h1[:5]...),
		cryptoAPI: false,
		keyLen:    16,
		tableSkip: 52,
	}
	for i := range h1 {
		h1[i] = 0
	}

	check := make([]byte, 32)
	copy(check[:16], encVerifier)
	copy(check[16:], encHash)
	if err := key.applyRC4Block(0, check); err != nil {
		key.close()
		return nil, err
	}
	sum := md5.Sum(check[:16])
	ok := subtle.ConstantTimeCompare(sum[:], check[16:]) == 1
	for i := range check {
		check[i] = 0
	}
	if !ok {
		key.close()
		return nil, ErrWrongPassword
	}
	return key, nil
}

func openDocRC4CryptoAPI(info []byte, password string) (*docCipher, error) {
	if len(info) < 12 {
		return nil, fmt.Errorf("CryptoAPI encryption header is truncated")
	}
	hflags := binary.LittleEndian.Uint32(info[4:8])
	if hflags&rc4FlagExternal != 0 {
		return nil, fmt.Errorf("external MS-DOC encryption is not supported")
	}
	if hflags&rc4FlagAES != 0 {
		return nil, fmt.Errorf("AES claims on binary Word 97-2003 document are not supported")
	}
	if hflags&rc4FlagCryptoAPI == 0 {
		return nil, fmt.Errorf("unsupported CryptoAPI header flags 0x%X", hflags)
	}
	hsize := int(binary.LittleEndian.Uint32(info[8:12]))
	if hsize < 32 || 12+hsize > len(info) {
		return nil, fmt.Errorf("bad CryptoAPI encryption header size %d", hsize)
	}
	if len(info) < 32 {
		return nil, fmt.Errorf("CryptoAPI encryption header is truncated")
	}
	algID := binary.LittleEndian.Uint32(info[20:24])
	algHash := binary.LittleEndian.Uint32(info[24:28])
	if algID != 0 && algID != 0x6801 {
		return nil, fmt.Errorf("unsupported MS-DOC cipher 0x%X", algID)
	}
	if algHash != 0 && algHash != 0x8004 {
		return nil, fmt.Errorf("unsupported MS-DOC hash 0x%X", algHash)
	}
	bitsLen := binary.LittleEndian.Uint32(info[28:32])
	if bitsLen == 0 {
		bitsLen = 40
	}
	if bitsLen < 40 || bitsLen > 128 || bitsLen%8 != 0 {
		return nil, fmt.Errorf("unsupported %d-bit RC4 key", bitsLen)
	}
	keyLen := int(bitsLen / 8)

	v := 12 + hsize
	if v+60 > len(info) {
		return nil, fmt.Errorf("CryptoAPI encryption verifier is truncated")
	}
	if binary.LittleEndian.Uint32(info[v:v+4]) != 16 {
		return nil, fmt.Errorf("bad CryptoAPI encryption salt size")
	}
	salt := info[v+4 : v+20]
	encVerifier := info[v+20 : v+36]
	if binary.LittleEndian.Uint32(info[v+36:v+40]) != 20 {
		return nil, fmt.Errorf("unsupported CryptoAPI verifier hash size")
	}
	encHash := info[v+40 : v+60]

	pwBytes := passwordUTF16LE(password)
	h := sha1.New()
	h.Write(salt)
	h.Write(pwBytes)
	for i := range pwBytes {
		pwBytes[i] = 0
	}
	base := h.Sum(nil)

	key := &docCipher{
		base:      base,
		cryptoAPI: true,
		keyLen:    keyLen,
		tableSkip: v + 60,
	}

	check := make([]byte, 36)
	copy(check[:16], encVerifier)
	copy(check[16:], encHash)
	if err := key.applyRC4Block(0, check); err != nil {
		key.close()
		return nil, err
	}
	verSum := sha1.Sum(check[:16])
	ok := subtle.ConstantTimeCompare(verSum[:], check[16:]) == 1
	for i := range check {
		check[i] = 0
	}
	if !ok {
		key.close()
		return nil, ErrWrongPassword
	}
	return key, nil
}

func (c *docCipher) blockKey(block uint32) []byte {
	var blkBytes [4]byte
	binary.LittleEndian.PutUint32(blkBytes[:], block)
	if !c.cryptoAPI {
		h := md5.New()
		h.Write(c.base)
		h.Write(blkBytes[:])
		return h.Sum(nil)
	}
	h := sha1.New()
	h.Write(c.base)
	h.Write(blkBytes[:])
	digest := h.Sum(nil)
	kl := c.keyLen
	if kl > len(digest) {
		kl = len(digest)
	}
	k := digest[:kl]
	if kl == 5 {
		// 40-bit CryptoAPI RC4 key is zero-padded to 128 bits (16 bytes).
		padded := make([]byte, 16)
		copy(padded, k)
		return padded
	}
	return append([]byte(nil), k...)
}

func (c *docCipher) applyRC4Block(block uint32, buf []byte) error {
	bk := c.blockKey(block)
	defer func() {
		for i := range bk {
			bk[i] = 0
		}
	}()
	cipher, err := rc4.NewCipher(bk)
	if err != nil {
		return err
	}
	cipher.XORKeyStream(buf, buf)
	return nil
}

func (c *docCipher) decrypt(data []byte, skip int) []byte {
	if len(data) == 0 {
		return nil
	}
	out := append([]byte(nil), data...)
	if c.isXOR {
		for i := skip; i < len(out); i++ {
			a := c.xorArray[i%16]
			if out[i] != 0 && out[i] != a {
				out[i] ^= a
			}
		}
		return out
	}
	for n := 0; n*docRC4BlockBytes < len(out); n++ {
		start := n * docRC4BlockBytes
		end := start + docRC4BlockBytes
		if end > len(out) {
			end = len(out)
		}
		chunk := out[start:end]
		plain := 0
		if skip > start {
			plain = skip - start
			if plain > len(chunk) {
				plain = len(chunk)
			}
		}
		var head []byte
		if plain > 0 {
			head = append([]byte(nil), chunk[:plain]...)
		}
		_ = c.applyRC4Block(uint32(n), chunk)
		if plain > 0 {
			copy(chunk[:plain], head)
			for i := range head {
				head[i] = 0
			}
		}
	}
	return out
}

func decryptDocStreams(streams *docOLEStreams, fib *docFib, password string) (*docOLEStreams, error) {
	table := streams.table0
	isTable1 := fib.tableName == "1Table"
	if isTable1 {
		if len(streams.table1) > 0 {
			table = streams.table1
		}
	} else if len(table) == 0 && len(streams.table1) > 0 {
		table = streams.table1
		isTable1 = true
	}

	cipher, err := openDocCipher(fib.flags, fib.lKey, table, password)
	if err != nil {
		return nil, err
	}
	defer cipher.close()

	tableSkip := 0
	if !cipher.isXOR {
		tableSkip = cipher.tableSkip
	}

	dec := &docOLEStreams{
		word:        cipher.decrypt(streams.word, docFibPlainBytes),
		data:        cipher.decrypt(streams.data, 0),
		summaryInfo: streams.summaryInfo,
	}
	if isTable1 {
		dec.table1 = cipher.decrypt(table, tableSkip)
		if len(streams.table0) > 0 {
			dec.table0 = cipher.decrypt(streams.table0, 0)
		}
	} else {
		dec.table0 = cipher.decrypt(table, tableSkip)
		if len(streams.table1) > 0 {
			dec.table1 = cipher.decrypt(streams.table1, 0)
		}
	}
	return dec, nil
}
