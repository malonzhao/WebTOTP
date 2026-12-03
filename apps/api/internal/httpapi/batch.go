package httpapi

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// maxBatchIDs 是批量验证码一次最多接受的 id 数量。
const maxBatchIDs = 200

// validateBatch 按早期版本 ValidationPipe（whitelist、forbidNonWhitelisted）对 BatchOtpDto 的规则校验请求体并返回 ids。
func validateBatch(body jsonBody) ([]string, error) {
	var problems []string
	for _, key := range body.keys {
		if key != "ids" {
			problems = append(problems, "property "+key+" should not exist")
		}
	}
	value, present := decodeLoose(body)
	items, isArray := value.([]any)
	var notEmptyEach, stringEach bool
	if isArray {
		notEmptyEach, stringEach = true, true
		for _, item := range items {
			notEmptyEach = notEmptyEach && isNotEmpty(item, true)
			_, ok := item.(string)
			stringEach = stringEach && ok
		}
	} else {
		notEmptyEach = isNotEmpty(value, present)
		_, stringEach = value.(string)
	}
	if !notEmptyEach {
		problems = append(problems, "each value in ids should not be empty")
	}
	if !stringEach {
		problems = append(problems, "each value in ids must be a string")
	}
	if !isArray || !allUnique(items) {
		problems = append(problems, "All ids's elements must be unique")
	}
	if !isArray || len(items) > maxBatchIDs {
		problems = append(problems, "ids must contain no more than 200 elements")
	}
	if !isArray || len(items) == 0 {
		problems = append(problems, "ids should not be empty")
	}
	if !isArray {
		problems = append(problems, "ids must be an array")
	}
	if problems != nil {
		return nil, badRequest(problems...)
	}
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.(string)
	}
	return ids, nil
}

// decodeLoose 解码 ids 字段，数字保留为 json.Number，字段缺失时 present 为 false。
func decodeLoose(body jsonBody) (any, bool) {
	raw, ok := body.raw("ids")
	if !ok {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, false
	}
	return value, true
}

// isNotEmpty 按 class-validator 的 isNotEmpty 判断值不是空串、null 或 undefined。
func isNotEmpty(value any, present bool) bool {
	if !present || value == nil {
		return false
	}
	s, ok := value.(string)
	return !ok || s != ""
}

// allUnique 按 JavaScript 严格相等判断数组元素互不相同，对象与数组总视为互不相同。
func allUnique(items []any) bool {
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		var key string
		switch v := item.(type) {
		case nil:
			key = "null"
		case bool:
			key = "b:" + strconv.FormatBool(v)
		case string:
			key = "s:" + v
		case json.Number:
			f, _ := strconv.ParseFloat(string(v), 64)
			if f == 0 {
				f = 0
			}
			key = "n:" + strconv.FormatFloat(f, 'g', -1, 64)
		default:
			continue
		}
		if seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}
