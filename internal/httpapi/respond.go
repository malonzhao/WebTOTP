package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/malonzhao/WebTOTP/internal/auth"
	"github.com/malonzhao/WebTOTP/internal/store"
)

// fallbackInternalBody 是响应体无法序列化时直接写出的 500 响应体。
var fallbackInternalBody = []byte(`{"statusCode":500,"message":"Internal server error"}`)

// writeJSON 以 encoding/json 序列化响应体（不转义 <、>、&，仍转义 U+2028 与 U+2029，无末尾换行）并写出状态码。
func (s *server) writeJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	body, err := encodeJSON(v)
	if err != nil {
		s.logger.Error("encode response body", "method", r.Method, "path", r.URL.Path, "error", err)
		status, body = http.StatusInternalServerError, fallbackInternalBody
	}
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		s.logger.Debug("write response body", "method", r.Method, "path", r.URL.Path, "error", err)
	}
}

// writeEmpty 写出没有响应体的状态码。
func writeEmpty(w http.ResponseWriter, status int) {
	w.WriteHeader(status)
}

// encodeJSON 序列化 v，不转义 <、>、&，并去掉编码器追加的换行。
func encodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("encode json: %w", err)
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// jsTime 是按 JavaScript Date.prototype.toISOString 格式序列化的时间。
type jsTime time.Time

// MarshalJSON 输出带毫秒、以 Z 结尾的 UTC 时间字符串，年份超出 0–9999 时使用带符号的 6 位年份。
func (t jsTime) MarshalJSON() ([]byte, error) {
	u := time.Time(t).UTC()
	b := make([]byte, 0, 32)
	b = append(b, '"')
	switch y := u.Year(); {
	case y < 0:
		b = fmt.Appendf(b, "-%06d", -y)
	case y > 9999:
		b = fmt.Appendf(b, "+%06d", y)
	default:
		b = fmt.Appendf(b, "%04d", y)
	}
	b = u.AppendFormat(b, "-01-02T15:04:05.000Z")
	return append(b, '"'), nil
}

// tokensView 是登录与刷新的响应体。
type tokensView struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

// messageView 是只含提示消息的响应体。
type messageView struct {
	Message string `json:"message"`
}

// passwordChangedView 是修改密码成功的响应体，带有供本客户端继续使用的新令牌对。
type passwordChangedView struct {
	Message      string `json:"message"`
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

// profileView 是个人资料的响应体，不含密码哈希、二级密码哈希与刷新令牌。
type profileView struct {
	ID                   string `json:"id"`
	Username             string `json:"username"`
	IsActive             bool   `json:"isActive"`
	HasSecondaryPassword bool   `json:"hasSecondaryPassword"`
	CreatedAt            jsTime `json:"createdAt"`
	UpdatedAt            jsTime `json:"updatedAt"`
}

// platformView 是平台的响应体。
type platformView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt jsTime `json:"createdAt"`
	UpdatedAt jsTime `json:"updatedAt"`
}

// platformListView 是平台列表的响应体。
type platformListView struct {
	Platforms []platformView `json:"platforms"`
	Total     int            `json:"total"`
}

// bindingView 是带平台、不含账号名与加密 secret 的绑定响应体。
type bindingView struct {
	ID         string       `json:"id"`
	UserID     string       `json:"userId"`
	PlatformID string       `json:"platformId"`
	CreatedAt  jsTime       `json:"createdAt"`
	UpdatedAt  jsTime       `json:"updatedAt"`
	Platform   platformView `json:"platform"`
}

// bindingListView 是绑定列表的响应体。
type bindingListView struct {
	Data    []bindingView `json:"data"`
	Total   int           `json:"total"`
	HasMore bool          `json:"hasMore"`
}

// batchItemView 是批量验证码中一个有验证码的 id，不含验证码本身。
type batchItemView struct {
	ID string `json:"id"`
}

// unavailableNotFound 是请求的 id 不存在或属于他人时的不可用原因。
const unavailableNotFound = "not_found"

// unavailableUndecryptable 是绑定的 secret 无法解密时的不可用原因。
const unavailableUndecryptable = "undecryptable"

// batchUnavailableView 是批量验证码中一个没有验证码的 id 及其原因。
type batchUnavailableView struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// batchView 是批量验证码的响应体。
type batchView struct {
	Items       []batchItemView        `json:"items"`
	Unavailable []batchUnavailableView `json:"unavailable"`
	ServerTime  int64                  `json:"serverTime"`
	ExpiresAt   int64                  `json:"expiresAt"`
}

// revealGrantView 是二级密码校验通过的响应体。
type revealGrantView struct {
	RevealGrant          string `json:"revealGrant"`
	RevealGrantExpiresAt int64  `json:"revealGrantExpiresAt"`
}

// grantExpiresAtMillis 返回 grant 过期时刻的 Unix 毫秒。
func grantExpiresAtMillis(g auth.Grant) int64 {
	return g.ExpiresAt * 1000
}

// newProfileView 把用户转换为个人资料响应体。
func newProfileView(u store.User) profileView {
	return profileView{
		ID:                   u.ID,
		Username:             u.Username,
		IsActive:             u.IsActive,
		HasSecondaryPassword: u.SecondaryPasswordHash != "",
		CreatedAt:            jsTime(u.CreatedAt),
		UpdatedAt:            jsTime(u.UpdatedAt),
	}
}

// newPlatformView 把平台转换为响应体。
func newPlatformView(p store.Platform) platformView {
	return platformView{ID: p.ID, Name: p.Name, CreatedAt: jsTime(p.CreatedAt), UpdatedAt: jsTime(p.UpdatedAt)}
}

// newBindingView 把绑定转换为响应体。
func newBindingView(b store.Binding) bindingView {
	return bindingView{
		ID:         b.ID,
		UserID:     b.UserID,
		PlatformID: b.PlatformID,
		CreatedAt:  jsTime(b.CreatedAt),
		UpdatedAt:  jsTime(b.UpdatedAt),
		Platform:   newPlatformView(b.Platform),
	}
}
