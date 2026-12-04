package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/malonzhao/WebTOTP/internal/auth"
	"github.com/malonzhao/WebTOTP/internal/store"
)

// 失败或被限流登录在日志中的原因。
const (
	loginReasonUnknownUser   = "unknown_user"
	loginReasonDisabled      = "disabled"
	loginReasonWrongPassword = "wrong_password"
	loginReasonThrottled     = "throttled"
)

// login 是受限流保护的登录接口，凭据有效时签发一对新令牌并保存刷新令牌。
func (s *server) login(w http.ResponseWriter, r *http.Request) error {
	body, err := readJSONBody(r)
	if err != nil {
		return err
	}
	values, err := requireStrings(body,
		requiredString{"username", "Username must be a string"},
		requiredString{"password", "Password must be a string"},
	)
	if err != nil {
		return err
	}
	username, password := values[0], values[1]
	lang := languageOf(r)
	invalid := unauthorized(s.catalog.Translate(lang, "auth.invalid_credentials"))
	client := s.clientAddr(r)
	now := s.now()
	if wait := s.limiter.reserve(client, username, now); wait > 0 {
		s.logLoginFailure(username, client, loginReasonThrottled)
		w.Header().Set("Retry-After", strconv.FormatInt(int64((wait+time.Second-1)/time.Second), 10))
		return tooManyRequests(s.catalog.Translate(lang, "auth.too_many_attempts"))
	}
	user, err := s.store.UserByUsername(r.Context(), username)
	found := err == nil
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("login: %w", err)
	}
	reason, err := s.checkLoginPassword(user, found, password)
	if err != nil {
		return fmt.Errorf("login: %w", err)
	}
	if reason != "" {
		s.logLoginFailure(username, client, reason)
		return invalid
	}
	s.limiter.recordSuccess(client, username)
	s.upgradePasswordHash(r.Context(), user, password)
	tokens, err := s.issueTokens(user, user.TokenVersion)
	if err != nil {
		return fmt.Errorf("login: %w", err)
	}
	stored, err := s.store.SetRefreshTokenIfVersion(r.Context(), user.ID, user.TokenVersion, tokens.RefreshToken)
	if err != nil {
		return fmt.Errorf("login: %w", err)
	}
	if !stored {
		return invalid
	}
	s.writeJSON(w, r, http.StatusOK, tokens)
	return nil
}

// checkLoginPassword 恰好做一次密码比较：启用的用户比较其自身哈希，未知或停用的用户比较 dummy 哈希，返回失败原因，凭据有效时返回空串。
func (s *server) checkLoginPassword(user store.User, found bool, password string) (string, error) {
	hash := user.PasswordHash
	if !found || !user.IsActive {
		dummy, err := s.loginDummyHash()
		if err != nil {
			return "", err
		}
		hash = dummy
	}
	matched := s.verifyPassword(hash, password)
	switch {
	case !found:
		return loginReasonUnknownUser, nil
	case !user.IsActive:
		return loginReasonDisabled, nil
	case !matched:
		return loginReasonWrongPassword, nil
	}
	return "", nil
}

// loginDummyHash 返回注入的 dummy 哈希，未注入时返回 auth.DummyPasswordHash。
func (s *server) loginDummyHash() (string, error) {
	if s.dummyPasswordHash != "" {
		return s.dummyPasswordHash, nil
	}
	return auth.DummyPasswordHash()
}

// upgradePasswordHash 在存储哈希的 cost 低于 passwordCost 时用同一密码重新计算哈希，并仅在存储值仍是登录时读到的哈希时写回，失败只记日志。
func (s *server) upgradePasswordHash(ctx context.Context, user store.User, password string) {
	cost, err := auth.PasswordHashCost(user.PasswordHash)
	if err != nil {
		s.logger.Warn("password rehash skipped", "user_id", user.ID, "error", err)
		return
	}
	if cost >= s.passwordCost {
		return
	}
	hash, err := s.hashPassword(password)
	if err != nil {
		s.logger.Warn("password rehash failed", "user_id", user.ID, "error", err)
		return
	}
	replaced, err := s.store.ReplacePasswordHash(ctx, user.ID, user.PasswordHash, hash)
	if err != nil {
		s.logger.Warn("password rehash failed", "user_id", user.ID, "error", err)
		return
	}
	if !replaced {
		s.logger.Info("password rehash skipped because the password changed concurrently", "user_id", user.ID)
	}
}

// maxLoggedUsernameBytes 是失败登录日志中用户名的最大字节数。
const maxLoggedUsernameBytes = 128

// logLoginFailure 为一次失败或被限流的登录写一条结构化警告，不含密码。
func (s *server) logLoginFailure(username, client, reason string) {
	logged, truncated := truncateUsername(username)
	attrs := []any{slog.String("username", logged), slog.String("client_ip", client), slog.String("reason", reason)}
	if truncated {
		attrs = append(attrs, slog.Bool("username_truncated", true))
	}
	s.logger.Warn("login failed", attrs...)
}

// truncateUsername 返回在 UTF-8 字符边界截到不超过 maxLoggedUsernameBytes 字节的用户名，以及是否发生了截断。
func truncateUsername(username string) (string, bool) {
	if len(username) <= maxLoggedUsernameBytes {
		return username, false
	}
	cut := 0
	for i := range username {
		if i > maxLoggedUsernameBytes {
			break
		}
		cut = i
	}
	return username[:cut], true
}

// refresh 用当前存储且版本一致的刷新令牌换取一对新令牌，并以条件更新保证同一令牌只被兑换一次，任何校验失败都返回 401。
func (s *server) refresh(w http.ResponseWriter, r *http.Request) error {
	body, err := readJSONBody(r)
	if err != nil {
		return err
	}
	invalid := unauthorized(s.catalog.Translate(languageOf(r), "auth.invalid_token"))
	token, ok := body.stringField("refreshToken")
	if !ok {
		return invalid
	}
	claims, err := s.tokens.VerifyRefresh(token)
	if err != nil {
		return invalid
	}
	user, err := s.store.UserByID(r.Context(), claims.Subject)
	if errors.Is(err, store.ErrNotFound) {
		return invalid
	}
	if err != nil {
		return fmt.Errorf("refresh: %w", err)
	}
	if claims.Version != user.TokenVersion || !user.IsActive || user.RefreshToken == nil || *user.RefreshToken != store.HashRefreshToken(token) {
		return invalid
	}
	tokens, err := s.issueTokens(user, user.TokenVersion)
	if err != nil {
		return fmt.Errorf("refresh: %w", err)
	}
	replaced, err := s.store.ReplaceRefreshToken(r.Context(), user.ID, user.TokenVersion, token, tokens.RefreshToken)
	if err != nil {
		return fmt.Errorf("refresh: %w", err)
	}
	if !replaced {
		return invalid
	}
	s.writeJSON(w, r, http.StatusOK, tokens)
	return nil
}

// logout 在刷新令牌有效且等于其用户存储的值时清空存储值并结束该用户的全部会话，其他情况不改数据，一律返回 200 空体。
func (s *server) logout(w http.ResponseWriter, r *http.Request) error {
	body, err := readJSONBody(r)
	if err != nil {
		return err
	}
	if token, ok := body.stringField("refreshToken"); ok {
		if claims, err := s.tokens.VerifyRefresh(token); err == nil {
			if _, err := s.store.RevokeRefreshToken(r.Context(), claims.Subject, token); err != nil {
				return fmt.Errorf("logout: %w", err)
			}
		}
	}
	writeEmpty(w, http.StatusOK)
	return nil
}

// issueTokens 为用户签发携带会话版本 version 的访问令牌与刷新令牌，不写入数据库。
func (s *server) issueTokens(user store.User, version int64) (tokensView, error) {
	access, err := s.tokens.IssueAccess(user.ID, user.Username, version)
	if err != nil {
		return tokensView{}, err
	}
	refresh, err := s.tokens.IssueRefresh(user.ID, user.Username, version)
	if err != nil {
		return tokensView{}, err
	}
	return tokensView{AccessToken: access, RefreshToken: refresh}, nil
}
