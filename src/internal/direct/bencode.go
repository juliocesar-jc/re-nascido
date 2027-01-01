package direct

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
)

// The encoding the DHT speaks: numbers (int64), text (string), lists ([]any) and dictionaries (map[string]any).

func bencode(b []byte, v any) []byte {
	switch v := v.(type) {
	case int64:
		return fmt.Appendf(b, "i%de", v)
	case string:
		return append(append(strconv.AppendInt(b, int64(len(v)), 10), ':'), v...)
	case []any:
		b = append(b, 'l')
		for _, x := range v {
			b = bencode(b, x)
		}
		return append(b, 'e')
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		b = append(b, 'd')
		for _, k := range keys {
			b = bencode(bencode(b, k), v[k])
		}
		return append(b, 'e')
	}
	panic(fmt.Sprintf("bencode: %T", v))
}

var errBencode = errors.New("not bencode")

func bdecode(b []byte) (map[string]any, error) {
	v, _, err := bvalue(b, 0)
	if m, ok := v.(map[string]any); ok && err == nil {
		return m, nil // what comes after it is not looked at: some programs send more
	}
	return nil, errBencode
}

func bvalue(b []byte, depth int) (any, []byte, error) {
	if len(b) == 0 || depth > 10 {
		return nil, nil, errBencode
	}
	switch c := b[0]; {
	case c == 'i':
		end := slices.Index(b, 'e')
		if end < 0 {
			return nil, nil, errBencode
		}
		n, err := strconv.ParseInt(string(b[1:end]), 10, 64)
		return n, b[end+1:], err
	case c >= '0' && c <= '9':
		colon := slices.Index(b[:min(len(b), 8)], ':')
		if colon < 0 {
			return nil, nil, errBencode
		}
		n, err := strconv.Atoi(string(b[:colon]))
		if err != nil || n < 0 || n > len(b)-colon-1 {
			return nil, nil, errBencode
		}
		return string(b[colon+1 : colon+1+n]), b[colon+1+n:], nil
	case c == 'l':
		l := []any{}
		for b = b[1:]; ; {
			if len(b) > 0 && b[0] == 'e' {
				return l, b[1:], nil
			}
			v, rest, err := bvalue(b, depth+1)
			if err != nil {
				return nil, nil, err
			}
			l, b = append(l, v), rest
		}
	case c == 'd':
		m := map[string]any{}
		for b = b[1:]; ; {
			if len(b) > 0 && b[0] == 'e' {
				return m, b[1:], nil
			}
			k, rest, err := bvalue(b, depth+1)
			key, ok := k.(string)
			if err != nil || !ok {
				return nil, nil, errBencode
			}
			v, rest, err := bvalue(rest, depth+1)
			if err != nil {
				return nil, nil, err
			}
			m[key], b = v, rest
		}
	}
	return nil, nil, errBencode
}
