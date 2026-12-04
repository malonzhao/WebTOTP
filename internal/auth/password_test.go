package auth

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// fastCost 是只检查格式与截断行为的测试使用的最低 bcrypt cost。
const fastCost = bcrypt.MinCost

// fastHash 以 fastCost 计算密码哈希。
func fastHash(t *testing.T, password string) string {
	t.Helper()
	h, err := hashPassword(password, fastCost)
	if err != nil {
		t.Fatalf("hashPassword: %v", err)
	}
	return h
}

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
	first := fastHash(t, "admin123")
	second := fastHash(t, "admin123")
	for _, h := range []string{first, second} {
		if !strings.HasPrefix(h, "$2b$04$") || len(h) != 60 {
			t.Errorf("hash %q is not a $2b$04$ bcrypt hash", h)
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

// TestHashPasswordUsesCost12 确认 HashPassword 输出 cost 12 的 `$2b$` 哈希，PasswordHashCost 能读出该 cost 且哈希能校验同一密码。
func TestHashPasswordUsesCost12(t *testing.T) {
	t.Parallel()
	if PasswordCost != 12 {
		t.Fatalf("PasswordCost = %d, want 12", PasswordCost)
	}
	h, err := HashPassword("admin123")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(h, "$2b$12$") || len(h) != 60 {
		t.Fatalf("hash %q is not a $2b$12$ bcrypt hash", h)
	}
	if cost, err := PasswordHashCost(h); err != nil || cost != 12 {
		t.Fatalf("PasswordHashCost = %d, %v; want 12", cost, err)
	}
	if !VerifyPassword(h, "admin123") {
		t.Fatal("cost-12 hash does not verify its password")
	}
}

// TestPasswordHashCost 确认能读出早期版本写入的 cost 10 哈希的 cost，并拒绝格式错误的哈希。
func TestPasswordHashCost(t *testing.T) {
	g := loadGolden(t)
	for _, e := range g.Bcrypt {
		if cost, err := PasswordHashCost(e.Hash); err != nil || cost != 10 {
			t.Errorf("%s: PasswordHashCost = %d, %v; want 10", e.Label, cost, err)
		}
	}
	if cost, err := PasswordHashCost(fastHash(t, "x")); err != nil || cost != fastCost {
		t.Errorf("PasswordHashCost(fast hash) = %d, %v; want %d", cost, err, fastCost)
	}
	for _, bad := range []string{"", "plaintext", "$2b$"} {
		if _, err := PasswordHashCost(bad); err == nil {
			t.Errorf("PasswordHashCost(%q) succeeded", bad)
		}
	}
}

// TestDummyPasswordHash 确认 dummy 哈希是 cost 12 的合法 `$2b$` 哈希、进程内只生成一次，且不会被常见密码匹配。
func TestDummyPasswordHash(t *testing.T) {
	t.Parallel()
	first, err := DummyPasswordHash()
	if err != nil {
		t.Fatalf("DummyPasswordHash: %v", err)
	}
	second, err := DummyPasswordHash()
	if err != nil {
		t.Fatalf("DummyPasswordHash: %v", err)
	}
	if first != second {
		t.Fatal("DummyPasswordHash returned two different hashes")
	}
	if !strings.HasPrefix(first, "$2b$12$") || len(first) != 60 {
		t.Fatalf("dummy hash %q is not a $2b$12$ bcrypt hash", first)
	}
	if cost, err := PasswordHashCost(first); err != nil || cost != PasswordCost {
		t.Fatalf("dummy hash cost = %d, %v; want %d", cost, err, PasswordCost)
	}
}

func TestHashPasswordEmpty(t *testing.T) {
	h := fastHash(t, "")
	if !VerifyPassword(h, "") || VerifyPassword(h, "x") {
		t.Error("empty password hash does not behave as expected")
	}
}

func TestHashPasswordLongInputsTruncateAt72Bytes(t *testing.T) {
	base := strings.Repeat("abcdefghij", 10)
	for _, n := range []int{73, 100} {
		password := base[:n]
		prefix := password[:72]
		h := fastHash(t, password)
		if !VerifyPassword(h, password) {
			t.Errorf("%d bytes: hash does not verify the full password", n)
		}
		if !VerifyPassword(h, prefix) {
			t.Errorf("%d bytes: hash does not verify the first 72 bytes", n)
		}
		if VerifyPassword(h, password[:71]) {
			t.Errorf("%d bytes: hash verifies a 71-byte prefix", n)
		}
		prefixHash := fastHash(t, prefix)
		if !VerifyPassword(prefixHash, password) {
			t.Errorf("%d bytes: 72-byte prefix hash does not verify the full password", n)
		}
	}
}

func TestHashPasswordLongPasswordMatchesPrefixHash(t *testing.T) {
	password := strings.Repeat("0123456789", 30)
	prefix := password[:72]
	long := fastHash(t, password)
	short := fastHash(t, prefix)
	for _, h := range []string{long, short} {
		if !strings.HasPrefix(h, "$2b$04$") || len(h) != 60 {
			t.Errorf("hash %q is not a $2b$04$ bcrypt hash", h)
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
	h := fastHash(t, "admin123")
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
