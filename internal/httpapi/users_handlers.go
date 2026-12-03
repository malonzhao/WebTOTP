package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/malonzhao/WebTOTP/apps/api/internal/auth"
	"github.com/malonzhao/WebTOTP/apps/api/internal/store"
)

// passwordRejectedMessage 是新密码与确认不一致或与当前密码相同时的消息，沿用早期版本的文本。
const passwordRejectedMessage = "Password is too weak"

// profile 返回当前用户的资料。
func (s *server) profile(w http.ResponseWriter, r *http.Request, user store.User) error {
	s.writeJSON(w, r, http.StatusOK, newProfileView(user))
	return nil
}

// changePassword 校验当前密码后保存新密码的哈希，不做任何强度检查。
func (s *server) changePassword(w http.ResponseWriter, r *http.Request, user store.User) error {
	body, err := readJSONBody(r)
	if err != nil {
		return err
	}
	values, err := requireStrings(body,
		requiredString{"currentPassword", "Current password must be a string"},
		requiredString{"newPassword", "New password must be a string"},
		requiredString{"confirmPassword", "Confirm password must be a string"},
	)
	if err != nil {
		return err
	}
	current, next, confirm := values[0], values[1], values[2]
	if next != confirm {
		return badRequestText(passwordRejectedMessage)
	}
	if !auth.VerifyPassword(user.PasswordHash, current) {
		return unauthorized("Invalid current password")
	}
	if auth.VerifyPassword(user.PasswordHash, next) {
		return badRequestText(passwordRejectedMessage)
	}
	hash, err := auth.HashPassword(next)
	if err != nil {
		return fmt.Errorf("change password: %w", err)
	}
	err = s.store.UpdatePassword(r.Context(), user.ID, hash)
	if errors.Is(err, store.ErrNotFound) {
		return notFound("User not found")
	}
	if err != nil {
		return fmt.Errorf("change password: %w", err)
	}
	s.writeJSON(w, r, http.StatusOK, messageView{Message: "Password updated successfully"})
	return nil
}

// changeUsername 在没有其他用户占用时修改当前用户的用户名，不做格式检查。
func (s *server) changeUsername(w http.ResponseWriter, r *http.Request, user store.User) error {
	body, err := readJSONBody(r)
	if err != nil {
		return err
	}
	values, err := requireStrings(body, requiredString{"username", "Username must be a string"})
	if err != nil {
		return err
	}
	username := values[0]
	taken := conflict("Username already exists")
	existing, err := s.store.UserByUsername(r.Context(), username)
	switch {
	case err == nil && existing.ID != user.ID:
		return taken
	case err != nil && !errors.Is(err, store.ErrNotFound):
		return fmt.Errorf("change username: %w", err)
	}
	_, err = s.store.UpdateUsername(r.Context(), user.ID, username)
	if errors.Is(err, store.ErrConflict) {
		return taken
	}
	if err != nil {
		return fmt.Errorf("change username: %w", err)
	}
	s.writeJSON(w, r, http.StatusOK, messageView{Message: "Username updated successfully"})
	return nil
}
