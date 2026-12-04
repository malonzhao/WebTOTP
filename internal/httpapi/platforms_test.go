package httpapi

import (
	"net/http"
	"slices"
	"testing"
	"time"
)

// legacyPlatformOrder 是 legacy.db 中 12 个平台按创建时间从新到旧（并列时按插入顺序）的名称。
var legacyPlatformOrder = []string{
	"Slack", "snake_case", "50%_off", "Cloudflare", "Bitbucket", "Discord", "AWS", "GitLab",
	"Google", "Microsoft", "GitHub", "Facebook",
}

// platformNames 取出平台列表响应中的名称。
func platformNames(t *testing.T, r *response) ([]string, float64) {
	t.Helper()
	m := r.object(t)
	var names []string
	for _, p := range m["platforms"].([]any) {
		names = append(names, p.(map[string]any)["name"].(string))
	}
	return names, m["total"].(float64)
}

// equalStrings 判断两个字符串切片相同。
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestPlatformCatalog_CreatedByOneUserVisibleToAnother 对应场景 “Platform created by one user is visible to another”。
func TestPlatformCatalog_CreatedByOneUserVisibleToAnother(t *testing.T) {
	env := newEnv(t, envOptions{})
	wantStatus(t, env.do("POST", "/api/platforms", map[string]any{"name": "Alice Platform"}, bearer(env.access(aliceID, "alice"))...),
		http.StatusCreated)
	names, total := platformNames(t, env.do("GET", "/api/platforms?limit=100", nil, bearer(env.access(adminID, "admin"))...))
	if total != legacyPlatformCount+1 || names[0] != "Alice Platform" {
		t.Fatalf("admin sees %v (total %v)", names, total)
	}
}

// TestPlatformCatalog_DefaultPage 对应场景 “Default page”。
func TestPlatformCatalog_DefaultPage(t *testing.T) {
	env := newEnv(t, envOptions{})
	names, total := platformNames(t, env.do("GET", "/api/platforms", nil, bearer(env.access(adminID, "admin"))...))
	if total != 12 || !equalStrings(names, legacyPlatformOrder[:10]) {
		t.Fatalf("default page = %v (total %v)", names, total)
	}
}

// TestPlatformCatalog_LaterPage 对应场景 “Later page”。
func TestPlatformCatalog_LaterPage(t *testing.T) {
	env := newEnv(t, envOptions{})
	names, total := platformNames(t, env.do("GET", "/api/platforms?page=2&limit=10", nil, bearer(env.access(adminID, "admin"))...))
	if total != 12 || !equalStrings(names, legacyPlatformOrder[10:]) {
		t.Fatalf("page 2 = %v (total %v)", names, total)
	}
	names, _ = platformNames(t, env.do("GET", "/api/platforms?page=3&limit=5", nil, bearer(env.access(adminID, "admin"))...))
	if !equalStrings(names, legacyPlatformOrder[10:]) {
		t.Fatalf("page 3 of 5 = %v", names)
	}
}

// TestPlatformCatalog_PageBeyondEnd 对应场景 “Page beyond the end”。
func TestPlatformCatalog_PageBeyondEnd(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	wantBody(t, env.do("GET", "/api/platforms?page=99", nil, bearer(tok)...), `{"platforms":[],"total":12}`)
	wantBody(t, env.do("GET", "/api/platforms?page=3&limit=10", nil, bearer(tok)...), `{"platforms":[],"total":12}`)
}

// TestPlatformCatalog_ReadExisting 对应 “Read one platform” 下的场景 “Existing platform”。
func TestPlatformCatalog_ReadExisting(t *testing.T) {
	env := newEnv(t, envOptions{})
	resp := env.do("GET", "/api/platforms/"+githubPlatformID, nil, bearer(env.access(adminID, "admin"))...)
	wantStatus(t, resp, http.StatusOK)
	if string(resp.body) != `{"id":"`+githubPlatformID+`","name":"GitHub","createdAt":"2026-12-02T15:04:13.214Z","updatedAt":"2026-12-02T15:04:13.214Z"}` {
		t.Fatalf("body = %s", resp.body)
	}
}

// TestPlatformCatalog_ReadUnknown 对应 “Read one platform” 下的场景 “Unknown platform”。
func TestPlatformCatalog_ReadUnknown(t *testing.T) {
	env := newEnv(t, envOptions{})
	wantError(t, env.do("GET", "/api/platforms/"+unknownID, nil, bearer(env.access(adminID, "admin"))...),
		http.StatusNotFound, "Platform not found")
}

// TestPlatformCatalog_CreateNewName 对应场景 “New name”，空串与多余字段也被接受。
func TestPlatformCatalog_CreateNewName(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	resp := env.do("POST", "/api/platforms", map[string]any{"name": "Notion"}, bearer(tok)...)
	wantStatus(t, resp, http.StatusCreated)
	m := resp.object(t)
	if m["name"] != "Notion" || m["createdAt"] != "2026-12-02T15:04:22.039Z" || m["updatedAt"] != m["createdAt"] {
		t.Fatalf("created = %s", resp.body)
	}
	if id, _ := m["id"].(string); len(id) != 25 || id[0] != 'c' {
		t.Fatalf("id = %v", m["id"])
	}
	got := env.do("GET", "/api/platforms/"+m["id"].(string), nil, bearer(tok)...)
	if string(got.body) != string(resp.body) {
		t.Fatalf("read back %s, created %s", got.body, resp.body)
	}
	wantStatus(t, env.do("POST", "/api/platforms", map[string]any{"name": ""}, bearer(tok)...), http.StatusCreated)
	wantStatus(t, env.do("POST", "/api/platforms", map[string]any{"name": "Zoom", "extra": true}, bearer(tok)...), http.StatusCreated)
	if n := env.count(`SELECT count(*) FROM "platforms"`); n != legacyPlatformCount+3 {
		t.Fatalf("platforms = %d", n)
	}
}

// TestPlatformCatalog_CreateDuplicateName 对应场景 “Duplicate name”。
func TestPlatformCatalog_CreateDuplicateName(t *testing.T) {
	env := newEnv(t, envOptions{})
	before := env.snapshot("platforms")
	wantError(t, env.do("POST", "/api/platforms", map[string]any{"name": "GitHub"}, bearer(env.access(adminID, "admin"))...),
		http.StatusConflict, "Platform already exists")
	if after := env.snapshot("platforms"); after != before {
		t.Fatalf("platforms changed")
	}
}

// TestPlatformCatalog_CreateValidation 确认创建平台时 name 缺失或类型不对返回 400 且不改库。
func TestPlatformCatalog_CreateValidation(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	before := env.snapshot("platforms")
	for _, body := range []any{map[string]any{}, map[string]any{"name": 42}, map[string]any{"name": nil}, nil} {
		wantValidation(t, env.do("POST", "/api/platforms", body, bearer(tok)...), "Platform name must be a string")
	}
	if after := env.snapshot("platforms"); after != before {
		t.Fatalf("platforms changed")
	}
}

// TestPlatformCatalog_RenameUnusedName 对应场景 “Rename to an unused name”，并覆盖改成自己当前名字与多余字段。
func TestPlatformCatalog_RenameUnusedName(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	env.clock.Advance(time.Second)
	resp := env.do("PUT", "/api/platforms/"+githubPlatformID, map[string]any{"name": "GitHub Enterprise"}, bearer(tok)...)
	wantBody(t, resp, `{"id":"`+githubPlatformID+`","name":"GitHub Enterprise","createdAt":"2026-12-02T15:04:13.214Z","updatedAt":"2026-12-02T15:04:23.039Z"}`)
	env.clock.Advance(time.Second)
	resp = env.do("PUT", "/api/platforms/"+githubPlatformID, map[string]any{"name": "GitHub Enterprise"}, bearer(tok)...)
	if got := resp.object(t)["updatedAt"]; got != "2026-12-02T15:04:24.039Z" {
		t.Fatalf("renaming to the current name: updatedAt = %v", got)
	}
	resp = env.do("PUT", "/api/platforms/"+githubPlatformID, map[string]any{"name": "GH", "extra": true}, bearer(tok)...)
	if got := resp.object(t)["name"]; got != "GH" {
		t.Fatalf("rename with an extra field: name = %v", got)
	}
}

// TestPlatformCatalog_RenameWithoutName 确认未提供 name 时不写库、返回当前平台，name 为 null 或非字符串时返回 400。
func TestPlatformCatalog_RenameWithoutName(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	before := env.snapshot("platforms")
	want := `{"id":"` + githubPlatformID + `","name":"GitHub","createdAt":"2026-12-02T15:04:13.214Z","updatedAt":"2026-12-02T15:04:13.214Z"}`
	for _, body := range []any{map[string]any{}, map[string]any{"other": 1}, nil, []any{}} {
		resp := env.do("PUT", "/api/platforms/"+githubPlatformID, body, bearer(tok)...)
		if resp.status != http.StatusOK || string(resp.body) != want {
			t.Fatalf("body %v: %d %s", body, resp.status, resp.body)
		}
	}
	for _, body := range []any{map[string]any{"name": nil}, map[string]any{"name": 42}, map[string]any{"name": []any{}}} {
		wantValidation(t, env.do("PUT", "/api/platforms/"+githubPlatformID, body, bearer(tok)...), "Platform name must be a string")
	}
	wantValidation(t, env.do("PUT", "/api/platforms/"+unknownID, map[string]any{"name": nil}, bearer(tok)...), "Platform name must be a string")
	wantError(t, env.do("PUT", "/api/platforms/"+unknownID, map[string]any{}, bearer(tok)...), http.StatusNotFound, "Platform not found")
	if after := env.snapshot("platforms"); after != before {
		t.Fatalf("platforms changed")
	}
}

// TestPlatformCatalog_RenameToTakenName 对应场景 “Rename to a name another platform has”。
func TestPlatformCatalog_RenameToTakenName(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	before := env.snapshot("platforms")
	wantError(t, env.do("PUT", "/api/platforms/"+githubPlatformID, map[string]any{"name": "Google"}, bearer(tok)...),
		http.StatusConflict, "Platform already exists")
	if after := env.snapshot("platforms"); after != before {
		t.Fatalf("platforms changed")
	}
	wantStatus(t, env.do("POST", "/api/platforms", map[string]any{"name": ""}, bearer(tok)...), http.StatusCreated)
	wantError(t, env.do("PUT", "/api/platforms/"+githubPlatformID, map[string]any{"name": ""}, bearer(tok)...),
		http.StatusConflict, "Platform already exists")
}

// TestPlatformCatalog_RenameUnknown 对应 “Rename platform” 下的场景 “Unknown platform”。
func TestPlatformCatalog_RenameUnknown(t *testing.T) {
	env := newEnv(t, envOptions{})
	wantError(t, env.do("PUT", "/api/platforms/"+unknownID, map[string]any{"name": "Whatever"}, bearer(env.access(adminID, "admin"))...),
		http.StatusNotFound, "Platform not found")
}

// TestPlatformCatalog_DeleteWithBindings 对应场景 “Delete a platform that has bindings” 与 data-persistence 的 “No orphaned bindings”，含只被另一用户绑定的平台。
func TestPlatformCatalog_DeleteWithBindings(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	users := env.count(`SELECT count(DISTINCT "userId") FROM "user_platforms" WHERE "platformId" = ?`, bitbucketPlatformID)
	if users < 2 {
		t.Fatalf("fixture: Bitbucket has bindings of %d users", users)
	}
	before := env.snapshotAll()
	wantError(t, env.do("DELETE", "/api/platforms/"+bitbucketPlatformID, nil, bearer(tok)...),
		http.StatusConflict, "Platform is in use by one or more accounts")
	if after := env.snapshotAll(); after != before {
		t.Fatalf("a refused deletion changed stored data")
	}
	wantStatus(t, env.do("GET", "/api/platforms/"+bitbucketPlatformID, nil, bearer(tok)...), http.StatusOK)
	m := env.do("GET", "/api/user-platforms?limit=100", nil, bearer(env.access(aliceID, "alice"))...).object(t)
	found := false
	for _, b := range m["data"].([]any) {
		found = found || b.(map[string]any)["platformId"] == bitbucketPlatformID
	}
	if !found {
		t.Fatalf("alice no longer lists her binding on the platform")
	}

	alice := env.access(aliceID, "alice")
	created := env.do("POST", "/api/platforms", map[string]any{"name": "Alice Only"}, bearer(alice)...)
	wantStatus(t, created, http.StatusCreated)
	aliceOnly := created.object(t)["id"].(string)
	env.createBinding(alice, aliceOnly, "alice-only", "JBSWY3DPEHPK3PXP")
	before = env.snapshotAll()
	wantError(t, env.do("DELETE", "/api/platforms/"+aliceOnly, nil, bearer(tok)...),
		http.StatusConflict, "Platform is in use by one or more accounts")
	if after := env.snapshotAll(); after != before {
		t.Fatalf("refusing to delete a platform bound only by another user changed stored data")
	}
	if n := env.count(`SELECT count(*) FROM "user_platforms" b LEFT JOIN "platforms" p ON p."id" = b."platformId" WHERE p."id" IS NULL`); n != 0 {
		t.Fatalf("%d orphaned bindings", n)
	}
}

// TestPlatformCatalog_DeleteUnused 对应场景 “Delete an unused platform”。
func TestPlatformCatalog_DeleteUnused(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	created := env.do("POST", "/api/platforms", map[string]any{"name": "Unused"}, bearer(env.access(aliceID, "alice"))...)
	wantStatus(t, created, http.StatusCreated)
	id := created.object(t)["id"].(string)
	resp := env.do("DELETE", "/api/platforms/"+id, nil, bearer(tok)...)
	wantStatus(t, resp, http.StatusNoContent)
	if len(resp.body) != 0 || resp.header.Get("Content-Type") != "" {
		t.Fatalf("204 has a body: %q %v", resp.body, resp.header)
	}
	names, total := platformNames(t, env.do("GET", "/api/platforms?limit=100", nil, bearer(tok)...))
	if total != legacyPlatformCount || slices.Contains(names, "Unused") {
		t.Fatalf("platforms after deletion = %v (total %v)", names, total)
	}
	wantError(t, env.do("GET", "/api/platforms/"+id, nil, bearer(tok)...), http.StatusNotFound, "Platform not found")
}

// TestPlatformCatalog_DeleteUnknown 对应 “Delete a platform that no binding uses” 下的场景 “Unknown platform”。
func TestPlatformCatalog_DeleteUnknown(t *testing.T) {
	env := newEnv(t, envOptions{})
	before := env.snapshotAll()
	wantError(t, env.do("DELETE", "/api/platforms/"+unknownID, nil, bearer(env.access(adminID, "admin"))...),
		http.StatusNotFound, "Platform not found")
	if after := env.snapshotAll(); after != before {
		t.Fatalf("stored data changed")
	}
}
