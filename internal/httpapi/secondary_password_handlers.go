package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/malonzhao/WebTOTP/internal/store"
)

// 二级密码校验失败或被限流在日志中的原因。
const (
	secondaryReasonWrongPassword          = "wrong_password"
	secondaryReasonWrongSecondaryPassword = "wrong_secondary_password"
	secondaryReasonThrottled              = "throttled"
)

// 二级密码新值的长度上下限。
const (
	minSecondaryPasswordRunes = 6
	maxSecondaryPasswordBytes = 72
)

// 二级密码接口的错误与成功消息。
const (
	secondaryCheckFieldsMessage     = "Provide exactly one of currentPassword or currentSecondaryPassword"
	secondaryMismatchMessage        = "Secondary passwords do not match"
	secondaryTooShortMessage        = "Secondary password must be at least 6 characters"
	secondaryTooLongMessage         = "Secondary password must be at most 72 bytes"
	secondaryNotSetMessage          = "No secondary password is set"
	secondarySameAsSignInMessage    = "Secondary password must differ from the sign-in password"
	secondaryTooManyAttemptsMessage = "Too many secondary password attempts, please try again later"
	secondaryPasswordUpdatedMessage = "Secondary password updated successfully"
	currentPasswordTypeMessage      = "Current password must be a string"
	currentSecondaryTypeMessage     = "Current secondary password must be a string"
	newSecondaryTypeMessage         = "New secondary password must be a string"
	confirmSecondaryTypeMessage     = "Confirm secondary password must be a string"
	secondaryPasswordTypeMessage    = "Secondary password must be a string"
)

// secondaryCheck 是一次二级密码接口上的校验：比较的哈希、提交的值、是否为登录密码与失败时的日志原因。
type secondaryCheck struct {
	hash   string
	value  string
	signIn bool
	reason string
}

// signInCheck 返回以登录密码 value 校验用户的 secondaryCheck。
func signInCheck(user store.User, value string) secondaryCheck {
	return secondaryCheck{hash: user.PasswordHash, value: value, signIn: true, reason: secondaryReasonWrongPassword}
}

// secondaryPasswordCheck 返回以二级密码 value 校验用户的 secondaryCheck。
func secondaryPasswordCheck(user store.User, value string) secondaryCheck {
	return secondaryCheck{hash: user.SecondaryPasswordHash, value: value, reason: secondaryReasonWrongSecondaryPassword}
}

// setSecondaryPassword 用登录密码或当前二级密码校验后保存新二级密码的哈希，不结束任何会话。
func (s *server) setSecondaryPassword(w http.ResponseWriter, r *http.Request, user store.User) error {
	body, err := readJSONBody(r)
	if err != nil {
		return err
	}
	check, next, err := parseSetSecondaryPassword(body, user)
	if err != nil {
		return err
	}
	if err := s.runSecondaryCheck(w, r, user, check); err != nil {
		return err
	}
	if check.signIn && next == check.value {
		return badRequestText(secondarySameAsSignInMessage)
	}
	hash, err := s.hashPassword(next)
	if err != nil {
		return fmt.Errorf("set secondary password: %w", err)
	}
	if err := s.store.SetSecondaryPassword(r.Context(), user.ID, hash); err != nil {
		return fmt.Errorf("set secondary password: %w", err)
	}
	s.writeJSON(w, r, http.StatusOK, messageView{Message: secondaryPasswordUpdatedMessage})
	return nil
}

// parseSetSecondaryPassword 按字段类型、校验字段个数、新值规则与是否已设置的顺序检查设置请求，返回要做的校验与新值。
func parseSetSecondaryPassword(body jsonBody, user store.User) (secondaryCheck, string, error) {
	var problems []string
	next, nextOK := body.stringField("newSecondaryPassword")
	if !nextOK {
		problems = append(problems, newSecondaryTypeMessage)
	}
	confirm, confirmOK := body.stringField("confirmSecondaryPassword")
	if !confirmOK {
		problems = append(problems, confirmSecondaryTypeMessage)
	}
	current, currentOK := body.stringField("currentPassword")
	if body.has("currentPassword") && !currentOK {
		problems = append(problems, currentPasswordTypeMessage)
	}
	currentSecondary, currentSecondaryOK := body.stringField("currentSecondaryPassword")
	if body.has("currentSecondaryPassword") && !currentSecondaryOK {
		problems = append(problems, currentSecondaryTypeMessage)
	}
	if problems != nil {
		return secondaryCheck{}, "", badRequest(problems...)
	}
	if currentOK == currentSecondaryOK {
		return secondaryCheck{}, "", badRequestText(secondaryCheckFieldsMessage)
	}
	switch {
	case next != confirm:
		return secondaryCheck{}, "", badRequestText(secondaryMismatchMessage)
	case utf8.RuneCountInString(next) < minSecondaryPasswordRunes:
		return secondaryCheck{}, "", badRequestText(secondaryTooShortMessage)
	case len(next) > maxSecondaryPasswordBytes:
		return secondaryCheck{}, "", badRequestText(secondaryTooLongMessage)
	}
	if currentOK {
		return signInCheck(user, current), next, nil
	}
	if user.SecondaryPasswordHash == "" {
		return secondaryCheck{}, "", badRequestText(secondaryNotSetMessage)
	}
	return secondaryPasswordCheck(user, currentSecondary), next, nil
}

// clearSecondaryPassword 用登录密码校验后删除二级密码，未设置时同样返回 204，不结束任何会话。
func (s *server) clearSecondaryPassword(w http.ResponseWriter, r *http.Request, user store.User) error {
	body, err := readJSONBody(r)
	if err != nil {
		return err
	}
	values, err := requireStrings(body, requiredString{"currentPassword", currentPasswordTypeMessage})
	if err != nil {
		return err
	}
	check := signInCheck(user, values[0])
	if err := s.runSecondaryCheck(w, r, user, check); err != nil {
		return err
	}
	if err := s.store.ClearSecondaryPassword(r.Context(), user.ID); err != nil {
		return fmt.Errorf("clear secondary password: %w", err)
	}
	writeEmpty(w, http.StatusNoContent)
	return nil
}

// verifySecondaryPassword 在提交值与已设置的二级密码匹配时返回 200 与 5 分钟有效的 reveal grant，除限流状态外不改动任何数据。
func (s *server) verifySecondaryPassword(w http.ResponseWriter, r *http.Request, user store.User) error {
	body, err := readJSONBody(r)
	if err != nil {
		return err
	}
	values, err := requireStrings(body, requiredString{"secondaryPassword", secondaryPasswordTypeMessage})
	if err != nil {
		return err
	}
	if user.SecondaryPasswordHash == "" {
		return conflict(secondaryNotSetMessage)
	}
	check := secondaryPasswordCheck(user, values[0])
	if err := s.runSecondaryCheck(w, r, user, check); err != nil {
		return err
	}
	grant, claims, err := s.tokens.IssueReveal(user.ID, user.TokenVersion, user.SecondaryPasswordHash)
	if err != nil {
		return fmt.Errorf("verify secondary password: %w", err)
	}
	s.writeJSON(w, r, http.StatusOK, revealGrantView{RevealGrant: grant, RevealGrantExpiresAt: grantExpiresAtMillis(claims)})
	return nil
}

// runSecondaryCheck 先按用户预占一次失败，被锁定时返回带 Retry-After 的 429，否则比较一次密码，不匹配时返回 403，匹配时清零失败计数。
func (s *server) runSecondaryCheck(w http.ResponseWriter, r *http.Request, user store.User, check secondaryCheck) error {
	client := s.clientAddr(r)
	if wait := s.secondaryLimiter.reserve(user.ID, s.now()); wait > 0 {
		s.logSecondaryFailure(user.ID, client, secondaryReasonThrottled)
		w.Header().Set("Retry-After", strconv.FormatInt(int64((wait+time.Second-1)/time.Second), 10))
		return tooManyRequests(secondaryTooManyAttemptsMessage)
	}
	if !s.verifyPassword(check.hash, check.value) {
		s.logSecondaryFailure(user.ID, client, check.reason)
		return forbidden()
	}
	s.secondaryLimiter.recordSuccess(user.ID)
	return nil
}

// logSecondaryFailure 为一次失败或被限流的二级密码接口校验写一条结构化警告，不含任何提交的值。
func (s *server) logSecondaryFailure(userID, client, reason string) {
	s.logger.Warn("secondary password check failed", "user_id", userID, "client_ip", client, "reason", reason)
}
