package httpapi

import (
	"errors"
	"net/http"
	"strings"
)

// internalErrorMessage 是 500 响应中唯一的通用消息。
const internalErrorMessage = "Internal server error"

// errBodyTooLarge 表示请求体超过上限。
var errBodyTooLarge = errors.New("request entity too large")

// httpError 是带状态码与面向客户端消息的业务错误。
type httpError struct {
	status   int
	message  string
	messages []string
}

// Error 实现 error。
func (e *httpError) Error() string {
	if e.messages != nil {
		return http.StatusText(e.status) + ": " + strings.Join(e.messages, "; ")
	}
	return http.StatusText(e.status) + ": " + e.message
}

// errorBody 是业务错误、校验错误与 404 的响应体。
type errorBody struct {
	Message    any    `json:"message"`
	Error      string `json:"error"`
	StatusCode int    `json:"statusCode"`
}

// guardBody 是 bearer 鉴权失败的响应体。
type guardBody struct {
	Message    string `json:"message"`
	StatusCode int    `json:"statusCode"`
}

// statusBody 是 500 与 413 的响应体。
type statusBody struct {
	StatusCode int    `json:"statusCode"`
	Message    string `json:"message"`
}

// badRequest 返回 message 为字符串数组的 400 校验错误。
func badRequest(messages ...string) error {
	return &httpError{status: http.StatusBadRequest, messages: messages}
}

// badRequestText 返回 message 为单个字符串的 400 错误。
func badRequestText(message string) error {
	return &httpError{status: http.StatusBadRequest, message: message}
}

// unauthorized 返回业务层的 401 错误。
func unauthorized(message string) error {
	return &httpError{status: http.StatusUnauthorized, message: message}
}

// forbidden 返回 403 错误。
func forbidden() error {
	return &httpError{status: http.StatusForbidden, message: "Forbidden"}
}

// notFound 返回 404 错误。
func notFound(message string) error {
	return &httpError{status: http.StatusNotFound, message: message}
}

// conflict 返回 409 错误。
func conflict(message string) error {
	return &httpError{status: http.StatusConflict, message: message}
}

// tooManyRequests 返回 429 错误。
func tooManyRequests(message string) error {
	return &httpError{status: http.StatusTooManyRequests, message: message}
}

// writeError 把处理器返回的错误映射为响应，未识别的错误记入日志并返回通用 500。
func (s *server) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var he *httpError
	switch {
	case errors.As(err, &he):
		body := errorBody{Message: he.message, Error: http.StatusText(he.status), StatusCode: he.status}
		if he.messages != nil {
			body.Message = he.messages
		}
		s.writeJSON(w, r, he.status, body)
	case errors.Is(err, errGuardRejected):
		s.writeJSON(w, r, http.StatusUnauthorized, guardBody{Message: "Unauthorized", StatusCode: http.StatusUnauthorized})
	case errors.Is(err, errBodyTooLarge):
		s.writeJSON(w, r, http.StatusRequestEntityTooLarge, statusBody{StatusCode: http.StatusRequestEntityTooLarge, Message: errBodyTooLarge.Error()})
	default:
		s.logger.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		s.writeInternalError(w, r)
	}
}

// writeInternalError 写出不含任何内部细节的 500 响应。
func (s *server) writeInternalError(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, r, http.StatusInternalServerError, statusBody{StatusCode: http.StatusInternalServerError, Message: internalErrorMessage})
}
