package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/malonzhao/WebTOTP/internal/totp"
)

// ciphertextPattern 是存储密文 `nonce:ciphertext:tag` 的格式。
var ciphertextPattern = regexp.MustCompile(`^[0-9a-f]{24}:[0-9a-f]*:[0-9a-f]{32}$`)

// referenceTime 是规格中参考验证码使用的时刻 Unix 1700000000。
var referenceTime = time.UnixMilli(1700000000000)

// createBinding 通过 API 创建绑定并返回响应对象。
func (e *testEnv) createBinding(token, platformID, account, secret string) map[string]any {
	e.t.Helper()
	resp := e.do("POST", "/api/user-platforms", map[string]any{"platformId": platformID, "accountName": account, "secret": secret}, bearer(token)...)
	wantStatus(e.t, resp, http.StatusCreated)
	return resp.object(e.t)
}

// listBindings 请求绑定列表，确认没有条目带 accountName，返回各条目在库中的账号名、total、hasMore 与条目。
func (e *testEnv) listBindings(token, query string) ([]string, float64, bool, []any) {
	e.t.Helper()
	resp := e.do("GET", "/api/user-platforms"+query, nil, bearer(token)...)
	wantStatus(e.t, resp, http.StatusOK)
	m := resp.object(e.t)
	data := m["data"].([]any)
	var names []string
	for _, d := range data {
		b := d.(map[string]any)
		if _, ok := b["accountName"]; ok {
			e.t.Fatalf("list entry exposes accountName: %v", b)
		}
		names = append(names, e.storedAccountName(b["id"].(string)))
	}
	return names, m["total"].(float64), m["hasMore"].(bool), data
}

// storedAccountName 读取库中绑定 id 的账号名。
func (e *testEnv) storedAccountName(id string) string {
	e.t.Helper()
	var name string
	if err := e.raw.QueryRow(`SELECT "accountName" FROM "user_platforms" WHERE "id" = ?`, id).Scan(&name); err != nil {
		e.t.Fatalf("read account name of %s: %v", id, err)
	}
	return name
}

// bindingLabel 返回列表条目的 “库中账号名@平台名”。
func (e *testEnv) bindingLabel(entry any) string {
	e.t.Helper()
	b := entry.(map[string]any)
	return e.storedAccountName(b["id"].(string)) + "@" + b["platform"].(map[string]any)["name"].(string)
}

// TestTOTPBindings_NewBinding 对应场景 “New binding”。
func TestTOTPBindings_NewBinding(t *testing.T) {
	env := newEnv(t, envOptions{})
	resp := env.do("POST", "/api/user-platforms",
		map[string]any{"platformId": githubPlatformID, "accountName": "new-account", "secret": "JBSWY3DPEHPK3PXP", "extra": 1},
		bearer(env.access(adminID, "admin"))...)
	wantStatus(t, resp, http.StatusCreated)
	var keys []string
	dec := json.NewDecoder(strings.NewReader(string(resp.body)))
	_, _ = dec.Token()
	for dec.More() {
		tok, _ := dec.Token()
		keys = append(keys, tok.(string))
		var skip json.RawMessage
		_ = dec.Decode(&skip)
	}
	want := []string{"id", "userId", "platformId", "createdAt", "updatedAt", "platform"}
	if !equalStrings(keys, want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	m := resp.object(t)
	if m["userId"] != adminID || m["platformId"] != githubPlatformID || strings.Contains(string(resp.body), "new-account") ||
		m["createdAt"] != "2026-12-02T15:04:22.039Z" || m["updatedAt"] != m["createdAt"] {
		t.Fatalf("binding = %s", resp.body)
	}
	if name := env.storedAccountName(m["id"].(string)); name != "new-account" {
		t.Fatalf("stored account name = %q", name)
	}
	wantBodyField(t, m["platform"], `{"id":"`+githubPlatformID+`","name":"GitHub","createdAt":"2026-12-02T15:04:13.214Z","updatedAt":"2026-12-02T15:04:13.214Z"}`)
	if n := env.count(`SELECT count(*) FROM "user_platforms" WHERE "id" = ? AND "userId" = ?`, m["id"], adminID); n != 1 {
		t.Fatalf("binding not stored")
	}
}

// wantBodyField 断言 JSON 值与期望文本语义相同。
func wantBodyField(t *testing.T, got any, want string) {
	t.Helper()
	var w any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("bad expected JSON: %v", err)
	}
	g, _ := json.Marshal(got)
	wb, _ := json.Marshal(w)
	if string(g) != string(wb) {
		t.Fatalf("got %s, want %s", g, wb)
	}
}

// TestTOTPBindings_DuplicateForSameUser 对应场景 “Duplicate platform and account name for the same user”。
func TestTOTPBindings_DuplicateForSameUser(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	env.createBinding(tok, githubPlatformID, "dup", "JBSWY3DPEHPK3PXP")
	before := env.snapshot("user_platforms")
	wantError(t, env.do("POST", "/api/user-platforms",
		map[string]any{"platformId": githubPlatformID, "accountName": "dup", "secret": "GEZDGNBVGY3TQOJQ"}, bearer(tok)...),
		http.StatusConflict, "User platform already exists")
	wantError(t, env.do("POST", "/api/user-platforms",
		map[string]any{"platformId": githubPlatformID, "accountName": "octocat", "secret": "GEZDGNBVGY3TQOJQ"}, bearer(tok)...),
		http.StatusConflict, "User platform already exists")
	if after := env.snapshot("user_platforms"); after != before {
		t.Fatalf("bindings changed")
	}
	env.createBinding(tok, googlePlatformID, "dup", "JBSWY3DPEHPK3PXP")
	env.createBinding(tok, githubPlatformID, "DUP", "JBSWY3DPEHPK3PXP")
}

// TestTOTPBindings_SameAccountDifferentUsers 对应场景 “Same platform and account name for different users”。
func TestTOTPBindings_SameAccountDifferentUsers(t *testing.T) {
	env := newEnv(t, envOptions{})
	env.createBinding(env.access(adminID, "admin"), googlePlatformID, "shared", "JBSWY3DPEHPK3PXP")
	env.createBinding(env.access(aliceID, "alice"), googlePlatformID, "shared", "JBSWY3DPEHPK3PXP")
}

// TestTOTPBindings_UnknownPlatform 对应 “Create binding” 下的场景 “Unknown platform”。
func TestTOTPBindings_UnknownPlatform(t *testing.T) {
	env := newEnv(t, envOptions{})
	before := env.snapshot("user_platforms")
	wantError(t, env.do("POST", "/api/user-platforms",
		map[string]any{"platformId": unknownID, "accountName": "x", "secret": "JBSWY3DPEHPK3PXP"}, bearer(env.access(adminID, "admin"))...),
		http.StatusNotFound, "Platform not found")
	if after := env.snapshot("user_platforms"); after != before {
		t.Fatalf("bindings changed")
	}
}

// TestTOTPBindings_CreateValidation 确认创建绑定的必填字段缺失或类型不对时返回 400，空账号名被接受。
func TestTOTPBindings_CreateValidation(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	before := env.snapshot("user_platforms")
	wantValidation(t, env.do("POST", "/api/user-platforms", map[string]any{}, bearer(tok)...),
		"Platform ID must be a string", "Account name must be a string", "OTP secret must be a string")
	wantValidation(t, env.do("POST", "/api/user-platforms", nil, bearer(tok)...),
		"Platform ID must be a string", "Account name must be a string", "OTP secret must be a string")
	wantValidation(t, env.do("POST", "/api/user-platforms",
		map[string]any{"platformId": googlePlatformID, "secret": "JBSWY3DPEHPK3PXP"}, bearer(tok)...), "Account name must be a string")
	wantValidation(t, env.do("POST", "/api/user-platforms",
		map[string]any{"platformId": githubPlatformID, "accountName": "x", "secret": 123456}, bearer(tok)...), "OTP secret must be a string")
	wantValidation(t, env.do("POST", "/api/user-platforms",
		map[string]any{"platformId": nil, "accountName": "x", "secret": false}, bearer(tok)...),
		"Platform ID must be a string", "OTP secret must be a string")
	if after := env.snapshot("user_platforms"); after != before {
		t.Fatalf("bindings changed")
	}
	m := env.createBinding(tok, githubPlatformID, "", "JBSWY3DPEHPK3PXP")
	if _, ok := m["accountName"]; ok || env.storedAccountName(m["id"].(string)) != "" {
		t.Fatalf("empty account name: response %v, stored %q", m, env.storedAccountName(m["id"].(string)))
	}
}

// storedSecret 返回绑定在库中的密文及其解密结果。
func (e *testEnv) storedSecret(id any) (string, string) {
	e.t.Helper()
	var stored string
	if err := e.raw.QueryRow(`SELECT "encryptedSecret" FROM "user_platforms" WHERE "id" = ?`, id).Scan(&stored); err != nil {
		e.t.Fatalf("read stored secret: %v", err)
	}
	plain, err := e.box.Decrypt(stored)
	if err != nil {
		e.t.Fatalf("decrypt stored secret: %v", err)
	}
	return stored, plain
}

// TestTOTPBindings_SecretInputIsValidated 对应 “Secret input is validated” 的四个场景及 api-conventions 的 “Binding secret that is not Base32”。
func TestTOTPBindings_SecretInputIsValidated(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")

	m := env.createBinding(tok, githubPlatformID, "grouped-lowercase", "jbsw y3dp ehpk 3pxp")
	if _, plain := env.storedSecret(m["id"]); plain != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("Grouped lowercase secret: stored secret decrypts to %q", plain)
	}
	if got := env.revealAt(tok, adminID, m["id"].(string), referenceTime)["token"]; got != "324550" {
		t.Fatalf("Grouped lowercase secret: token %v, want 324550", got)
	}
	for i, tc := range []struct{ secret, stored string }{
		{"JBSW-Y3DP-EHPK-3PXP", "JBSWY3DPEHPK3PXP"},
		{"JBSWY3DPEHPK3PXPJBSWY3DPEH======", "JBSWY3DPEHPK3PXPJBSWY3DPEH"},
		{"\tjbswy3dp\u3000ehpk3pxp\n", "JBSWY3DPEHPK3PXP"},
	} {
		created := env.createBinding(tok, githubPlatformID, fmt.Sprintf("normalized-%d", i), tc.secret)
		if _, plain := env.storedSecret(created["id"]); plain != tc.stored {
			t.Fatalf("%q stored as %q, want %q", tc.secret, plain, tc.stored)
		}
	}

	before := env.snapshot("user_platforms")
	cases := []struct {
		scenario, secret, message string
	}{
		{"Characters outside Base32", "JBSWY3DPEHPK3PX8", secretAlphabetMessage},
		{"Characters outside Base32", "JBSWY3DPEHPK3PX9", secretAlphabetMessage},
		{"Characters outside Base32", "JBSWY3DPEHPK3PX0", secretAlphabetMessage},
		{"Characters outside Base32", "JBSWY3DPEHPK3PX1", secretAlphabetMessage},
		{"Characters outside Base32", "3132333435363738393031323334353637383930", secretAlphabetMessage},
		{"Pasted URI", "otpauth://totp/GitHub:alice?secret=JBSWY3DPEHPK3PXP", secretURIMessage},
		{"Pasted URI", "  OTPAUTH://totp/GitHub:alice?secret=JBSWY3DPEHPK3PXP", secretURIMessage},
		{"Too short", "JBSWY3DP", secretLengthMessage},
		{"Too short", "", secretLengthMessage},
		{"Too short", " - = ", secretLengthMessage},
		{"Too long", strings.Repeat("A", 257), secretLengthMessage},
		{"Binding secret that is not Base32", "not-a-secret!", secretAlphabetMessage},
	}
	for i, tc := range cases {
		resp := env.do("POST", "/api/user-platforms",
			map[string]any{"platformId": githubPlatformID, "accountName": fmt.Sprintf("rejected-%d", i), "secret": tc.secret}, bearer(tok)...)
		wantValidation(t, resp, tc.message)
		if !strings.HasPrefix(tc.message, "secret ") {
			t.Fatalf("%s: message %q does not name secret", tc.scenario, tc.message)
		}
	}
	if !strings.Contains(secretURIMessage, "not an otpauth:// link") {
		t.Fatalf("URI message %q does not ask for the secret instead of the link", secretURIMessage)
	}
	wantValidation(t, env.do("POST", "/api/user-platforms",
		map[string]any{"platformId": unknownID, "accountName": "x", "secret": "JBSWY3DP"}, bearer(tok)...), secretLengthMessage)
	if after := env.snapshot("user_platforms"); after != before {
		t.Fatalf("a rejected secret changed the bindings")
	}
}

// TestTOTPBindings_OnlyOwnBindings 对应场景 “Only own bindings”。
func TestTOTPBindings_OnlyOwnBindings(t *testing.T) {
	env := newEnv(t, envOptions{})
	for _, u := range []struct {
		id, name string
		total    float64
	}{{adminID, "admin", legacyAdminBindCount}, {aliceID, "alice", 3}} {
		_, total, hasMore, data := env.listBindings(env.access(u.id, u.name), "?limit=100")
		if total != u.total || hasMore || len(data) != int(u.total) {
			t.Fatalf("%s: total %v, %d items, hasMore %v", u.name, total, len(data), hasMore)
		}
		for _, d := range data {
			if d.(map[string]any)["userId"] != u.id {
				t.Fatalf("%s sees a binding of %v", u.name, d.(map[string]any)["userId"])
			}
		}
	}
}

// seedBindings 在新库中为 admin 创建 n 条按顺序递增创建时间的绑定，并为另一个用户创建一条绑定。
func seedBindings(t *testing.T, n int) (*testEnv, string) {
	t.Helper()
	env := newEnv(t, envOptions{fresh: true})
	var adminUser, github string
	if err := env.raw.QueryRow(`SELECT "id" FROM "users" WHERE "username" = 'admin'`).Scan(&adminUser); err != nil {
		t.Fatalf("find admin: %v", err)
	}
	if err := env.raw.QueryRow(`SELECT "id" FROM "platforms" WHERE "name" = 'GitHub'`).Scan(&github); err != nil {
		t.Fatalf("find GitHub: %v", err)
	}
	tok := env.access(adminUser, "admin")
	for i := range n {
		env.clock.Advance(time.Millisecond)
		env.createBinding(tok, github, fmt.Sprintf("acct-%02d", i), "JBSWY3DPEHPK3PXP")
	}
	env.exec(`INSERT INTO "users" ("id", "username", "password", "isActive", "createdAt", "updatedAt") VALUES ('cother', 'other', 'x', 1, 0, 0)`)
	env.exec(`INSERT INTO "user_platforms" ("id", "userId", "platformId", "accountName", "encryptedSecret", "createdAt", "updatedAt") VALUES ('cotherbinding', 'cother', ?, 'acct-other', 'x:y:z', 9999999999999, 0)`, github)
	return env, tok
}

// TestTOTPBindings_PaginationFlags 对应场景 “Pagination flags”。
func TestTOTPBindings_PaginationFlags(t *testing.T) {
	env, tok := seedBindings(t, 25)
	names, total, hasMore, _ := env.listBindings(tok, "")
	var want []string
	for i := 24; i >= 5; i-- {
		want = append(want, fmt.Sprintf("acct-%02d", i))
	}
	if total != 25 || !hasMore || !equalStrings(names, want) {
		t.Fatalf("default page = %v, total %v, hasMore %v", names, total, hasMore)
	}
}

// TestTOTPBindings_LastPage 对应场景 “Last page”。
func TestTOTPBindings_LastPage(t *testing.T) {
	env, tok := seedBindings(t, 25)
	names, total, hasMore, _ := env.listBindings(tok, "?page=2&limit=20")
	want := []string{"acct-04", "acct-03", "acct-02", "acct-01", "acct-00"}
	if total != 25 || hasMore || !equalStrings(names, want) {
		t.Fatalf("last page = %v, total %v, hasMore %v", names, total, hasMore)
	}
	names, total, hasMore, _ = env.listBindings(tok, "?page=3&limit=20")
	if total != 25 || hasMore || len(names) != 0 {
		t.Fatalf("beyond the end = %v, total %v, hasMore %v", names, total, hasMore)
	}
	_, _, hasMore, _ = env.listBindings(tok, "?page=5&limit=5")
	if hasMore {
		t.Fatalf("exactly at the end: hasMore = true")
	}
}

// TestTOTPBindings_SearchByAccountOrPlatformName 对应场景 “Search by account or platform name”。
func TestTOTPBindings_SearchByAccountOrPlatformName(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	rows, err := env.raw.Query(`SELECT b."accountName", p."name" FROM "user_platforms" b JOIN "platforms" p ON p."id" = b."platformId" WHERE b."userId" = ?`, adminID)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	var want []string
	for rows.Next() {
		var account, platform string
		if err := rows.Scan(&account, &platform); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if strings.Contains(strings.ToLower(account), "git") || strings.Contains(strings.ToLower(platform), "git") {
			want = append(want, account+"@"+platform)
		}
	}
	_ = rows.Close()
	if len(want) < 3 {
		t.Fatalf("fixture has only %d matches", len(want))
	}
	slices.Sort(want)
	for _, q := range []string{"?search=git", "?search=GIT", "?search=%20%20gIt%20%20", "?search=git&search=zzz"} {
		_, total, _, data := env.listBindings(tok, q)
		var got []string
		for _, d := range data {
			got = append(got, env.bindingLabel(d))
		}
		slices.Sort(got)
		if total != float64(len(want)) || !equalStrings(got, want) {
			t.Fatalf("%s: got %v (total %v), want %v", q, got, total, want)
		}
	}
	_, total, _, _ := env.listBindings(env.access(aliceID, "alice"), "?search=git")
	if total != 1 {
		t.Fatalf("alice search total = %v", total)
	}
	_, total, _, _ = env.listBindings(tok, "?search="+strings.Repeat("plain", 41))
	if total != 0 {
		t.Fatalf("over-long search total = %v", total)
	}
}

// TestTOTPBindings_SearchCharactersAreLiteral 对应场景 “Search characters are literal”。
func TestTOTPBindings_SearchCharactersAreLiteral(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	env.createBinding(tok, githubPlatformID, `back\slash`, "JBSWY3DPEHPK3PXP")
	env.createBinding(tok, githubPlatformID, `backXslash`, "JBSWY3DPEHPK3PXP")
	label := func(data []any) []string {
		var got []string
		for _, d := range data {
			got = append(got, env.bindingLabel(d))
		}
		slices.Sort(got)
		return got
	}
	cases := []struct {
		query string
		want  []string
	}{
		{"?search=my_name", []string{"my_name@Facebook"}},
		{"?search=%25", []string{"my%name@Microsoft", "plain@50%_off", "sales%2026@Slack"}},
		{"?search=_", []string{"my_name@Facebook", "plain@50%_off", "plain@snake_case"}},
		{"?search=my%25name", []string{"my%name@Microsoft"}},
		{"?search=MY_NAME", []string{"my_name@Facebook"}},
		{"?search=%5C", []string{`back\slash@GitHub`}},
		{"?search=k%5Cs", []string{`back\slash@GitHub`}},
		{"?search=%5C_", nil},
	}
	for _, tc := range cases {
		_, total, _, data := env.listBindings(tok, tc.query)
		if got := label(data); total != float64(len(tc.want)) || !equalStrings(got, tc.want) {
			t.Errorf("%s: got %v (total %v), want %v", tc.query, got, total, tc.want)
		}
	}
}

// TestTOTPBindings_NoAccountNamesInList 对应场景 “No account names in the list”，并确认搜索仍按账号名匹配。
func TestTOTPBindings_NoAccountNamesInList(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	id := env.createBinding(tok, githubPlatformID, "alice@example.com", "JBSWY3DPEHPK3PXP")["id"].(string)
	for _, q := range []string{"?limit=100", "?search=alice", "?search=ALICE%40example.COM"} {
		resp := env.do("GET", "/api/user-platforms"+q, nil, bearer(tok)...)
		wantStatus(t, resp, http.StatusOK)
		if strings.Contains(string(resp.body), "alice@example.com") || strings.Contains(string(resp.body), "accountName") {
			t.Fatalf("%s exposes account names: %s", q, resp.body)
		}
		_, _, _, data := env.listBindings(tok, q)
		var listed bool
		for _, d := range data {
			listed = listed || d.(map[string]any)["id"] == id
		}
		if !listed {
			t.Fatalf("%s does not list the binding", q)
		}
	}
	_, total, _, data := env.listBindings(tok, "?search=alice@example")
	if total != 1 || len(data) != 1 || data[0].(map[string]any)["id"] != id {
		t.Fatalf("search by account name: total %v, data %v", total, data)
	}
}

// TestTOTPBindings_CreatedAndUpdatedOmitAccountName 对应场景 “Created and updated bindings”。
func TestTOTPBindings_CreatedAndUpdatedOmitAccountName(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	resp := env.do("POST", "/api/user-platforms", map[string]any{"platformId": githubPlatformID, "accountName": "alice", "secret": "JBSWY3DPEHPK3PXP"}, bearer(tok)...)
	wantStatus(t, resp, http.StatusCreated)
	id := resp.object(t)["id"].(string)
	renamed := env.patchBinding(tok, id, map[string]any{"accountName": "alice2"})
	wantStatus(t, renamed, http.StatusOK)
	unchanged := env.patchBinding(tok, id, map[string]any{})
	wantStatus(t, unchanged, http.StatusOK)
	for _, r := range []*response{resp, renamed, unchanged} {
		if strings.Contains(string(r.body), "alice") || strings.Contains(string(r.body), "accountName") {
			t.Fatalf("binding response exposes the account name: %s", r.body)
		}
	}
	if name := env.storedAccountName(id); name != "alice2" {
		t.Fatalf("stored account name = %q", name)
	}
}

// TestTOTPBindings_DeleteOwn 对应场景 “Delete own binding”。
func TestTOTPBindings_DeleteOwn(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	resp := env.do("DELETE", "/api/user-platforms/"+adminOctocatID, nil, bearer(tok)...)
	wantStatus(t, resp, http.StatusNoContent)
	if len(resp.body) != 0 {
		t.Fatalf("204 has a body")
	}
	_, total, _, data := env.listBindings(tok, "?limit=100")
	for _, d := range data {
		if d.(map[string]any)["id"] == adminOctocatID {
			t.Fatalf("deleted binding still listed")
		}
	}
	if total != legacyAdminBindCount-1 {
		t.Fatalf("total = %v", total)
	}
	wantError(t, env.do("DELETE", "/api/user-platforms/"+adminOctocatID, nil, bearer(tok)...), http.StatusNotFound, "User platform not found")
}

// TestTOTPBindings_DeleteUnknown 对应 “Delete own binding” 下的场景 “Unknown binding”。
func TestTOTPBindings_DeleteUnknown(t *testing.T) {
	env := newEnv(t, envOptions{})
	wantError(t, env.do("DELETE", "/api/user-platforms/"+unknownID, nil, bearer(env.access(adminID, "admin"))...),
		http.StatusNotFound, "User platform not found")
}

// TestTOTPBindings_DeleteOtherUsers 对应场景 “Binding of another user”。
func TestTOTPBindings_DeleteOtherUsers(t *testing.T) {
	env := newEnv(t, envOptions{})
	wantError(t, env.do("DELETE", "/api/user-platforms/"+aliceSlackBindingID, nil, bearer(env.access(adminID, "admin"))...),
		http.StatusForbidden, "Forbidden")
	if n := env.count(`SELECT count(*) FROM "user_platforms" WHERE "id" = ?`, aliceSlackBindingID); n != 1 {
		t.Fatalf("binding of another user was deleted")
	}
}

// TestTOTPBindings_BindingStoredByEarlierRelease 对应场景 “Binding stored by an earlier release”：legacy.db 每条可解密绑定在 golden 记录的时刻得到相同验证码。
func TestTOTPBindings_BindingStoredByEarlierRelease(t *testing.T) {
	env := newEnv(t, envOptions{})
	env.exec(`UPDATE "users" SET "isActive" = 1 WHERE "id" = ?`, carolID)
	names := map[string]string{}
	for _, u := range env.golden.LegacyUsers {
		names[u.ID] = u.Username
	}
	checked := 0
	byUser := map[string][]int{}
	for i, b := range env.golden.LegacyBindings {
		if !b.Decryptable {
			continue
		}
		byUser[b.UserID] = append(byUser[b.UserID], i)
		for _, c := range b.Codes {
			env.clock.Set(time.UnixMilli(c.TimeMs))
			m := env.revealAt(env.access(b.UserID, names[b.UserID]), b.UserID, b.ID, time.UnixMilli(c.TimeMs))
			if m["token"] != c.Code || m["serverTime"] != float64(c.TimeMs) || m["accountName"] != b.AccountName {
				t.Errorf("%s at %d: token %v serverTime %v account %v, want %s", b.ID, c.TimeMs, m["token"], m["serverTime"], m["accountName"], c.Code)
			}
			checked++
		}
	}
	if checked < 60 {
		t.Fatalf("checked only %d codes", checked)
	}
	for userID, indexes := range byUser {
		for ci := range env.golden.LegacyBindings[indexes[0]].Codes {
			at := env.golden.LegacyBindings[indexes[0]].Codes[ci].TimeMs
			env.clock.Set(time.UnixMilli(at))
			var ids []string
			for _, i := range indexes {
				ids = append(ids, env.golden.LegacyBindings[i].ID)
			}
			got, m := env.postBatch(env.access(userID, names[userID]), ids)
			if !equalStrings(got.items, ids) || len(got.unavailable) != 0 || m["serverTime"] != float64(at) {
				t.Fatalf("batch of %s at %d: %+v", userID, at, got)
			}
		}
	}
}

// TestTOTPBindings_StoredValueIsNotPlaintext 对应场景 “Stored value is not the plaintext”，并确认保存的是规范化后的 secret 且任何响应都不含密文。
func TestTOTPBindings_StoredValueIsNotPlaintext(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	for i, secret := range []string{"JBSWY3DPEHPK3PXP", "  jbsw y3dp ehpk 3pxp  ", "GEZDGNBVGY3TQOJQ===="} {
		m := env.createBinding(tok, githubPlatformID, fmt.Sprintf("plain-%d", i), secret)
		if _, ok := m["encryptedSecret"]; ok {
			t.Fatalf("create response contains encryptedSecret: %v", m)
		}
		stored, plain := env.storedSecret(m["id"])
		normalized, err := totp.NormalizeSecret(secret)
		if err != nil {
			t.Fatalf("NormalizeSecret(%q): %v", secret, err)
		}
		if !ciphertextPattern.MatchString(stored) || strings.Contains(stored, secret) || strings.Contains(stored, normalized) {
			t.Fatalf("stored = %q", stored)
		}
		if plain != normalized {
			t.Fatalf("decrypted %q, want %q", plain, normalized)
		}
		for _, target := range []string{"/api/user-platforms?limit=100", "/api/user-platforms?search=plain-"} {
			resp := env.do("GET", target, nil, bearer(tok)...)
			wantStatus(t, resp, http.StatusOK)
			if strings.Contains(string(resp.body), "encryptedSecret") || strings.Contains(string(resp.body), stored) {
				t.Fatalf("%s exposes the stored secret: %s", target, resp.body)
			}
		}
	}
}

// TestTOTPBindings_ReferenceSecret 对应场景 “Reference secret”。
func TestTOTPBindings_ReferenceSecret(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	id := env.createBinding(tok, githubPlatformID, "reference", "JBSWY3DPEHPK3PXP")["id"].(string)
	m := env.revealAt(env.access(adminID, "admin"), adminID, id, referenceTime)
	wantBodyField(t, m, `{"accountName":"reference","token":"324550","serverTime":1700000000000,"expiresAt":1700000010000}`)
}

// TestTOTPBindings_SecretDecoding 对应 “Stored secrets decode leniently” 的四个场景。
func TestTOTPBindings_SecretDecoding(t *testing.T) {
	env := newEnv(t, envOptions{})
	cases := []struct{ scenario, secret, code string }{
		{"Lowercase secret", "jbswy3dpehpk3pxp", "324550"},
		{"Unpadded and padded secrets agree", "JBSWY3DPEHPK3PXPJBSWY3DPEH", "619733"},
		{"Unpadded and padded secrets agree", "JBSWY3DPEHPK3PXPJBSWY3DPEH======", "619733"},
		{"Digit one read as the letter I", "JBSWY3DPEHPK3PX1", "582125"},
		{"Digit one read as the letter I", "JBSWY3DPEHPK3PXI", "582125"},
		{"Secret containing spaces", "JBSW Y3DP EHPK 3PXP", "324550"},
		{"Secret containing spaces", "JBSW-Y3DP-EHPK-3PXP", "324550"},
	}
	var ids []string
	for i, tc := range cases {
		enc, err := env.box.Encrypt(tc.secret)
		if err != nil {
			t.Fatalf("encrypt %q: %v", tc.secret, err)
		}
		id := fmt.Sprintf("cdecode%d", i)
		env.exec(`INSERT INTO "user_platforms" ("id", "userId", "platformId", "accountName", "encryptedSecret", "createdAt", "updatedAt") VALUES (?, ?, ?, ?, ?, 0, 0)`,
			id, adminID, githubPlatformID, fmt.Sprintf("decode-%d", i), enc)
		ids = append(ids, id)
	}
	tok := env.access(adminID, "admin")
	for i, id := range ids {
		if got := env.revealAt(tok, adminID, id, referenceTime)["token"]; got != cases[i].code {
			t.Errorf("%s (%q): token %v, want %s", cases[i].scenario, cases[i].secret, got, cases[i].code)
		}
	}
}

// TestTOTPBindings_SingleCodeRouteRemoved 确认已删除的单码路由对自己、他人与不存在的绑定都落到未知路由的 404，带不带 bearer 都一样。
func TestTOTPBindings_SingleCodeRouteRemoved(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	for _, id := range []string{adminOctocatID, aliceSlackBindingID, unknownID, bobUndecryptableID} {
		target := "/api/user-platforms/" + id + "/otp"
		wantError(t, env.do("POST", target, nil, bearer(tok)...), http.StatusNotFound, "Cannot POST /user-platforms/"+id+"/otp")
		wantError(t, env.do("POST", target, nil), http.StatusNotFound, "Cannot POST /user-platforms/"+id+"/otp")
	}
}

// TestTOTPBindings_BatchSeveralOwnBindings 对应场景 “Several own bindings”：时钟每次读取都前进 30 秒，响应只含按请求顺序的 id 与同一个 serverTime，不含任何验证码。
func TestTOTPBindings_BatchSeveralOwnBindings(t *testing.T) {
	env := newEnv(t, envOptions{})
	secrets := map[string]string{}
	var ids []string
	for _, b := range env.golden.LegacyBindings {
		if b.UserID == adminID && b.Decryptable {
			secrets[b.ID] = b.Secret
			ids = append(ids, b.ID)
		}
	}
	slices.Reverse(ids)
	ids[0], ids[len(ids)/2] = ids[len(ids)/2], ids[0]
	tok := env.access(adminID, "admin")
	env.clock.SetStep(30 * time.Second)
	resp := env.do("POST", "/api/user-platforms/otp/batch", map[string]any{"ids": ids}, bearer(tok)...)
	env.clock.SetStep(0)
	wantStatus(t, resp, http.StatusOK)
	m := resp.object(t)
	serverTime := int64(m["serverTime"].(float64))
	if int64(m["expiresAt"].(float64)) != (serverTime/30000+1)*30000 {
		t.Fatalf("expiresAt = %v for serverTime %d", m["expiresAt"], serverTime)
	}
	items := m["items"].([]any)
	if len(items) != len(ids) || len(m) != 4 || len(m["unavailable"].([]any)) != 0 {
		t.Fatalf("response = %s", resp.body)
	}
	distinct := map[string]bool{}
	for i, item := range items {
		it := item.(map[string]any)
		if it["id"] != ids[i] || len(it) != 1 {
			t.Fatalf("item %d = %v, want only id %s", i, it, ids[i])
		}
		code := totp.Code(secrets[ids[i]], time.UnixMilli(serverTime))
		if strings.Contains(string(resp.body), code) {
			t.Errorf("item %d (%s): body contains the code %s valid at serverTime", i, ids[i], code)
		}
		distinct[code] = true
	}
	if len(distinct) < 4 {
		t.Fatalf("fixture secrets produce only %d distinct codes", len(distinct))
	}
}

// batchResult 是批量验证码响应中的可用 id 与按原因标注的不可用 id，均按响应顺序。
type batchResult struct {
	items       []string
	unavailable []string
}

// postBatch 请求批量验证码，确认 200 与响应字段集合并返回 items 的 id、不可用项的 “id:reason” 以及解析后的响应体。
func (e *testEnv) postBatch(token string, ids []string) (batchResult, map[string]any) {
	e.t.Helper()
	resp := e.do("POST", "/api/user-platforms/otp/batch", map[string]any{"ids": ids}, bearer(token)...)
	wantStatus(e.t, resp, http.StatusOK)
	m := resp.object(e.t)
	if len(m) != 4 {
		e.t.Fatalf("response = %s", resp.body)
	}
	var got batchResult
	for _, item := range m["items"].([]any) {
		it := item.(map[string]any)
		if len(it) != 1 {
			e.t.Fatalf("item = %v, want only an id", it)
		}
		got.items = append(got.items, it["id"].(string))
	}
	for _, item := range m["unavailable"].([]any) {
		it := item.(map[string]any)
		if len(it) != 2 {
			e.t.Fatalf("unavailable item = %v", it)
		}
		got.unavailable = append(got.unavailable, it["id"].(string)+":"+it["reason"].(string))
	}
	return got, m
}

// TestTOTPBindings_BatchUnknownOrForeign 对应 “Generate codes in batch” 下的场景 “Any id unknown or foreign”：两者同为 not_found，响应与只请求自己绑定时的形状相同。
func TestTOTPBindings_BatchUnknownOrForeign(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	env.clock.Set(referenceTime)
	ids := []string{aliceSlackBindingID, adminOctocatID, unknownID, adminGoogleID}
	got, m := env.postBatch(tok, ids)
	want := batchResult{
		items:       []string{adminOctocatID, adminGoogleID},
		unavailable: []string{aliceSlackBindingID + ":not_found", unknownID + ":not_found"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("batch = %+v, want %+v", got, want)
	}
	if m["serverTime"] != float64(referenceTime.UnixMilli()) {
		t.Fatalf("serverTime = %v", m["serverTime"])
	}

	bob := env.access(bobID, "bob")
	for _, tc := range []struct {
		ids  []string
		want batchResult
	}{
		{[]string{unknownID, aliceSlackBindingID}, batchResult{unavailable: []string{unknownID + ":not_found", aliceSlackBindingID + ":not_found"}}},
		{[]string{adminOctocatID, bobUndecryptableID}, batchResult{unavailable: []string{adminOctocatID + ":not_found", bobUndecryptableID + ":undecryptable"}}},
	} {
		got, m := env.postBatch(bob, tc.ids)
		if !reflect.DeepEqual(got, tc.want) || len(m["items"].([]any)) != 0 {
			t.Errorf("bob %v: %+v, want %+v", tc.ids, got, tc.want)
		}
	}
	if logs := env.logs.String(); strings.Contains(logs, adminOctocatID) || strings.Contains(logs, unknownID) || strings.Contains(logs, aliceSlackBindingID) {
		t.Fatalf("not_found ids are logged: %s", logs)
	}
}

// TestTOTPBindings_BatchSecretThatDoesNotDecrypt 对应 “Generate codes in batch” 下的场景 “Secret that does not decrypt”：该 id 标为 undecryptable 并以 warning 级别记录绑定 id，其余 id 仍有验证码。
func TestTOTPBindings_BatchSecretThatDoesNotDecrypt(t *testing.T) {
	env := newEnv(t, envOptions{})
	bob := env.access(bobID, "bob")
	enc, err := env.box.Encrypt("JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	env.exec(`INSERT INTO "user_platforms" ("id", "userId", "platformId", "accountName", "encryptedSecret", "createdAt", "updatedAt") VALUES ('cgarbage', ?, ?, 'garbage', 'not-a-ciphertext', 0, 0)`, bobID, githubPlatformID)
	env.exec(`INSERT INTO "user_platforms" ("id", "userId", "platformId", "accountName", "encryptedSecret", "createdAt", "updatedAt") VALUES ('cbobgood', ?, ?, 'good', ?, 0, 0)`, bobID, githubPlatformID, enc)
	env.clock.Set(referenceTime)
	got, m := env.postBatch(bob, []string{"cgarbage", "cbobgood", bobUndecryptableID})
	want := batchResult{
		items:       []string{"cbobgood"},
		unavailable: []string{"cgarbage:undecryptable", bobUndecryptableID + ":undecryptable"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("batch = %+v, want %+v", got, want)
	}
	if strings.Contains(string(mustJSON(t, m)), "324550") {
		t.Fatalf("batch carries the code: %v", m)
	}
	logs := env.logs.String()
	for _, id := range []string{"cgarbage", bobUndecryptableID} {
		if !regexp.MustCompile(`level=WARN msg="binding secret cannot be decrypted" binding_id=` + id + ` `).MatchString(logs) {
			t.Errorf("no warning for %s in logs: %s", id, logs)
		}
	}
	if strings.Contains(logs, "cbobgood") || strings.Contains(logs, "level=ERROR") || strings.Contains(logs, env.golden.Config.EncryptionKey) {
		t.Fatalf("logs = %s", logs)
	}
}

// TestTOTPBindings_BatchInvalidIDList 对应场景 “Invalid id list”：录制中的每个校验分支逐字相同，另含未录制的组合。
func TestTOTPBindings_BatchInvalidIDList(t *testing.T) {
	env := newEnv(t, envOptions{})
	cf := loadContract(t)
	tok := env.access(adminID, "admin")
	for _, name := range []string{
		"batch-missing-ids", "batch-empty-array", "batch-201-ids", "batch-duplicate-ids", "batch-non-string-item",
		"batch-empty-string-item", "batch-extra-field", "batch-ids-not-array", "batch-empty-object", "batch-no-body",
	} {
		ex := cf.find(t, name)
		var body any
		if ex.Request.Body != nil {
			body = rawBody{"application/json", string(ex.Request.Body)}
		}
		resp := env.do("POST", "/api/user-platforms/otp/batch", body, bearer(tok)...)
		if resp.status != ex.Response.Status || string(resp.body) != ex.Response.RawBody {
			t.Errorf("%s: %d %s, want %d %s", name, resp.status, resp.body, ex.Response.Status, ex.Response.RawBody)
		}
	}
	all := []string{
		"each value in ids should not be empty", "each value in ids must be a string", "All ids's elements must be unique",
		"ids must contain no more than 200 elements", "ids should not be empty", "ids must be an array",
	}
	cases := []struct {
		body string
		want []string
	}{
		{`{"ids":null}`, all},
		{`{"ids":5}`, all[1:]},
		{`{"ids":""}`, []string{all[0], all[2], all[3], all[4], all[5]}},
		{`{"ids":{}}`, all[1:]},
		{`{"ids":[null]}`, all[:2]},
		{`{"ids":[["a"]]}`, all[1:2]},
		{`{"ids":[1,1.0]}`, all[1:3]},
		{`{"ids":[0,-0]}`, all[1:3]},
		{`{"ids":[{},{}]}`, all[1:2]},
		{`{"ids":[true,"true"]}`, all[1:2]},
		{`{"b":1,"ids":["x"],"a":2,"7":3}`, []string{"property 7 should not exist", "property b should not exist", "property a should not exist"}},
		{`{"ids":["x","x",""],"z":0}`, []string{"property z should not exist", all[0], all[2]}},
		{`[]`, all},
		{`["x"]`, all},
	}
	for _, tc := range cases {
		resp := env.do("POST", "/api/user-platforms/otp/batch", rawBody{"application/json", tc.body}, bearer(tok)...)
		wantValidation(t, resp, tc.want...)
	}
	ids := make([]string, 200)
	for i := range ids {
		ids[i] = fmt.Sprintf("id-%d", i)
	}
	got, m := env.postBatch(tok, ids)
	if len(got.items) != 0 || len(got.unavailable) != len(ids) || got.unavailable[199] != "id-199:not_found" || len(m["items"].([]any)) != 0 {
		t.Fatalf("200 unknown ids: %+v", got)
	}
	wantError(t, env.do("POST", "/api/user-platforms/otp/batch", rawBody{"text/plain", `{"ids":["x"]}`}, bearer(tok)...),
		http.StatusUnsupportedMediaType, unsupportedMediaTypeMessage)
	wantValidation(t, env.do("POST", "/api/user-platforms/otp/batch", rawBody{"text/plain", ""}, bearer(tok)...), all...)
}

// TestTOTPBindings_TextCreatedAtIsReturned 确认以文本保存的时间戳能正常读出并按统一格式返回。
func TestTOTPBindings_TextCreatedAtIsReturned(t *testing.T) {
	env := newEnv(t, envOptions{})
	env.exec(`INSERT INTO "platforms" ("id", "name", "createdAt", "updatedAt") VALUES ('ctextplatform', 'TextTime', '2025-11-20 09:05:34', '2025-11-20T09:05:34.5Z')`)
	env.exec(`INSERT INTO "user_platforms" ("id", "userId", "platformId", "accountName", "encryptedSecret", "createdAt", "updatedAt") VALUES ('ctextbinding', ?, 'ctextplatform', 'text-time', 'x:y:z', '2025-11-20 09:05:34', 1763629534111)`, adminID)
	tok := env.access(adminID, "admin")
	_, _, _, data := env.listBindings(tok, "?search=text-time")
	if len(data) != 1 {
		t.Fatalf("data = %v", data)
	}
	wantBodyField(t, data[0], `{"id":"ctextbinding","userId":"`+adminID+`","platformId":"ctextplatform",`+
		`"createdAt":"2025-11-20T09:05:34.000Z","updatedAt":"2025-11-20T09:05:34.111Z",`+
		`"platform":{"id":"ctextplatform","name":"TextTime","createdAt":"2025-11-20T09:05:34.000Z","updatedAt":"2025-11-20T09:05:34.500Z"}}`)
	resp := env.do("GET", "/api/platforms/ctextplatform", nil, bearer(tok)...)
	wantBody(t, resp, `{"id":"ctextplatform","name":"TextTime","createdAt":"2025-11-20T09:05:34.000Z","updatedAt":"2025-11-20T09:05:34.500Z"}`)
}

// patchBinding 以 token 对绑定 id 发送 PATCH 请求。
func (e *testEnv) patchBinding(token, id string, body any) *response {
	e.t.Helper()
	return e.do("PATCH", "/api/user-platforms/"+id, body, bearer(token)...)
}

// codeAt 返回 admin 的绑定在给定时刻 reveal 出的验证码。
func (e *testEnv) codeAt(token, id string, at time.Time) string {
	e.t.Helper()
	return e.revealAt(token, adminID, id, at)["token"].(string)
}

// TestTOTPBindings_UpdateRename 对应场景 “Rename the account”。
func TestTOTPBindings_UpdateRename(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	created := env.createBinding(tok, githubPlatformID, "before-rename", "JBSWY3DPEHPK3PXP")
	id := created["id"].(string)
	env.clock.Advance(time.Minute)
	resp := env.patchBinding(tok, id, map[string]any{"accountName": "after-rename"})
	wantStatus(t, resp, http.StatusOK)
	m := resp.object(t)
	if _, ok := m["accountName"]; ok || m["id"] != id || m["userId"] != adminID || m["platformId"] != githubPlatformID ||
		m["createdAt"] != created["createdAt"] || m["updatedAt"] == created["updatedAt"] {
		t.Fatalf("binding = %s", resp.body)
	}
	if got := env.revealAt(tok, adminID, id, env.clock.now)["accountName"]; got != "after-rename" {
		t.Fatalf("revealed account name = %v, want after-rename", got)
	}
	if _, ok := m["encryptedSecret"]; ok {
		t.Fatalf("response exposes encryptedSecret: %s", resp.body)
	}
	before, _ := time.Parse(time.RFC3339Nano, created["updatedAt"].(string))
	after, _ := time.Parse(time.RFC3339Nano, m["updatedAt"].(string))
	if !after.After(before) {
		t.Fatalf("updatedAt %v is not later than %v", m["updatedAt"], created["updatedAt"])
	}
	wantBodyField(t, m["platform"], `{"id":"`+githubPlatformID+`","name":"GitHub","createdAt":"2026-12-02T15:04:13.214Z","updatedAt":"2026-12-02T15:04:13.214Z"}`)
	if n := env.count(`SELECT count(*) FROM "user_platforms" WHERE "id" = ? AND "accountName" = 'after-rename'`, id); n != 1 {
		t.Fatal("rename not stored")
	}
}

// TestTOTPBindings_UpdateMove 对应场景 “Move to another platform”。
func TestTOTPBindings_UpdateMove(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	resp := env.patchBinding(tok, adminOctocatID, map[string]any{"platformId": googlePlatformID})
	wantStatus(t, resp, http.StatusOK)
	m := resp.object(t)
	if _, ok := m["accountName"]; ok || m["id"] != adminOctocatID || m["platformId"] != googlePlatformID || env.storedAccountName(adminOctocatID) != "octocat" {
		t.Fatalf("binding = %s", resp.body)
	}
	if p := m["platform"].(map[string]any); p["id"] != googlePlatformID || p["name"] != "Google" {
		t.Fatalf("platform = %v", p)
	}
	if n := env.count(`SELECT count(*) FROM "user_platforms" WHERE "id" = ? AND "platformId" = ?`, adminOctocatID, googlePlatformID); n != 1 {
		t.Fatal("move not stored")
	}
}

// TestTOTPBindings_UpdateKeepsCodes 对应场景 “Codes are unchanged”。
func TestTOTPBindings_UpdateKeepsCodes(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	want := env.codeAt(tok, adminOctocatID, referenceTime)
	stored, _ := env.storedSecret(adminOctocatID)
	wantStatus(t, env.patchBinding(tok, adminOctocatID, map[string]any{"platformId": googlePlatformID, "accountName": "renamed-octocat"}), http.StatusOK)
	if got := env.codeAt(tok, adminOctocatID, referenceTime); got != want {
		t.Fatalf("code after update = %s, want %s", got, want)
	}
	if after, _ := env.storedSecret(adminOctocatID); after != stored {
		t.Fatal("stored secret changed")
	}
}

// TestTOTPBindings_UpdateEmptyBody 对应场景 “Empty body”。
func TestTOTPBindings_UpdateEmptyBody(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	before := env.snapshot("user_platforms")
	var listed any
	_, _, _, data := env.listBindings(tok, "?limit=100")
	for _, d := range data {
		if d.(map[string]any)["id"] == adminOctocatID {
			listed = d
		}
	}
	env.clock.Advance(time.Minute)
	resp := env.patchBinding(tok, adminOctocatID, map[string]any{})
	wantStatus(t, resp, http.StatusOK)
	wantBodyField(t, resp.object(t), string(mustJSON(t, listed)))
	resp = env.patchBinding(tok, adminOctocatID, nil)
	wantStatus(t, resp, http.StatusOK)
	wantBodyField(t, resp.object(t), string(mustJSON(t, listed)))
	if after := env.snapshot("user_platforms"); after != before {
		t.Fatalf("bindings changed")
	}
}

// mustJSON 把值编码为 JSON。
func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestTOTPBindings_UpdateNonString 对应场景 “Non-string field”。
func TestTOTPBindings_UpdateNonString(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	before := env.snapshot("user_platforms")
	wantValidation(t, env.patchBinding(tok, adminOctocatID, map[string]any{"accountName": 5}), "Account name must be a string")
	wantValidation(t, env.patchBinding(tok, adminOctocatID, map[string]any{"platformId": true}), "Platform ID must be a string")
	wantValidation(t, env.patchBinding(tok, adminOctocatID, map[string]any{"accountName": nil, "platformId": googlePlatformID}), "Account name must be a string")
	wantValidation(t, env.patchBinding(tok, adminOctocatID, map[string]any{"accountName": []any{}, "platformId": 1}),
		"Platform ID must be a string", "Account name must be a string")
	if after := env.snapshot("user_platforms"); after != before {
		t.Fatal("a rejected update changed the bindings")
	}
}

// TestTOTPBindings_UpdateUnknownPlatform 对应 “Binding updates are validated” 下的场景 “Unknown platform”。
func TestTOTPBindings_UpdateUnknownPlatform(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	before := env.snapshot("user_platforms")
	wantError(t, env.patchBinding(tok, adminOctocatID, map[string]any{"platformId": unknownID, "accountName": "x"}),
		http.StatusNotFound, "Platform not found")
	if after := env.snapshot("user_platforms"); after != before {
		t.Fatal("a rejected update changed the bindings")
	}
}

// TestTOTPBindings_UpdateOtherUsers 对应场景 “Another user's binding”。
func TestTOTPBindings_UpdateOtherUsers(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	before := env.snapshot("user_platforms")
	wantError(t, env.patchBinding(tok, aliceSlackBindingID, map[string]any{"accountName": "stolen"}), http.StatusForbidden, "Forbidden")
	wantError(t, env.patchBinding(tok, aliceSlackBindingID, map[string]any{}), http.StatusForbidden, "Forbidden")
	if after := env.snapshot("user_platforms"); after != before {
		t.Fatal("a rejected update changed the bindings")
	}
}

// TestTOTPBindings_UpdateUnknownBinding 对应 “Binding updates are validated” 下的场景 “Unknown binding”。
func TestTOTPBindings_UpdateUnknownBinding(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	before := env.snapshot("user_platforms")
	wantError(t, env.patchBinding(tok, unknownID, map[string]any{"accountName": "x"}), http.StatusNotFound, "User platform not found")
	wantError(t, env.patchBinding(tok, unknownID, map[string]any{}), http.StatusNotFound, "User platform not found")
	if after := env.snapshot("user_platforms"); after != before {
		t.Fatal("a rejected update changed the bindings")
	}
}

// TestTOTPBindings_UpdateClash 对应场景 “Clash with another own binding”。
func TestTOTPBindings_UpdateClash(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	env.createBinding(tok, githubPlatformID, "alice", "JBSWY3DPEHPK3PXP")
	bob := env.createBinding(tok, githubPlatformID, "bob", "GEZDGNBVGY3TQOJQ")["id"].(string)
	env.createBinding(tok, googlePlatformID, "bob", "GEZDGNBVGY3TQOJQ")
	before := env.snapshot("user_platforms")
	wantError(t, env.patchBinding(tok, bob, map[string]any{"accountName": "alice"}), http.StatusConflict, "User platform already exists")
	wantError(t, env.patchBinding(tok, bob, map[string]any{"platformId": googlePlatformID}), http.StatusConflict, "User platform already exists")
	if after := env.snapshot("user_platforms"); after != before {
		t.Fatal("a rejected update changed the bindings")
	}
	if n := env.count(`SELECT count(*) FROM "user_platforms" WHERE "id" = ? AND "accountName" = 'bob' AND "platformId" = ?`, bob, githubPlatformID); n != 1 {
		t.Fatal("second binding is no longer GitHub / bob")
	}
	env.createBinding(env.access(aliceID, "alice"), githubPlatformID, "carol", "JBSWY3DPEHPK3PXP")
	wantStatus(t, env.patchBinding(tok, bob, map[string]any{"accountName": "carol"}), http.StatusOK)
}

// TestTOTPBindings_UpdateUnchangedValues 对应场景 “Unchanged values are not a clash”。
func TestTOTPBindings_UpdateUnchangedValues(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	resp := env.patchBinding(tok, adminOctocatID, map[string]any{"accountName": "octocat", "platformId": githubPlatformID})
	wantStatus(t, resp, http.StatusOK)
	if m := resp.object(t); m["accountName"] != nil || m["platformId"] != githubPlatformID || env.storedAccountName(adminOctocatID) != "octocat" {
		t.Fatalf("binding = %s", resp.body)
	}
	wantStatus(t, env.patchBinding(tok, adminOctocatID, map[string]any{"accountName": "octocat"}), http.StatusOK)
}

// TestTOTPBindings_UpdateIgnoresSecret 对应场景 “Secret field is ignored”。
func TestTOTPBindings_UpdateIgnoresSecret(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	want := env.codeAt(tok, adminOctocatID, referenceTime)
	stored, _ := env.storedSecret(adminOctocatID)
	for _, body := range []map[string]any{
		{"secret": "GEZDGNBVGY3TQOJQ"},
		{"secret": "GEZDGNBVGY3TQOJQ", "accountName": "octocat-renamed"},
		{"secret": 5, "encryptedSecret": "a:b:c"},
	} {
		wantStatus(t, env.patchBinding(tok, adminOctocatID, body), http.StatusOK)
		if after, _ := env.storedSecret(adminOctocatID); after != stored {
			t.Fatalf("%v: stored secret changed", body)
		}
		if got := env.codeAt(tok, adminOctocatID, referenceTime); got != want {
			t.Fatalf("%v: code = %s, want %s", body, got, want)
		}
	}
}
