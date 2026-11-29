package kosync

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func fullMD5Hex(data []byte) string {
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}

func TestPartialMD5_EmptyAndSmallBuffers(t *testing.T) {
	cases := []struct {
		name string
		size int
	}{
		{"empty", 0},
		{"under_1k", 513},
		{"exact_1k", 1024},
		{"exact_2k", 2048},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := make([]byte, tc.size)
			for i := range data {
				data[i] = byte(i*31 + 7)
			}
			got, err := PartialMD5(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("PartialMD5 error: %v", err)
			}
			want := fullMD5Hex(data)
			if got != want {
				t.Fatalf("got %s, want %s", got, want)
			}
		})
	}
}

func TestPartialMD5_SkipsUnsampledRegions(t *testing.T) {
	data := make([]byte, 5000)
	for i := range data {
		data[i] = byte(i % 251)
	}

	var sampled bytes.Buffer
	sampled.Write(data[0:1024])
	sampled.Write(data[1024:2048])
	sampled.Write(data[4096:5000])

	got, err := PartialMD5(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("PartialMD5 error: %v", err)
	}
	want := fullMD5Hex(sampled.Bytes())
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestPartialMD5_TwoMiBExactOffsetsAndInvariance(t *testing.T) {
	const size = 2 * 1024 * 1024
	data := make([]byte, size)
	for i := range data {
		data[i] = byte((i*17 + 3) % 256)
	}

	offsets := []int{0, 1024, 4096, 16384, 65536, 262144, 1048576}
	var sampled bytes.Buffer
	for _, off := range offsets {
		sampled.Write(data[off : off+1024])
	}
	want := fullMD5Hex(sampled.Bytes())

	got, err := PartialMD5(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("PartialMD5 error: %v", err)
	}
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}

	// Mutating unsampled bytes and appending trailing bytes (e.g., PDF annotations) must preserve hash.
	mutated := append([]byte(nil), data...)
	mutated[3000] ^= 0xff
	mutated[50000] ^= 0xff
	mutated = append(mutated, []byte("trailing annotation bytes")...)

	gotMutated, err := PartialMD5(bytes.NewReader(mutated))
	if err != nil {
		t.Fatalf("PartialMD5 mutated error: %v", err)
	}
	if gotMutated != got {
		t.Fatalf("mutated unsampled region changed hash: %s != %s", gotMutated, got)
	}
}

func TestPartialMD5File_RealEPUB(t *testing.T) {
	cases := []struct {
		relPath string
		want    string
	}{
		{"pg23025.epub", "6f73c11dad79735ad6862f2181a0a8eb"},
		{"anna-katharine-green_hand-and-ring.epub", "40ba05eac4a7cd5fc3871c3783881157"},
		{"test_comic.cbz", "137510ea0a31301441c2aa2c099b682a"},
	}

	for _, tc := range cases {
		t.Run(tc.relPath, func(t *testing.T) {
			samplePath := filepath.Join("..", "..", "sample_file", tc.relPath)
			if _, err := os.Stat(samplePath); os.IsNotExist(err) {
				t.Skipf("%s not present", samplePath)
			}
			got, err := PartialMD5File(samplePath)
			if err != nil {
				t.Fatalf("PartialMD5File error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("hash mismatch for %s: got %s, want %s (upstream util.partialMD5)", tc.relPath, got, tc.want)
			}
		})
	}
}

func TestKeyMD5(t *testing.T) {
	if got, want := KeyMD5("secret"), "5ebe2294ecd0e0f08eab7690d2a6ee69"; got != want {
		t.Fatalf("KeyMD5(secret) = %s, want %s", got, want)
	}
}
