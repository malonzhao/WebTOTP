package auth

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// golden 是测试所需的 golden.json 子集。
type golden struct {
	Config struct {
		JWTSecret        string `json:"jwtSecret"`
		JWTRefreshSecret string `json:"jwtRefreshSecret"`
	} `json:"config"`
	Bcrypt []struct {
		Label    string `json:"label"`
		Password string `json:"password"`
		Hash     string `json:"hash"`
	} `json:"bcrypt"`
	BcryptCompare []struct {
		Label    string `json:"label"`
		Password string `json:"password"`
		Hash     string `json:"hash"`
		Matches  bool   `json:"matches"`
	} `json:"bcryptCompare"`
	Tokens []goldenToken `json:"tokens"`
}

// goldenToken 是 golden.json 中的一条令牌对照记录。
type goldenToken struct {
	Label          string `json:"label"`
	Kind           string `json:"kind"`
	Secret         string `json:"secret"`
	Algorithm      string `json:"algorithm"`
	Token          string `json:"token"`
	Payload        Claims `json:"payload"`
	AcceptedByNode bool   `json:"acceptedByNode"`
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

func TestGoldenHashesVerify(t *testing.T) {
	g := loadGolden(t)
	if len(g.Bcrypt) == 0 {
		t.Fatal("golden.json has no bcrypt entries")
	}
	for _, e := range g.Bcrypt {
		if !VerifyPassword(e.Hash, e.Password) {
			t.Errorf("%s: golden hash does not verify", e.Label)
		}
	}
}

func TestGoldenCompareTable(t *testing.T) {
	g := loadGolden(t)
	if len(g.BcryptCompare) == 0 {
		t.Fatal("golden.json has no bcryptCompare entries")
	}
	for _, e := range g.BcryptCompare {
		t.Run(e.Label, func(t *testing.T) {
			if got := VerifyPassword(e.Hash, e.Password); got != e.Matches {
				t.Errorf("VerifyPassword = %v, want %v", got, e.Matches)
			}
		})
	}
}

func TestHashPasswordFormatAndSalt(t *testing.T) {
	first, err := HashPassword("admin123")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	second, err := HashPassword("admin123")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	for _, h := range []string{first, second} {
		if !strings.HasPrefix(h, "$2b$10$") || len(h) != 60 {
			t.Errorf("hash %q is not a $2b$10$ bcrypt hash", h)
		}
		if !VerifyPassword(h, "admin123") {
			t.Errorf("hash %q does not verify its password", h)
		}
		if VerifyPassword(h, "admin124") {
			t.Errorf("hash %q verifies a wrong password", h)
		}
	}
	if first == second {
		t.Error("two hashes of the same password are identical")
	}
}

func TestHashPasswordEmpty(t *testing.T) {
	h, err := HashPassword("")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !VerifyPassword(h, "") || VerifyPassword(h, "x") {
		t.Error("empty password hash does not behave as expected")
	}
}

func TestHashPasswordLongInputsTruncateAt72Bytes(t *testing.T) {
	base := strings.Repeat("abcdefghij", 10)
	for _, n := range []int{73, 100} {
		password := base[:n]
		prefix := password[:72]
		h, err := HashPassword(password)
		if err != nil {
			t.Fatalf("HashPassword(%d bytes): %v", n, err)
		}
		if !VerifyPassword(h, password) {
			t.Errorf("%d bytes: hash does not verify the full password", n)
		}
		if !VerifyPassword(h, prefix) {
			t.Errorf("%d bytes: hash does not verify the first 72 bytes", n)
		}
		if VerifyPassword(h, password[:71]) {
			t.Errorf("%d bytes: hash verifies a 71-byte prefix", n)
		}
		prefixHash, err := HashPassword(prefix)
		if err != nil {
			t.Fatalf("HashPassword(72 bytes): %v", err)
		}
		if !VerifyPassword(prefixHash, password) {
			t.Errorf("%d bytes: 72-byte prefix hash does not verify the full password", n)
		}
	}
}

func TestHashPasswordLongPasswordMatchesPrefixHash(t *testing.T) {
	password := strings.Repeat("0123456789", 30)
	prefix := password[:72]
	long, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword(300 bytes): %v", err)
	}
	short, err := HashPassword(prefix)
	if err != nil {
		t.Fatalf("HashPassword(72 bytes): %v", err)
	}
	for _, h := range []string{long, short} {
		if !strings.HasPrefix(h, "$2b$10$") || len(h) != 60 {
			t.Errorf("hash %q is not a $2b$10$ bcrypt hash", h)
		}
	}
	if !VerifyPassword(long, prefix) {
		t.Error("300-byte password hash does not verify its first 72 bytes")
	}
	if !VerifyPassword(short, password) {
		t.Error("72-byte prefix hash does not verify the 300-byte password")
	}
	if !VerifyPassword(long, password) || !VerifyPassword(short, prefix) {
		t.Error("hash does not verify its own password")
	}
}

func TestVerifyPasswordAcceptsBothVersions(t *testing.T) {
	h, err := HashPassword("admin123")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	legacy := "$2a$" + h[4:]
	if !VerifyPassword(h, "admin123") || !VerifyPassword(legacy, "admin123") {
		t.Error("$2a$ and $2b$ forms of the same hash do not both verify")
	}
}

func TestVerifyPasswordMalformedHashes(t *testing.T) {
	g := loadGolden(t)
	valid := g.Bcrypt[0].Hash
	password := g.Bcrypt[0].Password
	cases := map[string]string{
		"empty":           "",
		"prefix only":     "$2b$",
		"no cost":         "$2b$$",
		"truncated":       valid[:30],
		"missing last":    valid[:len(valid)-1],
		"extra suffix":    valid + "x",
		"2y prefix":       "$2y$" + valid[4:],
		"2x prefix":       "$2x$" + valid[4:],
		"2 prefix":        "$2$" + valid[4:],
		"3b prefix":       "$3b$" + valid[4:],
		"cost 03":         "$2b$03$" + valid[7:],
		"cost 32":         "$2b$32$" + valid[7:],
		"cost letters":    "$2b$ab$" + valid[7:],
		"bad salt chars":  "$2b$10$" + strings.Repeat("!", 53),
		"plaintext":       password,
		"uppercase 2B":    "$2B$" + valid[4:],
		"leading space":   " " + valid,
		"trailing spaces": valid + "   ",
		"noncanonical salt": valid[:saltEnd-1] +
			string(bcryptAlphabet[strings.IndexByte(bcryptAlphabet, valid[saltEnd-1])+1]) + valid[saltEnd:],
	}
	for name, hash := range cases {
		t.Run(name, func(t *testing.T) {
			if VerifyPassword(hash, password) {
				t.Errorf("malformed hash %q verified", hash)
			}
		})
	}
}
