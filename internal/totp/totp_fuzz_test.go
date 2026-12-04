package totp

import (
	"bytes"
	"encoding/base32"
	"strings"
	"testing"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// decodeFuzzSeed 是 Decode 的期望结果，same 非空时期望与 Decode(same) 相同，否则期望 want。
type decodeFuzzSeed struct {
	want []byte
	same string
}

// decodeFuzzSeeds 是 FuzzDecode 的种子及期望结果，取自 TestDecodeTolerance。
var decodeFuzzSeeds = map[string]decodeFuzzSeed{
	"":             {want: []byte{}},
	"A":            {want: []byte{}},
	"J":            {want: []byte{0x48}},
	"JB":           {want: []byte{0x48, 0x40}},
	"JBSWY3DP":     {want: []byte("Hello")},
	"jbswy3dp":     {want: []byte("Hello")},
	"JB=SW==Y3DP=": {want: []byte("Hello")},
	"JBSWY3DP\n":   {want: []byte("Hello")},
	"8":            {want: []byte{}},
	"7":            {want: []byte{0xf8}},
	"0":            {same: "O"},
	"1":            {same: "I"},
	"JBSW Y3DP":    {want: []byte("Hello")},
	"JBSW-Y3DP":    {want: []byte("Hello")},
	"JBSW_Y3DP":    {same: "JBSWAY3DP"},
	"JBSW!Y3DP":    {same: "JBSWAY3DP"},
	"JBSW9Y3DP":    {same: "JBSWAY3DP"},
	"JBSWéY3DP":    {same: "JBSWAY3DP"},
	"JBSW🔑Y3DP":    {same: "JBSWAAY3DP"},
}

// symbolCount 返回 Decode 为 secret 写入的 5 位符号数：空白、连字符与 = 不计，其余 ASCII 字符每个一个，非 ASCII 字符按 UTF-16 码元数计。
func symbolCount(secret string) int {
	n := 0
	for _, r := range secret {
		switch {
		case r == '-' || unicode.IsSpace(r):
		case r >= utf8.RuneSelf:
			n += max(utf16.RuneLen(r), 1)
		case r != '=':
			n++
		}
	}
	return n
}

// asciiUpper 只把 ASCII 小写字母转为大写。
func asciiUpper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - ('a' - 'A')
		}
	}
	return string(b)
}

func FuzzDecode(f *testing.F) {
	for secret := range decodeFuzzSeeds {
		f.Add(secret)
	}
	f.Fuzz(func(t *testing.T, secret string) {
		got := Decode(secret)
		if seed, ok := decodeFuzzSeeds[secret]; ok {
			want := seed.want
			if seed.same != "" {
				want = Decode(seed.same)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("Decode(%q) = %x, want %x", secret, got, want)
			}
		}
		n := symbolCount(secret)
		if full := n * 5 / 8; len(got) != full && (len(got) != full+1 || n*5%8 == 0) {
			t.Fatalf("Decode(%q) has %d bytes for %d symbols", secret, len(got), n)
		}
		if upper := Decode(asciiUpper(secret)); !bytes.Equal(upper, got) {
			t.Fatalf("Decode(%q) = %x, but the upper-case input gives %x", secret, got, upper)
		}
		if utf8.ValidString(secret) {
			if stripped := Decode(strings.ReplaceAll(secret, "=", "")); !bytes.Equal(stripped, got) {
				t.Fatalf("Decode(%q) = %x, but without padding gives %x", secret, got, stripped)
			}
		}
		raw := []byte(secret)
		for _, enc := range []string{
			base32.StdEncoding.EncodeToString(raw),
			base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw),
			strings.ToLower(base32.StdEncoding.EncodeToString(raw)),
		} {
			if back := Decode(enc); !bytes.Equal(back, raw) {
				t.Fatalf("Decode(%q) = %x, want the encoded bytes %x", enc, back, raw)
			}
		}
	})
}
