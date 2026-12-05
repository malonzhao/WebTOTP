package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/malonzhao/WebTOTP/internal/store"
	"github.com/malonzhao/WebTOTP/internal/totp"
)

// defaultBindingLimit 是绑定列表默认的每页条数。
const defaultBindingLimit = 20

// errBindingNotFound 是绑定不存在时的 404。
var errBindingNotFound = notFound("User platform not found")

// errBindingExists 是同一用户在同一平台上已有同名账号时的 409。
var errBindingExists = conflict("User platform already exists")

// secretURIMessage 是 secret 为 otpauth:// 链接时的 400 消息。
const secretURIMessage = "secret must be the secret key itself, not an otpauth:// link"

// secretAlphabetMessage 是 secret 含有 Base32 字母表之外字符时的 400 消息。
const secretAlphabetMessage = "secret must contain only the Base32 characters A-Z and 2-7"

// secretLengthMessage 是 secret 规范化后长度越界时的 400 消息。
const secretLengthMessage = "secret must be 16 to 256 Base32 characters long"

// normalizeSecret 规范化并校验新 secret，把三类校验失败映射为点名 secret 的 400。
func normalizeSecret(raw string) (string, error) {
	secret, err := totp.NormalizeSecret(raw)
	switch {
	case errors.Is(err, totp.ErrSecretIsURI):
		return "", badRequest(secretURIMessage)
	case errors.Is(err, totp.ErrSecretAlphabet):
		return "", badRequest(secretAlphabetMessage)
	case errors.Is(err, totp.ErrSecretLength):
		return "", badRequest(secretLengthMessage)
	case err != nil:
		return "", fmt.Errorf("normalize secret: %w", err)
	}
	return secret, nil
}

// listBindings 按创建时间从新到旧分页返回当前用户的绑定，可按账号名或平台名搜索。
func (s *server) listBindings(w http.ResponseWriter, r *http.Request, user store.User) error {
	q := parseQuery(r.URL.RawQuery)
	limit, offset, err := pagination(q, defaultBindingLimit)
	if err != nil {
		return err
	}
	bindings, total, err := s.store.ListBindings(r.Context(), user.ID, searchTerm(q), limit, offset)
	if err != nil {
		return err
	}
	view := bindingListView{
		Data:    make([]bindingView, 0, len(bindings)),
		Total:   total,
		HasMore: offset < total && offset+len(bindings) < total,
	}
	for _, b := range bindings {
		view.Data = append(view.Data, newBindingView(b))
	}
	s.writeJSON(w, r, http.StatusOK, view)
	return nil
}

// createBinding 为当前用户创建绑定，secret 规范化并校验后加密保存。
func (s *server) createBinding(w http.ResponseWriter, r *http.Request, user store.User) error {
	body, err := readJSONBody(r)
	if err != nil {
		return err
	}
	values, err := requireStrings(body,
		requiredString{"platformId", "Platform ID must be a string"},
		requiredString{"accountName", "Account name must be a string"},
		requiredString{"secret", "OTP secret must be a string"},
	)
	if err != nil {
		return err
	}
	platformID, accountName := values[0], values[1]
	secret, err := normalizeSecret(values[2])
	if err != nil {
		return err
	}
	if _, err := s.platformByID(r, platformID); err != nil {
		return err
	}
	_, err = s.store.BindingByAccount(r.Context(), user.ID, platformID, accountName)
	switch {
	case err == nil:
		return errBindingExists
	case !errors.Is(err, store.ErrNotFound):
		return fmt.Errorf("create binding: %w", err)
	}
	encrypted, err := s.box.Encrypt(secret)
	if err != nil {
		return fmt.Errorf("create binding: %w", err)
	}
	b, err := s.store.CreateBinding(r.Context(), store.NewBinding{
		UserID:          user.ID,
		PlatformID:      platformID,
		AccountName:     accountName,
		EncryptedSecret: encrypted,
	})
	switch {
	case errors.Is(err, store.ErrConflict):
		return errBindingExists
	case errors.Is(err, store.ErrNotFound):
		return errPlatformNotFound
	case err != nil:
		return fmt.Errorf("create binding: %w", err)
	}
	s.writeJSON(w, r, http.StatusCreated, newBindingView(b))
	return nil
}

// updateBinding 修改当前用户自己绑定的账号名或平台，两个字段都未提供时不写库并返回当前绑定。
func (s *server) updateBinding(w http.ResponseWriter, r *http.Request, user store.User) error {
	body, err := readJSONBody(r)
	if err != nil {
		return err
	}
	platformID, hasPlatformID := body.stringField("platformId")
	accountName, hasAccountName := body.stringField("accountName")
	var invalid []string
	if !hasPlatformID && body.has("platformId") {
		invalid = append(invalid, "Platform ID must be a string")
	}
	if !hasAccountName && body.has("accountName") {
		invalid = append(invalid, "Account name must be a string")
	}
	if len(invalid) > 0 {
		return badRequest(invalid...)
	}
	id := r.PathValue("id")
	current, err := s.ownedBinding(r.Context(), id, user.ID)
	if err != nil {
		return err
	}
	if !hasAccountName && !hasPlatformID {
		s.writeJSON(w, r, http.StatusOK, newBindingView(current))
		return nil
	}
	if !hasAccountName {
		accountName = current.AccountName
	}
	if !hasPlatformID {
		platformID = current.PlatformID
	}
	if platformID != current.PlatformID {
		if _, err := s.platformByID(r, platformID); err != nil {
			return err
		}
	}
	if platformID != current.PlatformID || accountName != current.AccountName {
		other, err := s.store.BindingByAccount(r.Context(), user.ID, platformID, accountName)
		switch {
		case err == nil && other.ID != current.ID:
			return errBindingExists
		case err != nil && !errors.Is(err, store.ErrNotFound):
			return fmt.Errorf("update binding: %w", err)
		}
	}
	b, err := s.store.UpdateBinding(r.Context(), id, platformID, accountName)
	switch {
	case errors.Is(err, store.ErrConflict):
		return errBindingExists
	case errors.Is(err, store.ErrNotFound):
		return s.updateNotFound(r, id)
	case err != nil:
		return fmt.Errorf("update binding: %w", err)
	}
	s.writeJSON(w, r, http.StatusOK, newBindingView(b))
	return nil
}

// updateNotFound 区分更新时被并发删除的是绑定还是目标平台，分别返回对应的 404。
func (s *server) updateNotFound(r *http.Request, id string) error {
	_, err := s.store.BindingByID(r.Context(), id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return errBindingNotFound
	case err != nil:
		return fmt.Errorf("update binding: %w", err)
	}
	return errPlatformNotFound
}

// deleteBinding 删除当前用户自己的绑定。
func (s *server) deleteBinding(w http.ResponseWriter, r *http.Request, user store.User) error {
	id := r.PathValue("id")
	if _, err := s.ownedBinding(r.Context(), id, user.ID); err != nil {
		return err
	}
	err := s.store.DeleteBinding(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		return errBindingNotFound
	}
	if err != nil {
		return fmt.Errorf("delete binding: %w", err)
	}
	writeEmpty(w, http.StatusNoContent)
	return nil
}

// singleCode 返回一个绑定当前的验证码及其有效期。
func (s *server) singleCode(w http.ResponseWriter, r *http.Request, user store.User) error {
	b, err := s.ownedBinding(r.Context(), r.PathValue("id"), user.ID)
	if err != nil {
		return err
	}
	secret, err := s.box.Decrypt(b.EncryptedSecret)
	if err != nil {
		return fmt.Errorf("decrypt secret of binding %q: %w", b.ID, err)
	}
	serverTime, expiresAt, at := s.codeInstant()
	s.writeJSON(w, r, http.StatusOK, codeView{
		Token:      totp.Code(secret, at),
		ExpiresIn:  ceilDiv(expiresAt-serverTime, 1000),
		ServerTime: serverTime,
		ExpiresAt:  expiresAt,
	})
	return nil
}

// batchCodes 按请求顺序返回多个绑定在同一时刻的验证码，以及不存在、属于他人或无法解密而不可用的 id。
func (s *server) batchCodes(w http.ResponseWriter, r *http.Request, user store.User) error {
	body, err := readJSONBody(r)
	if err != nil {
		return err
	}
	ids, err := validateBatch(body)
	if err != nil {
		return err
	}
	bindings, err := s.store.BindingsByIDs(r.Context(), user.ID, ids)
	if err != nil {
		return fmt.Errorf("batch codes: %w", err)
	}
	secrets := make(map[string]string, len(bindings))
	view := batchView{Items: []batchItemView{}, Unavailable: []batchUnavailableView{}}
	for _, id := range ids {
		b, ok := bindings[id]
		if !ok {
			continue
		}
		secret, err := s.box.Decrypt(b.EncryptedSecret)
		if err != nil {
			s.logger.Warn("binding secret cannot be decrypted", "binding_id", b.ID, "error", err)
			continue
		}
		secrets[id] = secret
	}
	serverTime, expiresAt, at := s.codeInstant()
	view.ServerTime, view.ExpiresAt = serverTime, expiresAt
	for _, id := range ids {
		if secret, ok := secrets[id]; ok {
			view.Items = append(view.Items, batchItemView{ID: id, Token: totp.Code(secret, at)})
			continue
		}
		reason := unavailableNotFound
		if _, ok := bindings[id]; ok {
			reason = unavailableUndecryptable
		}
		view.Unavailable = append(view.Unavailable, batchUnavailableView{ID: id, Reason: reason})
	}
	s.writeJSON(w, r, http.StatusOK, view)
	return nil
}

// codeInstant 采样一次时钟，返回 serverTime、当前时间步结束的 expiresAt（均为 Unix 毫秒）及对应的时刻。
func (s *server) codeInstant() (int64, int64, time.Time) {
	serverTime := s.now().UnixMilli()
	return serverTime, (floorDiv(serverTime, totp.StepMillis) + 1) * totp.StepMillis, time.UnixMilli(serverTime)
}

// ownedBinding 读取绑定并确认属于该用户，不存在时返回 404，属于别人时返回 403。
func (s *server) ownedBinding(ctx context.Context, id, userID string) (store.Binding, error) {
	b, err := s.store.BindingByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return store.Binding{}, errBindingNotFound
	}
	if err != nil {
		return store.Binding{}, fmt.Errorf("find binding: %w", err)
	}
	if b.UserID != userID {
		return store.Binding{}, forbidden()
	}
	return b, nil
}

// floorDiv 返回向负无穷取整的整数除法结果。
func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// ceilDiv 返回向正无穷取整的整数除法结果。
func ceilDiv(a, b int64) int64 {
	return -floorDiv(-a, b)
}
