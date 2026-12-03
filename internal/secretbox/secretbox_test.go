package secretbox

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
)

// golden 是测试所需的 golden.json 子集。
type golden struct {
	Config struct {
		EncryptionKey string `json:"encryptionKey"`
	} `json:"config"`
	Ciphertexts []struct {
		Plaintext  string `json:"plaintext"`
		Ciphertext string `json:"ciphertext"`
	} `json:"ciphertexts"`
}

// formatPattern 是新密文必须满足的序列化格式。
var formatPattern = regexp.MustCompile(`^[0-9a-f]{24}:[0-9a-f]*:[0-9a-f]{32}$`)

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

// newBox 用对照数据里的测试密钥构造 Box。
func newBox(t *testing.T, g golden) *Box {
	t.Helper()
	b, err := New([]byte(g.Config.EncryptionKey))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return b
}

func TestNewRejectsWrongKeyLength(t *testing.T) {
	for _, n := range []int{0, 16, 31, 33, 64} {
		if _, err := New(make([]byte, n)); err == nil {
			t.Errorf("New with %d-byte key: expected error", n)
		}
	}
}

func TestGoldenCiphertextsDecrypt(t *testing.T) {
	g := loadGolden(t)
	if len(g.Ciphertexts) == 0 {
		t.Fatal("golden.json has no ciphertexts")
	}
	b := newBox(t, g)
	for i, c := range g.Ciphertexts {
		got, err := b.Decrypt(c.Ciphertext)
		if err != nil {
			t.Errorf("ciphertext %d: Decrypt: %v", i, err)
			continue
		}
		if got != c.Plaintext {
			t.Errorf("ciphertext %d: got %q, want %q", i, got, c.Plaintext)
		}
	}
}

func TestEncryptFormatAndRoundTrip(t *testing.T) {
	g := loadGolden(t)
	b := newBox(t, g)
	inputs := []string{"", "A", "JBSWY3DPEHPK3PXP", "密钥-ключ-🔑", "colon:separated:value", "quote\"backslash\\newline\ntab\t"}
	for _, c := range g.Ciphertexts {
		inputs = append(inputs, c.Plaintext)
	}
	for _, in := range inputs {
		enc, err := b.Encrypt(in)
		if err != nil {
			t.Fatalf("Encrypt(%q): %v", in, err)
		}
		if !formatPattern.MatchString(enc) {
			t.Errorf("Encrypt(%q) = %q, does not match format", in, enc)
		}
		if in != "" && strings.Contains(enc, in) {
			t.Errorf("Encrypt(%q) contains the plaintext", in)
		}
		dec, err := b.Decrypt(enc)
		if err != nil {
			t.Errorf("Decrypt(Encrypt(%q)): %v", in, err)
			continue
		}
		if dec != in {
			t.Errorf("round trip: got %q, want %q", dec, in)
		}
	}
}

func TestEncryptEmptyPlaintextHasEmptyMiddle(t *testing.T) {
	b := newBox(t, loadGolden(t))
	enc, err := b.Encrypt("")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	parts := strings.Split(enc, ":")
	if len(parts) != 3 || parts[1] != "" {
		t.Fatalf("Encrypt(\"\") = %q, want nonce::tag", enc)
	}
}

func TestEncryptUsesFreshNonce(t *testing.T) {
	b := newBox(t, loadGolden(t))
	first, err := b.Encrypt("JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	second, err := b.Encrypt("JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if first == second {
		t.Fatal("two encryptions of the same plaintext are identical")
	}
	if strings.Split(first, ":")[0] == strings.Split(second, ":")[0] {
		t.Fatal("two encryptions reused the nonce")
	}
}

// flipHexBit 翻转十六进制串中第 bit 位后重新编码。
func flipHexBit(t *testing.T, s string, bit int) string {
	t.Helper()
	raw, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("decode hex: %v", err)
	}
	raw[bit/8] ^= 1 << (bit % 8)
	return hex.EncodeToString(raw)
}

func TestTamperedTagFails(t *testing.T) {
	g := loadGolden(t)
	b := newBox(t, g)
	for _, c := range g.Ciphertexts {
		parts := strings.Split(c.Ciphertext, ":")
		for bit := 0; bit < TagSize*8; bit++ {
			tampered := parts[0] + ":" + parts[1] + ":" + flipHexBit(t, parts[2], bit)
			if _, err := b.Decrypt(tampered); !errors.Is(err, ErrAuthentication) {
				t.Fatalf("tag bit %d flipped: got err %v, want ErrAuthentication", bit, err)
			}
		}
	}
}

func TestTamperedCiphertextAndNonceFail(t *testing.T) {
	g := loadGolden(t)
	b := newBox(t, g)
	for i, c := range g.Ciphertexts {
		parts := strings.Split(c.Ciphertext, ":")
		if parts[1] != "" {
			for bit := 0; bit < len(parts[1])*4; bit++ {
				tampered := parts[0] + ":" + flipHexBit(t, parts[1], bit) + ":" + parts[2]
				if _, err := b.Decrypt(tampered); !errors.Is(err, ErrAuthentication) {
					t.Fatalf("ciphertext %d body bit %d flipped: got err %v", i, bit, err)
				}
			}
			truncated := parts[0] + ":" + parts[1][:len(parts[1])-2] + ":" + parts[2]
			if _, err := b.Decrypt(truncated); err == nil {
				t.Errorf("ciphertext %d truncated body: expected error", i)
			}
		}
		extended := parts[0] + ":" + parts[1] + "00:" + parts[2]
		if _, err := b.Decrypt(extended); err == nil {
			t.Errorf("ciphertext %d extended body: expected error", i)
		}
		nonce := flipHexBit(t, parts[0], 0) + ":" + parts[1] + ":" + parts[2]
		if _, err := b.Decrypt(nonce); err == nil {
			t.Errorf("ciphertext %d nonce flipped: expected error", i)
		}
	}
}

func TestDifferentKeyFails(t *testing.T) {
	g := loadGolden(t)
	other, err := New([]byte("fedcba9876543210fedcba9876543210"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	for i, c := range g.Ciphertexts {
		if _, err := other.Decrypt(c.Ciphertext); !errors.Is(err, ErrAuthentication) {
			t.Errorf("ciphertext %d under another key: got err %v, want ErrAuthentication", i, err)
		}
	}
	enc, err := newBox(t, g).Encrypt("JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if _, err := other.Decrypt(enc); err == nil {
		t.Error("new ciphertext under another key: expected error")
	}
}

func TestMalformedInputs(t *testing.T) {
	g := loadGolden(t)
	b := newBox(t, g)
	valid := g.Ciphertexts[0].Ciphertext
	parts := strings.Split(valid, ":")
	cases := map[string]string{
		"empty":          "",
		"one part":       parts[0],
		"two parts":      parts[0] + ":" + parts[1],
		"four parts":     valid + ":00",
		"bad nonce hex":  "zz" + parts[0][2:] + ":" + parts[1] + ":" + parts[2],
		"bad body hex":   parts[0] + ":" + parts[1] + "z:" + parts[2],
		"bad tag hex":    parts[0] + ":" + parts[1] + ":" + parts[2][:30] + "zz",
		"odd body hex":   parts[0] + ":" + parts[1] + "0:" + parts[2],
		"short nonce":    parts[0][:22] + ":" + parts[1] + ":" + parts[2],
		"long nonce":     parts[0] + "00:" + parts[1] + ":" + parts[2],
		"short tag":      parts[0] + ":" + parts[1] + ":" + parts[2][:30],
		"long tag":       parts[0] + ":" + parts[1] + ":" + parts[2] + "00",
		"plaintext only": "JBSWY3DPEHPK3PXP",
	}
	for name, in := range cases {
		if _, err := b.Decrypt(in); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestErrorsDoNotLeakSecrets(t *testing.T) {
	g := loadGolden(t)
	b := newBox(t, g)
	other, err := New([]byte("fedcba9876543210fedcba9876543210"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	for _, c := range g.Ciphertexts {
		_, err := other.Decrypt(c.Ciphertext)
		if err == nil {
			t.Fatal("expected error")
		}
		msg := err.Error()
		if c.Plaintext != "" && strings.Contains(msg, c.Plaintext) {
			t.Errorf("error %q contains plaintext", msg)
		}
		if strings.Contains(msg, g.Config.EncryptionKey) || strings.Contains(msg, "fedcba9876543210") {
			t.Errorf("error %q contains key material", msg)
		}
	}
	_, err = b.Decrypt("JBSWY3DPEHPK3PXP")
	if err == nil || strings.Contains(err.Error(), "JBSWY3DPEHPK3PXP") {
		t.Errorf("malformed input error leaks input: %v", err)
	}
	_, err = New([]byte("short-secret-key"))
	if err == nil || strings.Contains(err.Error(), "short-secret-key") {
		t.Errorf("key length error leaks key: %v", err)
	}
}
