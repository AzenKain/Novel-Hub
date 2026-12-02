package worddoc

import (
	"fmt"
	"strings"
	"testing"
)

func buildBenchRTF(paraCount int) []byte {
	var sb strings.Builder
	sb.WriteString(`{\rtf1\ansi\deff0{\fonttbl{\f0 Arial;}{\f1 Georgia;}}{\colortbl;\red17\green24\blue39;\red37\green99\blue235;}`)
	for i := 0; i < paraCount; i++ {
		fmt.Fprintf(&sb, `\pard\sa120\fs24 \b Heading %d \b0 \cf2 Normal body text paragraph number %d with italic \i emphasis \i0 and standard prose.\par`, i, i)
	}
	sb.WriteByte('}')
	return []byte(sb.String())
}

func BenchmarkParseRTFAndRenderHTML(b *testing.B) {
	raw := buildBenchRTF(200)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := ParseRTFBytes(raw)
		if err != nil {
			b.Fatalf("ParseRTFBytes: %v", err)
		}
		htmlOut := doc.RenderHTML(RenderOptions{IncludeFootnotes: true})
		if len(htmlOut) == 0 {
			b.Fatal("empty HTML")
		}
	}
}
