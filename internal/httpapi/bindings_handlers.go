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
	batch, err := s.codes(r.Context(), []string{r.PathValue("id")}, user.ID)
	if err != nil {
		return err
	}
	s.writeJSON(w, r, http.StatusOK, codeView{
		Token:      batch.Items[0].Token,
		ExpiresIn:  ceilDiv(batch.ExpiresAt-batch.ServerTime, 1000),
		ServerTime: batch.ServerTime,
		ExpiresAt:  batch.ExpiresAt,
	})
	return nil
}

// batchCodes 按请求顺序返回多个绑定在同一时刻的验证码。
func (s *server) batchCodes(w http.ResponseWriter, r *http.Request, user store.User) error {
	body, err := readJSONBody(r)
	if err != nil {
		return err
	}
	ids, err := validateBatch(body)
	if err != nil {
		return err
	}
	batch, err := s.codes(r.Context(), ids, user.ID)
	if err != nil {
		return err
	}
	s.writeJSON(w, r, http.StatusOK, batch)
	return nil
}

// codes 先按顺序检查全部绑定的归属，再解密全部 secret，最后只采样一次时钟计算所有验证码。
func (s *server) codes(ctx context.Context, ids []string, userID string) (batchView, error) {
	bindings := make([]store.Binding, len(ids))
	for i, id := range ids {
		b, err := s.ownedBinding(ctx, id, userID)
		if err != nil {
			return batchView{}, err
		}
		bindings[i] = b
	}
	secrets := make([]string, len(bindings))
	for i, b := range bindings {
		secret, err := s.box.Decrypt(b.EncryptedSecret)
		if err != nil {
			return batchView{}, fmt.Errorf("decrypt secret of binding %q: %w", b.ID, err)
		}
		secrets[i] = secret
	}
	serverTime := s.now().UnixMilli()
	at := time.UnixMilli(serverTime)
	view := batchView{
		Items:      make([]batchItemView, len(ids)),
		ServerTime: serverTime,
		ExpiresAt:  (floorDiv(serverTime, totp.StepMillis) + 1) * totp.StepMillis,
	}
	for i, id := range ids {
		view.Items[i] = batchItemView{ID: id, Token: totp.Code(secrets[i], at)}
	}
	return view, nil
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
