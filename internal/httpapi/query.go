package httpapi

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// maxQueryPairs 是解析查询串时最多处理的键值对数量，与 node:querystring 的默认值相同。
const maxQueryPairs = 1000

// maxSearchUnits 是搜索词保留的 UTF-16 码元数。
const maxSearchUnits = 200

// queryValues 是按 node:querystring 规则解码的查询参数，每个键只保留首次出现的值。
type queryValues map[string]string

// parseQuery 按 node:querystring 的规则解析原始查询串。
func parseQuery(raw string) queryValues {
	q := queryValues{}
	if raw == "" {
		return q
	}
	for i, pair := range strings.Split(raw, "&") {
		if i >= maxQueryPairs {
			break
		}
		key, value, _ := strings.Cut(pair, "=")
		key = unescapeQuery(key)
		if _, seen := q[key]; !seen {
			q[key] = unescapeQuery(value)
		}
	}
	return q
}

// get 返回参数值及其是否出现。
func (q queryValues) get(name string) (string, bool) {
	v, ok := q[name]
	return v, ok
}

// unescapeQuery 把 + 解码为空格并解码合法的百分号转义，非法转义原样保留，非法 UTF-8 替换为 U+FFFD。
func unescapeQuery(s string) string {
	if !strings.ContainsAny(s, "%+") {
		return s
	}
	buf := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '+':
			buf = append(buf, ' ')
		case c == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]):
			buf = append(buf, unhex(s[i+1])<<4|unhex(s[i+2]))
			i += 2
		default:
			buf = append(buf, c)
		}
	}
	return toValidUTF8(buf)
}

// toValidUTF8 按 WHATWG UTF-8 解码器的规则把字节转换为字符串，每个非法的最大子段替换为一个 U+FFFD。
func toValidUTF8(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	var sb strings.Builder
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		if r != utf8.RuneError || size > 1 {
			sb.WriteRune(r)
			b = b[size:]
			continue
		}
		sb.WriteRune(utf8.RuneError)
		b = b[maximalSubpart(b):]
	}
	return sb.String()
}

// maximalSubpart 返回以 b[0] 开头的非法 UTF-8 序列中应整体替换为一个 U+FFFD 的字节数。
func maximalSubpart(b []byte) int {
	need, lo, hi := 0, byte(0x80), byte(0xBF)
	switch c := b[0]; {
	case c >= 0xC2 && c <= 0xDF:
		need = 1
	case c == 0xE0:
		need, lo = 2, 0xA0
	case c == 0xED:
		need, hi = 2, 0x9F
	case c >= 0xE1 && c <= 0xEF:
		need = 2
	case c == 0xF0:
		need, lo = 3, 0x90
	case c == 0xF4:
		need, hi = 3, 0x8F
	case c >= 0xF1 && c <= 0xF3:
		need = 3
	default:
		return 1
	}
	n := 1
	for n <= need && n < len(b) && b[n] >= lo && b[n] <= hi {
		lo, hi = 0x80, 0xBF
		n++
	}
	return n
}

// isHex 判断字节是否为十六进制数字。
func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

// unhex 返回十六进制数字字节的值。
func unhex(c byte) byte {
	switch {
	case c <= '9':
		return c - '0'
	case c >= 'a':
		return c - 'a' + 10
	default:
		return c - 'A' + 10
	}
}

// maxLimit 是 limit 允许的最大值。
const maxLimit = 100

// pagination 读取 page 与 limit，返回每页条数与偏移量，出现但不是正整数或 limit 超过 maxLimit 时返回 400。
func pagination(q queryValues, defaultLimit int) (limit, offset int, err error) {
	page := 1
	limit = defaultLimit
	var problems []string
	if raw, ok := q.get("page"); ok {
		if page, ok = positiveInt(raw); !ok {
			problems = append(problems, "page must be a positive integer")
		}
	}
	if raw, ok := q.get("limit"); ok {
		if limit, ok = positiveInt(raw); !ok {
			problems = append(problems, "limit must be a positive integer")
		} else if limit > maxLimit {
			problems = append(problems, "limit must not be greater than 100")
		}
	}
	if problems != nil {
		return 0, 0, badRequest(problems...)
	}
	if page-1 > math.MaxInt/limit {
		return limit, math.MaxInt, nil
	}
	return limit, (page - 1) * limit, nil
}

// positiveInt 解析只含十进制数字且大于 0 的值，超出 int 范围时钳制为 math.MaxInt。
func positiveInt(raw string) (int, bool) {
	if raw == "" {
		return 0, false
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, false
		}
	}
	digits := strings.TrimLeft(raw, "0")
	if digits == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || n > math.MaxInt {
		return math.MaxInt, true
	}
	return int(n), true
}

// searchTerm 按 JavaScript 的 trim().slice(0, 200) 规整搜索词。
func searchTerm(q queryValues) string {
	raw, _ := q.get("search")
	return truncateUTF16(strings.TrimFunc(raw, isJSSpace), maxSearchUnits)
}

// isJSSpace 判断字符是否属于 JavaScript String.prototype.trim 去除的空白与行终止符。
func isJSSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// truncateUTF16 截取前 n 个 UTF-16 码元，截断代理对时保留的半个代理按 U+FFFD 写出。
func truncateUTF16(s string, n int) string {
	units := 0
	for i, r := range s {
		size := utf16.RuneLen(r)
		if size < 1 {
			size = 1
		}
		if units+size > n {
			if units < n {
				return s[:i] + string(utf8.RuneError)
			}
			return s[:i]
		}
		units += size
	}
	return s
}
