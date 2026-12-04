package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// maxBodyBytes 是 JSON 请求体的字节上限，与 Express 默认的 100kb 相同。
const maxBodyBytes = 102400

// invalidJSONMessage 是请求体不是合法 JSON 时的 400 消息。
const invalidJSONMessage = "Request body is not valid JSON"

// utf8BOM 是 UTF-8 字节序标记。
var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// jsonBody 是解析后的 JSON 请求体，只有顶层是对象时才有字段。
type jsonBody struct {
	fields map[string]json.RawMessage
	keys   []string
}

// requiredString 是一个必填字符串字段及其缺失或类型不对时的消息。
type requiredString struct {
	name    string
	message string
}

// readJSONBody 读取并解析 JSON 类型的请求体，没有请求体或请求体为空时返回空的 jsonBody，非空请求体的 Content-Type 不是 JSON 时返回 errUnsupportedMediaType。
func readJSONBody(r *http.Request) (jsonBody, error) {
	if r.Body == nil {
		return jsonBody{}, nil
	}
	if !isJSONContentType(r.Header.Get("Content-Type")) {
		empty, err := isEmptyBody(r.Body)
		if err != nil {
			return jsonBody{}, err
		}
		if !empty {
			return jsonBody{}, errUnsupportedMediaType
		}
		return jsonBody{}, nil
	}
	if r.ContentLength > maxBodyBytes {
		return jsonBody{}, errBodyTooLarge
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		return jsonBody{}, fmt.Errorf("read request body: %w", err)
	}
	if len(raw) > maxBodyBytes {
		return jsonBody{}, errBodyTooLarge
	}
	return parseJSONBody(bytes.TrimPrefix(raw, utf8BOM))
}

// isEmptyBody 最多读取请求体的一个字节，判断请求体是否为空。
func isEmptyBody(body io.Reader) (bool, error) {
	var probe [1]byte
	_, err := io.ReadFull(body, probe[:])
	switch {
	case err == nil:
		return false, nil
	case errors.Is(err, io.EOF):
		return true, nil
	default:
		return false, fmt.Errorf("read request body: %w", err)
	}
}

// parseJSONBody 按 body-parser 的 strict 模式解析请求体：空体视为没有请求体，顶层不是对象或数组即为非法 JSON。
func parseJSONBody(raw []byte) (jsonBody, error) {
	if len(raw) == 0 {
		return jsonBody{}, nil
	}
	trimmed := bytes.TrimLeft(raw, " \t\n\r")
	if len(trimmed) == 0 || trimmed[0] != '{' && trimmed[0] != '[' || !json.Valid(trimmed) {
		return jsonBody{}, badRequestText(invalidJSONMessage)
	}
	if trimmed[0] == '[' {
		return jsonBody{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	if _, err := dec.Token(); err != nil {
		return jsonBody{}, badRequestText(invalidJSONMessage)
	}
	body := jsonBody{fields: map[string]json.RawMessage{}}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return jsonBody{}, badRequestText(invalidJSONMessage)
		}
		key, ok := tok.(string)
		if !ok {
			return jsonBody{}, badRequestText(invalidJSONMessage)
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return jsonBody{}, badRequestText(invalidJSONMessage)
		}
		if _, seen := body.fields[key]; !seen {
			body.keys = append(body.keys, key)
		}
		body.fields[key] = value
	}
	body.keys = jsPropertyOrder(body.keys)
	return body, nil
}

// isJSONContentType 判断 Content-Type 的媒体类型是否为 application/json 或 application/*+json，忽略参数。
func isJSONContentType(value string) bool {
	if value == "" {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(value)
	if err != nil && !errors.Is(err, mime.ErrInvalidMediaParameter) {
		return false
	}
	subtype, ok := strings.CutPrefix(mediaType, "application/")
	return ok && (subtype == "json" || len(subtype) > len("+json") && strings.HasSuffix(subtype, "+json"))
}

// jsPropertyOrder 按 JavaScript 对象属性的枚举顺序排列键：数组下标形式的键按数值升序在前，其余保持插入顺序。
func jsPropertyOrder(keys []string) []string {
	var indexes, others []string
	for _, k := range keys {
		if isArrayIndex(k) {
			indexes = append(indexes, k)
		} else {
			others = append(others, k)
		}
	}
	slices.SortFunc(indexes, func(a, b string) int {
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		switch {
		case a < b:
			return -1
		case a > b:
			return 1
		}
		return 0
	})
	return append(indexes, others...)
}

// isArrayIndex 判断键是否为规范十进制形式、小于 2^32-1 的数组下标。
func isArrayIndex(k string) bool {
	if k == "" || len(k) > 1 && k[0] == '0' {
		return false
	}
	n, err := strconv.ParseUint(k, 10, 64)
	return err == nil && n < 1<<32-1
}

// raw 返回字段的原始 JSON 值，字段不存在时 ok 为 false。
func (b jsonBody) raw(name string) (json.RawMessage, bool) {
	v, ok := b.fields[name]
	return v, ok
}

// has 判断字段是否出现在请求体中，值为 null 也算出现。
func (b jsonBody) has(name string) bool {
	_, ok := b.fields[name]
	return ok
}

// stringField 返回字段的字符串值，字段缺失、为 null 或不是字符串时 ok 为 false。
func (b jsonBody) stringField(name string) (string, bool) {
	raw, ok := b.fields[name]
	if !ok || len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return s, true
}

// requireStrings 依次读取必填字符串字段，任一缺失、为 null 或不是字符串时返回列出全部问题字段的 400。
func requireStrings(b jsonBody, fields ...requiredString) ([]string, error) {
	values := make([]string, len(fields))
	var problems []string
	for i, f := range fields {
		v, ok := b.stringField(f.name)
		if !ok {
			problems = append(problems, f.message)
			continue
		}
		values[i] = v
	}
	if problems != nil {
		return nil, badRequest(problems...)
	}
	return values, nil
}
