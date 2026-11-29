package grammar

import (
	"strconv"
	"strings"
	"unicode/utf16"
)

func ExtractPartialJSONStringField(raw, field string) string {
	key := `"` + field + `"`
	idx := strings.Index(raw, key)
	if idx < 0 {
		return ""
	}
	rest := raw[idx+len(key):]
	colon := strings.IndexByte(rest, ':')
	if colon < 0 {
		return ""
	}
	rest = strings.TrimLeft(rest[colon+1:], " \t\r\n")
	if len(rest) == 0 || rest[0] != '"' {
		return ""
	}
	rest = rest[1:]

	var sb strings.Builder
	for i := 0; i < len(rest); i++ {
		ch := rest[i]
		if ch == '"' {
			break
		}
		if ch != '\\' {
			sb.WriteByte(ch)
			continue
		}
		if i+1 >= len(rest) {
			break
		}
		i++
		switch rest[i] {
		case '"', '\\', '/':
			sb.WriteByte(rest[i])
		case 'b':
			sb.WriteByte('\b')
		case 'f':
			sb.WriteByte('\f')
		case 'n':
			sb.WriteByte('\n')
		case 'r':
			sb.WriteByte('\r')
		case 't':
			sb.WriteByte('\t')
		case 'u':
			if i+4 >= len(rest) {
				return strings.TrimSpace(sb.String())
			}
			v, err := strconv.ParseUint(rest[i+1:i+5], 16, 32)
			if err != nil {
				return strings.TrimSpace(sb.String())
			}
			r := rune(v)
			i += 4
			if utf16.IsSurrogate(r) && i+6 < len(rest) && rest[i+1] == '\\' && rest[i+2] == 'u' {
				if v2, err2 := strconv.ParseUint(rest[i+3:i+7], 16, 32); err2 == nil {
					r = utf16.DecodeRune(r, rune(v2))
					i += 6
				}
			}
			sb.WriteRune(r)
		default:
			sb.WriteByte(rest[i])
		}
	}
	return strings.TrimSpace(sb.String())
}

func ExtractPartialPreview(raw string) (backbone, translation string) {
	backbone = ExtractPartialJSONStringField(raw, "backbone_summary")
	translation = ExtractPartialJSONStringField(raw, "translation")
	return backbone, translation
}
