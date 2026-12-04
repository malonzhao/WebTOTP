package totp

import (
	"bytes"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

// goldenTOTP 是 golden.json 中的一条 TOTP 对照记录。
type goldenTOTP struct {
	Label  string  `json:"label"`
	Secret string  `json:"secret"`
	TimeMs int64   `json:"timeMs"`
	Code   *string `json:"code"`
	Error  *string `json:"error"`
}

// golden 是测试所需的 golden.json 子集。
type golden struct {
	TOTP           []goldenTOTP `json:"totp"`
	LegacyBindings []struct {
		ID     string `json:"id"`
		Secret string `json:"secret"`
		Codes  []struct {
			TimeMs int64  `json:"timeMs"`
			Code   string `json:"code"`
		} `json:"codes"`
	} `json:"legacyBindings"`
}

// loadGolden 读取共享的对照数据文件。
func loadGolden(t *testing.T) golden {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/golden.json")
	if err != nil {
		t.Fatalf("read golden.json: %v", err)
	}
	var g golden
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatalf("parse golden.json: %v", err)
	}
	return g
}

func TestGoldenTOTP(t *testing.T) {
	g := loadGolden(t)
	if len(g.TOTP) != 344 {
		t.Fatalf("golden.json has %d TOTP vectors, want 344", len(g.TOTP))
	}
	for i, v := range g.TOTP {
		name := fmt.Sprintf("%03d/%s/%d", i, v.Label, v.TimeMs)
		t.Run(name, func(t *testing.T) {
			if v.Code == nil {
				t.Fatalf("vector %q has no code (error %v)", v.Secret, v.Error)
			}
			got := Code(v.Secret, time.UnixMilli(v.TimeMs))
			if got != *v.Code {
				t.Errorf("Code(%q, %d) = %s, want %s", v.Secret, v.TimeMs, got, *v.Code)
			}
		})
	}
}

func TestLegacyBindingCodes(t *testing.T) {
	g := loadGolden(t)
	for _, b := range g.LegacyBindings {
		for _, c := range b.Codes {
			if got := Code(b.Secret, time.UnixMilli(c.TimeMs)); got != c.Code {
				t.Errorf("binding %s: Code(%q, %d) = %s, want %s", b.ID, b.Secret, c.TimeMs, got, c.Code)
			}
		}
	}
}

func TestSpecScenarios(t *testing.T) {
	at := time.Unix(1700000000, 0)
	cases := []struct {
		secret string
		want   string
	}{
		{"JBSWY3DPEHPK3PXP", "324550"},
		{"jbswy3dpehpk3pxp", "324550"},
		{"JBSWY3DPEHPK3PXPJBSWY3DPEH", "619733"},
		{"JBSWY3DPEHPK3PXPJBSWY3DPEH======", "619733"},
		{"JBSWY3DPEHPK3PX1", "582125"},
		{"JBSWY3DPEHPK3PXI", "582125"},
		{"JBSW Y3DP EHPK 3PXP", "324550"},
		{"JBSW-Y3DP-EHPK-3PXP", "324550"},
	}
	for _, c := range cases {
		if got := Code(c.secret, at); got != c.want {
			t.Errorf("Code(%q) = %s, want %s", c.secret, got, c.want)
		}
	}
}

func TestRFC6238SHA1Vectors(t *testing.T) {
	secret := base32.StdEncoding.EncodeToString([]byte("12345678901234567890"))
	cases := []struct {
		unix int64
		want string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
		{20000000000, "353130"},
	}
	for _, c := range cases {
		if got := Code(secret, time.Unix(c.unix, 0)); got != c.want {
			t.Errorf("Code at %d = %s, want %s", c.unix, got, c.want)
		}
	}
}

func TestCounterBoundaries(t *testing.T) {
	cases := []struct {
		ms   int64
		want int64
	}{
		{0, 0},
		{29999, 0},
		{30000, 1},
		{1700000009999, 56666666},
		{1700000010000, 56666667},
		{-1, -1},
		{-30000, -1},
		{-30001, -2},
	}
	for _, c := range cases {
		if got := Counter(time.UnixMilli(c.ms)); got != c.want {
			t.Errorf("Counter(%d) = %d, want %d", c.ms, got, c.want)
		}
	}
}

func TestDecodeTolerance(t *testing.T) {
	cases := []struct {
		in   string
		want []byte
	}{
		{"", []byte{}},
		{"A", []byte{}},
		{"J", []byte{0x48}},
		{"JB", []byte{0x48, 0x40}},
		{"JBSWY3DP", []byte("Hello")},
		{"jbswy3dp", []byte("Hello")},
		{"JB=SW==Y3DP=", []byte("Hello")},
		{"JBSWY3DP\n", []byte("Hello")},
		{"8", []byte{}},
		{"7", []byte{0xf8}},
		{"0", Decode("O")},
		{"1", Decode("I")},
		{"JBSW Y3DP", []byte("Hello")},
		{"JBSW-Y3DP", []byte("Hello")},
		{"JB\tSW\r\nY3\vDP\f", []byte("Hello")},
		{"JBSW\u00a0Y3\u3000DP\u2028", []byte("Hello")},
		{" - ", []byte{}},
		{"JBSW_Y3DP", Decode("JBSWAY3DP")},
		{"JBSW!Y3DP", Decode("JBSWAY3DP")},
		{"JBSW9Y3DP", Decode("JBSWAY3DP")},
		{"JBSWéY3DP", Decode("JBSWAY3DP")},
		{"JBSW🔑Y3DP", Decode("JBSWAAY3DP")},
	}
	for _, c := range cases {
		if got := Decode(c.in); !bytes.Equal(got, c.want) {
			t.Errorf("Decode(%q) = %x, want %x", c.in, got, c.want)
		}
	}
}

func TestDecodeMatchesStandardForCanonicalInput(t *testing.T) {
	for n := 0; n <= 64; n++ {
		raw := make([]byte, n)
		for i := range raw {
			raw[i] = byte(i*37 + n)
		}
		enc := base32.StdEncoding.EncodeToString(raw)
		if got := Decode(enc); !bytes.Equal(got, raw) {
			t.Errorf("len %d: Decode(%q) = %x, want %x", n, enc, got, raw)
		}
	}
}

func TestEmptySecretProducesCode(t *testing.T) {
	got := Code("", time.Unix(1700000000, 0))
	if len(got) != Digits {
		t.Fatalf("Code(\"\") = %q, want %d digits", got, Digits)
	}
}

// secretVector 是 secret-normalization.json 中的一条规范化对照。
type secretVector struct {
	Name       string  `json:"name"`
	Input      string  `json:"input"`
	Normalized *string `json:"normalized"`
	Error      *string `json:"error"`
}

// secretErrors 把对照文件中的错误类别映射为 NormalizeSecret 的哨兵错误。
var secretErrors = map[string]error{"uri": ErrSecretIsURI, "alphabet": ErrSecretAlphabet, "length": ErrSecretLength}

func TestNormalizeSecretVectors(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/secret-normalization.json")
	if err != nil {
		t.Fatalf("read secret-normalization.json: %v", err)
	}
	var file struct {
		Vectors []secretVector `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("parse secret-normalization.json: %v", err)
	}
	if len(file.Vectors) == 0 {
		t.Fatal("secret-normalization.json has no vectors")
	}
	seen := map[string]bool{}
	for _, v := range file.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			if seen[v.Name] {
				t.Fatalf("duplicate vector name %q", v.Name)
			}
			seen[v.Name] = true
			if (v.Normalized == nil) == (v.Error == nil) {
				t.Fatalf("vector must have exactly one of normalized and error")
			}
			got, err := NormalizeSecret(v.Input)
			if v.Normalized != nil {
				if err != nil || got != *v.Normalized {
					t.Fatalf("NormalizeSecret(%q) = %q, %v; want %q", v.Input, got, err, *v.Normalized)
				}
				if again, err := NormalizeSecret(got); err != nil || again != got {
					t.Fatalf("NormalizeSecret is not idempotent on %q: %q, %v", got, again, err)
				}
				if Code(v.Input, time.Unix(1700000000, 0)) != Code(got, time.Unix(1700000000, 0)) {
					t.Fatalf("raw and normalized inputs decode to different codes")
				}
				return
			}
			want, ok := secretErrors[*v.Error]
			if !ok {
				t.Fatalf("unknown error kind %q", *v.Error)
			}
			if !errors.Is(err, want) || got != "" {
				t.Fatalf("NormalizeSecret(%q) = %q, %v; want %v", v.Input, got, err, want)
			}
		})
	}
	for kind := range secretErrors {
		found := false
		for _, v := range file.Vectors {
			found = found || v.Error != nil && *v.Error == kind
		}
		if !found {
			t.Errorf("no vector covers error kind %q", kind)
		}
	}
}
