package cache

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/cespare/xxhash/v2"

	"novelhub/pkg/jsonx"
)

func BuildKey(parts ...any) string {
	var sb strings.Builder
	if len(parts) > 0 {
		sb.Grow(len(parts) * 16)
	}
	for i, p := range parts {
		if i > 0 {
			sb.WriteByte(':')
		}
		appendPart(&sb, p)
	}
	return sb.String()
}

func appendPart(sb *strings.Builder, p any) {
	if p == nil {
		sb.WriteString("nil")
		return
	}

	switch v := p.(type) {
	case string:
		sb.WriteString(v)
	case int64:
		var buf [20]byte
		sb.Write(strconv.AppendInt(buf[:0], v, 10))
	case int:
		var buf [20]byte
		sb.Write(strconv.AppendInt(buf[:0], int64(v), 10))
	case uint64:
		var buf [20]byte
		sb.Write(strconv.AppendUint(buf[:0], v, 10))
	case bool:
		if v {
			sb.WriteString("true")
		} else {
			sb.WriteString("false")
		}
	case time.Time:
		var buf [40]byte
		sb.Write(v.AppendFormat(buf[:0], time.RFC3339Nano))
	case *time.Time:
		if v == nil {
			sb.WriteString("nil")
			return
		}
		var buf [40]byte
		sb.Write(v.AppendFormat(buf[:0], time.RFC3339Nano))
	case *string:
		if v == nil {
			sb.WriteString("nil")
			return
		}
		sb.WriteString(*v)
	case fmt.Stringer:
		sb.WriteString(v.String())
	default:
		fmt.Fprint(sb, p)
	}
}

func QueryKey(prefix string, params any) string {
	data, _ := jsonx.Marshal(params)
	var buf [16]byte
	hexSum := strconv.AppendUint(buf[:0], xxhash.Sum64(data), 16)
	var sb strings.Builder
	sb.Grow(len(prefix) + 1 + len(hexSum))
	sb.WriteString(prefix)
	sb.WriteByte(':')
	sb.Write(hexSum)
	return sb.String()
}

func QueryKeyParts(params any, prefixParts ...any) string {
	prefix := BuildKey(prefixParts...)
	return QueryKey(prefix, params)
}
