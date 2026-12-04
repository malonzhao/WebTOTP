package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"testing"
)

// jsonBodyFuzzSeeds 是 FuzzParseJSONBody 的种子及期望的键顺序，nil 表示期望 invalidJSONMessage 错误，空切片表示没有字段。
var jsonBodyFuzzSeeds = map[string][]string{
	`{"username":`:                    nil,
	`"str"`:                           nil,
	`42`:                              nil,
	"  \n ":                           nil,
	`{"username":"admin",}`:           nil,
	`nope`:                            nil,
	`{`:                               nil,
	`{"currentPassword":`:             nil,
	`[1,`:                             nil,
	`{"name":"x"`:                     nil,
	`{"name"}`:                        nil,
	`null`:                            nil,
	`{"ids":[}`:                       nil,
	"\ufeff" + `{"username":"admin"}`: nil,
	``:                                {},
	`[1,2]`:                           {},
	`{}`:                              {},
	`{"username":"admin","password":"wrong"}`:                {"username", "password"},
	`{"username":"admin","password":"admin123"}`:             {"username", "password"},
	`{"b":1,"10":2,"a":3,"2":4,"01":5,"b":6,"4294967295":7}`: {"2", "10", "b", "a", "01", "4294967295"},
}

func FuzzParseJSONBody(f *testing.F) {
	for raw := range jsonBodyFuzzSeeds {
		f.Add([]byte(raw))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		body, err := parseJSONBody(raw)
		if want, ok := jsonBodyFuzzSeeds[string(raw)]; ok {
			if (want == nil) != (err != nil) || want != nil && !slices.Equal(body.keys, want) {
				t.Fatalf("parseJSONBody(%q) = keys %q, %v; want %q", raw, body.keys, err, want)
			}
		}
		trimmed := bytes.TrimLeft(raw, " \t\n\r")
		acceptable := len(raw) == 0 || len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid(raw)
		if err != nil {
			var he *httpError
			if !errors.As(err, &he) || he.status != http.StatusBadRequest || he.message != invalidJSONMessage {
				t.Fatalf("parseJSONBody(%q) error = %v, want 400 %q", raw, err, invalidJSONMessage)
			}
			if acceptable {
				t.Fatalf("parseJSONBody(%q) rejected a valid object or array: %v", raw, err)
			}
			return
		}
		if !acceptable {
			t.Fatalf("parseJSONBody(%q) accepted a body that is not a JSON object or array", raw)
		}
		if len(raw) == 0 || trimmed[0] == '[' {
			if body.fields != nil || body.keys != nil {
				t.Fatalf("parseJSONBody(%q) returned fields for a body that is not an object", raw)
			}
			return
		}
		checkJSONBodyMatchesUnmarshal(t, raw, body)
		marshaled, err := json.Marshal(body.fields)
		if err != nil {
			t.Fatalf("marshal fields of %q: %v", raw, err)
		}
		again, err := parseJSONBody(marshaled)
		if err != nil {
			t.Fatalf("parseJSONBody(%q) after round trip of %q: %v", marshaled, raw, err)
		}
		checkJSONBodyMatchesUnmarshal(t, marshaled, again)
		if !slices.Equal(sortedCopy(again.keys), sortedCopy(body.keys)) {
			t.Fatalf("round trip of %q changed keys from %q to %q", raw, body.keys, again.keys)
		}
	})
}

// checkJSONBodyMatchesUnmarshal 断言 body 的字段与 json.Unmarshal 的结果一致，且键唯一并按 JavaScript 属性枚举顺序排列。
func checkJSONBodyMatchesUnmarshal(t *testing.T, raw []byte, body jsonBody) {
	t.Helper()
	var want map[string]json.RawMessage
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatalf("json.Unmarshal(%q): %v", raw, err)
	}
	if len(body.fields) != len(want) || len(body.keys) != len(want) {
		t.Fatalf("parseJSONBody(%q) has %d fields and %d keys, want %d", raw, len(body.fields), len(body.keys), len(want))
	}
	for name, value := range want {
		got, ok := body.raw(name)
		if !ok || !sameJSON(got, value) {
			t.Fatalf("parseJSONBody(%q) field %q = %s, want %s", raw, name, got, value)
		}
	}
	seenOther := false
	for i, k := range body.keys {
		if _, ok := body.fields[k]; !ok {
			t.Fatalf("parseJSONBody(%q) key %q has no field", raw, k)
		}
		if isArrayIndex(k) {
			if seenOther || i > 0 && isArrayIndex(body.keys[i-1]) && (len(body.keys[i-1]) > len(k) || len(body.keys[i-1]) == len(k) && body.keys[i-1] >= k) {
				t.Fatalf("parseJSONBody(%q) keys %q are not in JavaScript property order", raw, body.keys)
			}
		} else {
			seenOther = true
		}
	}
}

// sameJSON 判断两段 JSON 在去掉空白后是否相同。
func sameJSON(a, b []byte) bool {
	var ca, cb bytes.Buffer
	return json.Compact(&ca, a) == nil && json.Compact(&cb, b) == nil && bytes.Equal(ca.Bytes(), cb.Bytes())
}

// sortedCopy 返回按字典序排序的副本。
func sortedCopy(s []string) []string {
	c := slices.Clone(s)
	slices.Sort(c)
	return c
}
