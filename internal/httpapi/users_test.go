package httpapi

import (
	"net/http"
	"testing"
)

// TestUserAccount_ProfileOfSignedInUser 对应场景 “Profile of the signed-in user”。
func TestUserAccount_ProfileOfSignedInUser(t *testing.T) {
	env := newEnv(t, envOptions{})
	resp := env.do("GET", "/api/users/profile", nil, bearer(env.access(aliceID, "alice"))...)
	wantStatus(t, resp, http.StatusOK)
	wantBody(t, resp, `{"id":"`+aliceID+`","username":"alice","isActive":true,"createdAt":"2026-12-02T15:04:13.548Z","updatedAt":"2026-12-02T15:04:15.501Z"}`)
}

// TestUserAccount_ProfileHidesSecrets 对应场景 “Secrets are not exposed”。
func TestUserAccount_ProfileHidesSecrets(t *testing.T) {
	env := newEnv(t, envOptions{})
	access, _ := env.login("admin", "admin123")
	m := env.do("GET", "/api/users/profile", nil, bearer(access)...).object(t)
	for _, k := range []string{"password", "refreshToken"} {
		if _, ok := m[k]; ok {
			t.Fatalf("profile exposes %s", k)
		}
	}
	if len(m) != 5 {
		t.Fatalf("profile keys = %v", m)
	}
}

// TestUserAccount_PasswordSuccessfulChange 对应 “Change password” 下的场景 “Successful change”。
func TestUserAccount_PasswordSuccessfulChange(t *testing.T) {
	env := newEnv(t, envOptions{})
	access, refresh := env.login("alice", "alice-pass-1")
	resp := env.do("PATCH", "/api/users/password",
		map[string]any{"currentPassword": "alice-pass-1", "newPassword": "new-secret", "confirmPassword": "new-secret"}, bearer(access)...)
	wantBody(t, resp, `{"message":"Password updated successfully"}`)
	if stored := env.storedRefreshToken(aliceID); stored == nil || *stored != refresh {
		t.Fatalf("password change touched the refresh token")
	}
	env.login("alice", "new-secret")
	wantError(t, env.do("POST", "/api/auth/login", map[string]any{"username": "alice", "password": "alice-pass-1"}),
		http.StatusUnauthorized, "Invalid username or password")
}

// TestUserAccount_PasswordConfirmationMismatch 对应场景 “Confirmation does not match”。
func TestUserAccount_PasswordConfirmationMismatch(t *testing.T) {
	env := newEnv(t, envOptions{})
	before := env.snapshot("users")
	resp := env.do("PATCH", "/api/users/password",
		map[string]any{"currentPassword": "alice-pass-1", "newPassword": "weakpassword", "confirmPassword": "weakpassword2"},
		bearer(env.access(aliceID, "alice"))...)
	wantError(t, resp, http.StatusBadRequest, "Password is too weak")
	resp = env.do("PATCH", "/api/users/password",
		map[string]any{"currentPassword": "wrong", "newPassword": "a", "confirmPassword": "b"},
		bearer(env.access(aliceID, "alice"))...)
	wantError(t, resp, http.StatusBadRequest, "Password is too weak")
	if after := env.snapshot("users"); after != before {
		t.Fatalf("stored users changed")
	}
}

// TestUserAccount_PasswordWrongCurrent 对应场景 “Wrong current password”。
func TestUserAccount_PasswordWrongCurrent(t *testing.T) {
	env := newEnv(t, envOptions{})
	before := env.snapshot("users")
	tok := env.access(aliceID, "alice")
	wantError(t, env.do("PATCH", "/api/users/password",
		map[string]any{"currentPassword": "wrong-pass", "newPassword": "weakpassword", "confirmPassword": "weakpassword"}, bearer(tok)...),
		http.StatusUnauthorized, "Invalid current password")
	wantError(t, env.do("PATCH", "/api/users/password",
		map[string]any{"currentPassword": "", "newPassword": "", "confirmPassword": ""}, bearer(tok)...),
		http.StatusUnauthorized, "Invalid current password")
	if after := env.snapshot("users"); after != before {
		t.Fatalf("stored users changed")
	}
}

// TestUserAccount_PasswordSameAsCurrent 对应场景 “New password equals current password”。
func TestUserAccount_PasswordSameAsCurrent(t *testing.T) {
	env := newEnv(t, envOptions{})
	before := env.snapshot("users")
	wantError(t, env.do("PATCH", "/api/users/password",
		map[string]any{"currentPassword": "alice-pass-1", "newPassword": "alice-pass-1", "confirmPassword": "alice-pass-1"},
		bearer(env.access(aliceID, "alice"))...),
		http.StatusBadRequest, "Password is too weak")
	if after := env.snapshot("users"); after != before {
		t.Fatalf("stored users changed")
	}
}

// TestAPIConventions_WeakPasswordAccepted 对应场景 “Password that does not meet a strength rule”。
func TestAPIConventions_WeakPasswordAccepted(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(aliceID, "alice")
	for i, next := range []string{"weakpassword", "a", ""} {
		current := []string{"alice-pass-1", "weakpassword", "a"}[i]
		resp := env.do("PATCH", "/api/users/password",
			map[string]any{"currentPassword": current, "newPassword": next, "confirmPassword": next}, bearer(tok)...)
		wantStatus(t, resp, http.StatusOK)
	}
	env.login("alice", "")
}

// TestAPIConventions_LoginWithShortPassword 对应场景 “Login with a short password”。
func TestAPIConventions_LoginWithShortPassword(t *testing.T) {
	env := newEnv(t, envOptions{})
	env.login("bob", "short1")
}

// TestUserAccount_PasswordValidation 确认密码接口的必填字段缺失或类型不对时返回 400 且不改库。
func TestUserAccount_PasswordValidation(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(aliceID, "alice")
	before := env.snapshot("users")
	wantValidation(t, env.do("PATCH", "/api/users/password", map[string]any{}, bearer(tok)...),
		"Current password must be a string", "New password must be a string", "Confirm password must be a string")
	wantValidation(t, env.do("PATCH", "/api/users/password",
		map[string]any{"currentPassword": 12345, "newPassword": "anotherpass", "confirmPassword": "anotherpass"}, bearer(tok)...),
		"Current password must be a string")
	wantValidation(t, env.do("PATCH", "/api/users/password",
		map[string]any{"currentPassword": "alice-pass-1", "newPassword": nil, "confirmPassword": true}, bearer(tok)...),
		"New password must be a string", "Confirm password must be a string")
	wantValidation(t, env.do("PATCH", "/api/users/password", nil, bearer(tok)...),
		"Current password must be a string", "New password must be a string", "Confirm password must be a string")
	if after := env.snapshot("users"); after != before {
		t.Fatalf("stored users changed")
	}
}

// TestUserAccount_UsernameSuccessfulChange 对应 “Change username” 下的场景 “Successful change”。
func TestUserAccount_UsernameSuccessfulChange(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	wantBody(t, env.do("PATCH", "/api/users/username", map[string]any{"username": "root admin!"}, bearer(tok)...),
		`{"message":"Username updated successfully"}`)
	if got := env.do("GET", "/api/users/profile", nil, bearer(tok)...).object(t)["username"]; got != "root admin!" {
		t.Fatalf("profile username = %v", got)
	}
	env.login("root admin!", "admin123")
	wantStatus(t, env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "admin123"}), http.StatusUnauthorized)
	wantStatus(t, env.do("PATCH", "/api/users/username", map[string]any{"username": ""}, bearer(tok)...), http.StatusOK)
	if got := env.do("GET", "/api/users/profile", nil, bearer(tok)...).object(t)["username"]; got != "" {
		t.Fatalf("profile username = %v", got)
	}
}

// TestUserAccount_UsernameHeldByAnotherUser 对应场景 “Username held by another user”。
func TestUserAccount_UsernameHeldByAnotherUser(t *testing.T) {
	env := newEnv(t, envOptions{})
	before := env.snapshot("users")
	tok := env.access(adminID, "admin")
	for _, name := range []string{"alice", "carol"} {
		wantError(t, env.do("PATCH", "/api/users/username", map[string]any{"username": name}, bearer(tok)...),
			http.StatusConflict, "Username already exists")
	}
	if after := env.snapshot("users"); after != before {
		t.Fatalf("stored users changed")
	}
}

// TestUserAccount_UsernameResubmitCurrent 对应场景 “Resubmitting the current username”。
func TestUserAccount_UsernameResubmitCurrent(t *testing.T) {
	env := newEnv(t, envOptions{})
	wantBody(t, env.do("PATCH", "/api/users/username", map[string]any{"username": "admin"}, bearer(env.access(adminID, "admin"))...),
		`{"message":"Username updated successfully"}`)
}

// TestUserAccount_UsernameValidation 确认用户名接口的字段缺失或类型不对时返回 400 且不改库。
func TestUserAccount_UsernameValidation(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	before := env.snapshot("users")
	for _, body := range []any{map[string]any{}, map[string]any{"username": 123}, map[string]any{"username": nil}, nil, []any{"x"}} {
		wantValidation(t, env.do("PATCH", "/api/users/username", body, bearer(tok)...), "Username must be a string")
	}
	if after := env.snapshot("users"); after != before {
		t.Fatalf("stored users changed")
	}
}
