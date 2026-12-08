package httpapi

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"

	"github.com/malonzhao/WebTOTP/internal/auth"
	"github.com/malonzhao/WebTOTP/internal/store"
	"github.com/malonzhao/WebTOTP/internal/totp"
)

// reveal 请求中 purpose 的取值。
const (
	revealPurposeShow = "show"
	revealPurposeCopy = "copy"
)

// reveal 接口的 400 与 403 消息。
const (
	revealGrantTypeMessage    = "Grant must be a string"
	revealPurposeMessage      = "Purpose must be show or copy"
	revealGrantInvalidMessage = "Reveal grant is not valid"
)

// errRevealGrantInvalid 是 grant 无效、过期、已撤销或不属于该请求时的 403。
var errRevealGrantInvalid = &httpError{status: http.StatusForbidden, message: revealGrantInvalidMessage}

// revealView 是 reveal 的响应体，cardGrant 与 cardGrantExpiresAt 只在以 reveal grant 显示卡片时出现。
type revealView struct {
	AccountName        string `json:"accountName"`
	Token              string `json:"token"`
	ServerTime         int64  `json:"serverTime"`
	ExpiresAt          int64  `json:"expiresAt"`
	CardGrant          string `json:"cardGrant,omitempty"`
	CardGrantExpiresAt int64  `json:"cardGrantExpiresAt,omitempty"`
}

// revealBinding 凭有效的 grant 返回当前用户一个绑定的账号名与当前验证码，并为每次成功写一条不含明文的日志。
func (s *server) revealBinding(w http.ResponseWriter, r *http.Request, user store.User) error {
	body, err := readJSONBody(r)
	if err != nil {
		return err
	}
	grantToken, purpose, err := parseReveal(body)
	if err != nil {
		return err
	}
	if user.SecondaryPasswordHash == "" {
		return conflict(secondaryNotSetMessage)
	}
	id := r.PathValue("id")
	grant, err := s.tokens.VerifyGrant(grantToken)
	if err != nil || !grantMatches(grant, user, id) {
		return errRevealGrantInvalid
	}
	b, err := s.ownedBinding(r.Context(), id, user.ID)
	var he *httpError
	if errors.As(err, &he) && he.status == http.StatusForbidden {
		return errBindingNotFound
	}
	if err != nil {
		return err
	}
	secret, err := s.box.Decrypt(b.EncryptedSecret)
	if err != nil {
		s.logger.Warn("binding secret cannot be decrypted", "binding_id", b.ID, "error", err)
		s.writeInternalError(w, r)
		return nil
	}
	serverTime, expiresAt, at := s.codeInstant()
	view := revealView{AccountName: b.AccountName, Token: totp.Code(secret, at), ServerTime: serverTime, ExpiresAt: expiresAt}
	if purpose == revealPurposeShow && grant.Type == auth.TypeReveal {
		card, claims, err := s.tokens.IssueCard(user.ID, user.TokenVersion, user.SecondaryPasswordHash, b.ID)
		if err != nil {
			return fmt.Errorf("reveal binding: %w", err)
		}
		view.CardGrant, view.CardGrantExpiresAt = card, grantExpiresAtMillis(claims)
	}
	s.logger.Info("binding revealed", "user_id", user.ID, "binding_id", b.ID, "purpose", purpose, "client_ip", s.clientAddr(r))
	s.writeJSON(w, r, http.StatusOK, view)
	return nil
}

// parseReveal 严格检查 reveal 请求体：只允许字符串 grant 与取值 show 或 copy 的 purpose。
func parseReveal(body jsonBody) (string, string, error) {
	var problems []string
	for _, key := range body.keys {
		if key != "grant" && key != "purpose" {
			problems = append(problems, "property "+key+" should not exist")
		}
	}
	grant, ok := body.stringField("grant")
	if !ok {
		problems = append(problems, revealGrantTypeMessage)
	}
	purpose, _ := body.stringField("purpose")
	if purpose != revealPurposeShow && purpose != revealPurposeCopy {
		problems = append(problems, revealPurposeMessage)
	}
	if problems != nil {
		return "", "", badRequest(problems...)
	}
	return grant, purpose, nil
}

// grantMatches 判断 grant 属于该用户的当前会话版本与当前二级密码，card grant 还须属于路径中的绑定。
func grantMatches(g auth.Grant, user store.User, bindingID string) bool {
	if g.Subject != user.ID || g.Version != user.TokenVersion {
		return false
	}
	digest := auth.SecondaryPasswordDigest(user.SecondaryPasswordHash)
	if subtle.ConstantTimeCompare([]byte(g.SecondaryPassword), []byte(digest)) != 1 {
		return false
	}
	return g.Type != auth.TypeCard || g.BindingID == bindingID
}
