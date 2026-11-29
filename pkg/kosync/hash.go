package kosync

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"io"
	"os"
)

const partialChunkSize = 1024

// PartialMD5 computes KOReader's Document:fastDigest / util.partialMD5 hash
// by reading 1024-byte chunks at offsets 0 and 1024 << (2*i) for i = 0..10.
func PartialMD5(r io.ReaderAt) (string, error) {
	if r == nil {
		return "", errors.New("reader is nil")
	}

	h := md5.New()
	buf := make([]byte, partialChunkSize)

	for i := -1; i <= 10; i++ {
		var offset int64
		if i >= 0 {
			offset = int64(partialChunkSize) << (2 * i)
		}

		n, err := readAtLeastOrEOF(r, buf, offset)
		if n > 0 {
			_, _ = h.Write(buf[:n])
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return "", err
		}
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

func readAtLeastOrEOF(r io.ReaderAt, buf []byte, offset int64) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := r.ReadAt(buf[total:], offset+int64(total))
		total += n
		if err != nil {
			return total, err
		}
		if n == 0 {
			return total, io.EOF
		}
	}
	return total, nil
}

// PartialMD5File computes KOReader's partialMD5 checksum for a file on disk.
func PartialMD5File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return PartialMD5(f)
}

// KeyMD5 computes the lowercase hex MD5 digest KOReader sends in x-auth-key.
func KeyMD5(password string) string {
	sum := md5.Sum([]byte(password))
	return hex.EncodeToString(sum[:])
}
