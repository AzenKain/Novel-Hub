package ebookconv

import (
	"os"
	"path/filepath"
	"testing"

	"novelhub/pkg/ebookparse"
	"novelhub/pkg/ebookparse/epub"
	"novelhub/pkg/ebookparse/plain"
)

func BenchmarkConvertTXTToPDFAndEPUB(b *testing.B) {
	reg := ebookparse.NewRegistry()
	reg.Register(epub.NewParser(), "epub")
	reg.Register(plain.NewParser(), "txt")

	txtPath := filepath.Join(b.TempDir(), "bench.txt")
	content := "Benchmark Book\n\nChapter One\n\nFirst paragraph for NovelHub conversion benchmark.\n\nChapter Two\n\nSecond paragraph for benchmark.\n"
	if err := os.WriteFile(txtPath, []byte(content), 0o644); err != nil {
		b.Fatalf("write txt: %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Convert(reg, "txt", txtPath, "epub"); err != nil {
			b.Fatalf("Convert epub: %v", err)
		}
		if _, err := Convert(reg, "txt", txtPath, "pdf"); err != nil {
			b.Fatalf("Convert pdf: %v", err)
		}
	}
}
