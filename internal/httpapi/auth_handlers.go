package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/malonzhao/WebTOTP/internal/auth"
	"github.com/malonzhao/WebTOTP/internal/store"
)

// login 校验用户名与密码，签发一对新令牌并把刷新令牌存为该用户的当前值。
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
	invalid := unauthorized(s.catalog.Translate(languageOf(r), "auth.invalid_credentials"))
	user, err := s.store.UserByUsername(r.Context(), username)
	if errors.Is(err, store.ErrNotFound) {
		return invalid
	}
	if err != nil {
		return fmt.Errorf("login: %w", err)
	}
	if !user.IsActive || !auth.VerifyPassword(user.PasswordHash, password) {
		return invalid
	}
	tokens, err := s.issueTokens(user)
	if err != nil {
		return fmt.Errorf("login: %w", err)
	}
	if err := s.store.SetRefreshToken(r.Context(), user.ID, &tokens.RefreshToken); err != nil {
		return fmt.Errorf("login: %w", err)
	}
	s.writeJSON(w, r, http.StatusOK, tokens)
	return nil
}

// refresh 用当前存储的刷新令牌换取一对新令牌，并以条件更新保证同一令牌只被兑换一次，任何校验失败都返回 401。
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
	if !user.IsActive || user.RefreshToken == nil || *user.RefreshToken != store.HashRefreshToken(token) {
		return invalid
	}
	tokens, err := s.issueTokens(user)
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

// logout 在刷新令牌有效时清空其用户存储的刷新令牌，令牌无效或缺失时同样返回 200 空体。
func (s *server) logout(w http.ResponseWriter, r *http.Request) error {
	body, err := readJSONBody(r)
	if err != nil {
		return err
	}
	if token, ok := body.stringField("refreshToken"); ok {
		if claims, err := s.tokens.VerifyRefresh(token); err == nil {
			err := s.store.SetRefreshToken(r.Context(), claims.Subject, nil)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return fmt.Errorf("logout: %w", err)
			}
		}
	}
	writeEmpty(w, http.StatusOK)
	return nil
}

// issueTokens 为用户签发访问令牌与刷新令牌，不写入数据库。
func (s *server) issueTokens(user store.User) (tokensView, error) {
	access, err := s.tokens.IssueAccess(user.ID, user.Username)
	if err != nil {
		return tokensView{}, err
	}
	refresh, err := s.tokens.IssueRefresh(user.ID, user.Username)
	if err != nil {
		return tokensView{}, err
	}
	return tokensView{AccessToken: access, RefreshToken: refresh}, nil
}
