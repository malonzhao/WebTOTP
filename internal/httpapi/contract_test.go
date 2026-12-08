package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// replayStep 是重放时每条交互前在 waitBeforeMs 之外额外推进的时钟步长。
const replayStep = 5 * time.Millisecond

// anyString 是期望响应体中表示“任意字符串”的占位值。
const anyString = "<any string>"

// contractFile 是 contract.json 的结构。
type contractFile struct {
	Meta struct {
		RecordedAt time.Time `json:"recordedAt"`
	} `json:"meta"`
	Exchanges []exchange `json:"exchanges"`
}

// exchange 是 contract.json 中录制的一次交互。
type exchange struct {
	Name         string `json:"name"`
	WaitBeforeMs int64  `json:"waitBeforeMs"`
	Request      struct {
		Method  string            `json:"method"`
		Path    string            `json:"path"`
		Headers map[string]string `json:"headers"`
		Body    json.RawMessage   `json:"body"`
		RawBody *string           `json:"rawBody"`
	} `json:"request"`
	Capture  map[string]string `json:"capture"`
	Response struct {
		Status  int               `json:"status"`
		Headers map[string]string `json:"headers"`
		RawBody string            `json:"rawBody"`
	} `json:"response"`
}

// loadContract 读取并解析 contract.json。
func loadContract(t *testing.T) contractFile {
	t.Helper()
	raw, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatalf("read contract: %v", err)
	}
	var cf contractFile
	if err := json.Unmarshal(raw, &cf); err != nil {
		t.Fatalf("parse contract: %v", err)
	}
	return cf
}

// find 返回指定名字的交互。
func (cf contractFile) find(t *testing.T, name string) exchange {
	t.Helper()
	for _, ex := range cf.Exchanges {
		if ex.Name == name {
			return ex
		}
	}
	t.Fatalf("exchange %q not found", name)
	return exchange{}
}

// ignoredHeaders 是比较响应头时忽略的头。
var ignoredHeaders = map[string]bool{
	"date": true, "etag": true, "content-length": true, "connection": true, "keep-alive": true, "transfer-encoding": true,
}

// headerDiffs 列出 got 与录制响应头的差异：录制的头必须存在且值相等，got 不得多出录制里没有的头，skip 中的头两边都不比较。
func headerDiffs(recorded map[string]string, got http.Header, skip ...string) []string {
	skipped := map[string]bool{}
	for _, k := range skip {
		skipped[k] = true
	}
	var diffs []string
	for k, want := range recorded {
		if ignoredHeaders[k] || skipped[k] {
			continue
		}
		values := got.Values(k)
		if len(values) == 0 {
			diffs = append(diffs, fmt.Sprintf("missing header %s", k))
			continue
		}
		if v := strings.Join(values, ", "); v != want {
			diffs = append(diffs, fmt.Sprintf("header %s = %q, want %q", k, v, want))
		}
	}
	for k := range got {
		lk := strings.ToLower(k)
		if ignoredHeaders[lk] || skipped[lk] {
			continue
		}
		if _, ok := recorded[lk]; !ok {
			diffs = append(diffs, fmt.Sprintf("unexpected header %s: %q", lk, got.Get(k)))
		}
	}
	sort.Strings(diffs)
	return diffs
}

// volatileKeys 是值随运行而变、只比较类型的键。
var volatileKeys = map[string]bool{
	"id": true, "createdAt": true, "updatedAt": true, "accessToken": true, "refreshToken": true,
	"token": true, "serverTime": true, "expiresAt": true, "expiresIn": true,
}

// stableForLegacyRecords 是在原始 legacy.db 记录上不会变化、因此仍要求相等的易变键。
var stableForLegacyRecords = map[string]bool{"createdAt": true}

// removedKeys 是相对 v1.1.0 有意从响应对象中移除的键及其原因。
var removedKeys = map[string]string{
	"encryptedSecret": "totp-bindings “Create binding” and “List own bindings with search and pagination”: binding responses no longer contain encryptedSecret, which no client reads and which helps an offline attack on a weak ENCRYPTION_KEY",
	"accountName":     "totp-bindings “Binding responses omit account names”: the list, a created binding, and an updated binding no longer contain accountName; only a reveal with a grant returns it",
	"token":           "totp-bindings “Generate codes in batch”: batch items keep only the id of each available binding and no longer carry the code; only a reveal with a grant returns a code",
}

// addedKey 是相对 v1.1.0 有意在响应对象中新增的键：录制对象中必须同时出现的键、新增值的 JSON 类型与原因。
type addedKey struct {
	alongside string
	kind      string
	reason    string
}

// addedKeys 是相对 v1.1.0 有意在响应对象中新增的键。
var addedKeys = map[string]addedKey{
	"hasSecondaryPassword": {
		alongside: "isActive",
		kind:      "boolean",
		reason:    "user-account “Read own profile”: the 200 profile body adds the boolean hasSecondaryPassword, which tells the client whether a secondary password is set",
	},
}

// bodyComparer 按重放规则递归比较两个 JSON 值，removed 与 added 非空时分别统计每个 removedKeys 键从录制中去掉的次数与每个 addedKeys 键被接受的次数。
type bodyComparer struct {
	legacyIDs map[string]bool
	removed   map[string]int
	added     map[string]int
}

// withoutRemovedKeys 返回去掉 removedKeys 所列键后的录制对象副本。
func (c bodyComparer) withoutRemovedKeys(w map[string]any) map[string]any {
	out := w
	for k := range removedKeys {
		if _, ok := w[k]; !ok {
			continue
		}
		if c.removed != nil {
			c.removed[k]++
		}
		if len(out) == len(w) {
			out = maps.Clone(w)
		}
		delete(out, k)
	}
	return out
}

// addedKeyDiffs 判断录制对象 w 中没有的键 k 是否为与 alongside 同处一个对象、类型相符的 addedKeys 键，是则计数并返回空，否则返回差异。
func (c bodyComparer) addedKeyDiffs(path, k string, w map[string]any, gv any) []string {
	added, declared := addedKeys[k]
	if _, ok := w[added.alongside]; !declared || !ok {
		return []string{fmt.Sprintf("%s.%s: unexpected key", path, k)}
	}
	if kindOf(gv) != added.kind {
		return []string{fmt.Sprintf("%s.%s: added key is %s, want %s", path, k, kindOf(gv), added.kind)}
	}
	if c.added != nil {
		c.added[k]++
	}
	return nil
}

// diff 列出 got 与 want 的差异：键集合、JSON 类型、数组长度与值都要相同，易变键只比较类型。
func (c bodyComparer) diff(path string, want, got any) []string {
	if s, ok := want.(string); ok && s == anyString {
		if _, ok := got.(string); !ok {
			return []string{fmt.Sprintf("%s: got %s, want a string", path, kindOf(got))}
		}
		return nil
	}
	if kindOf(want) != kindOf(got) {
		return []string{fmt.Sprintf("%s: got %s %v, want %s %v", path, kindOf(got), got, kindOf(want), want)}
	}
	switch w := want.(type) {
	case map[string]any:
		w = c.withoutRemovedKeys(w)
		g := got.(map[string]any)
		var diffs []string
		for k := range w {
			if _, ok := g[k]; !ok {
				diffs = append(diffs, fmt.Sprintf("%s.%s: missing", path, k))
			}
		}
		for k := range g {
			if _, ok := w[k]; ok {
				if _, declared := addedKeys[k]; declared {
					diffs = append(diffs, fmt.Sprintf("%s.%s: declared as added but already recorded", path, k))
				}
				continue
			}
			diffs = append(diffs, c.addedKeyDiffs(path, k, w, g[k])...)
		}
		legacyRecord := false
		if id, ok := w["id"].(string); ok && c.legacyIDs[id] {
			legacyRecord = true
		}
		keys := make([]string, 0, len(w))
		for k := range w {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			gv, ok := g[k]
			if !ok {
				continue
			}
			wv := w[k]
			if volatileKeys[k] {
				strict := false
				if s, ok := wv.(string); ok && k == "id" && c.legacyIDs[s] {
					strict = true
				}
				if legacyRecord && stableForLegacyRecords[k] {
					strict = true
				}
				if !strict {
					if kindOf(wv) != kindOf(gv) {
						diffs = append(diffs, fmt.Sprintf("%s.%s: got %s, want %s", path, k, kindOf(gv), kindOf(wv)))
					}
					continue
				}
			}
			diffs = append(diffs, c.diff(path+"."+k, wv, gv)...)
		}
		return diffs
	case []any:
		g := got.([]any)
		if len(w) != len(g) {
			return []string{fmt.Sprintf("%s: got %d elements, want %d", path, len(g), len(w))}
		}
		var diffs []string
		for i := range w {
			diffs = append(diffs, c.diff(path+"."+strconv.Itoa(i), w[i], g[i])...)
		}
		return diffs
	default:
		if want != got {
			return []string{fmt.Sprintf("%s: got %v, want %v", path, got, want)}
		}
		return nil
	}
}

// kindOf 返回 JSON 值的类型名。
func kindOf(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case float64:
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	default:
		return fmt.Sprintf("%T", v)
	}
}

// bodyDiffs 比较两段响应体文本：都为空视为相同，否则都必须是 JSON 并按 bodyComparer 比较。
func (c bodyComparer) bodyDiffs(want, got string) []string {
	if want == "" || got == "" {
		if want != got {
			return []string{fmt.Sprintf("body: got %q, want %q", truncate(got), truncate(want))}
		}
		return nil
	}
	var w, g any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		return []string{fmt.Sprintf("body: expected body is not JSON: %v", err)}
	}
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		return []string{fmt.Sprintf("body: response is not JSON: %v: %q", err, truncate(got))}
	}
	return c.diff("body", w, g)
}

// truncate 截短过长的文本以便输出。
func truncate(s string) string {
	if len(s) > 300 {
		return s[:300] + "..."
	}
	return s
}

// templatePattern 匹配录制文件中的 {{name}} 占位符。
var templatePattern = regexp.MustCompile(`\{\{([A-Za-z0-9_]+)\}\}`)

// expand 用已捕获的变量展开占位符，jsonEscape 为真时按 JSON 字符串内容转义变量值。
func expand(t *testing.T, s string, vars map[string]string, jsonEscape bool) string {
	t.Helper()
	return templatePattern.ReplaceAllStringFunc(s, func(m string) string {
		name := templatePattern.FindStringSubmatch(m)[1]
		v, ok := vars[name]
		if !ok {
			t.Fatalf("template variable %q has not been captured", name)
		}
		if jsonEscape {
			b, _ := json.Marshal(v)
			return string(b[1 : len(b)-1])
		}
		return v
	})
}

// capturePath 按点路径从解析后的响应体中取出字符串值。
func capturePath(body any, path string) (string, bool) {
	cur := body
	for _, part := range strings.Split(path, ".") {
		switch node := cur.(type) {
		case map[string]any:
			cur = node[part]
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(node) {
				return "", false
			}
			cur = node[i]
		default:
			return "", false
		}
	}
	s, ok := cur.(string)
	return s, ok
}

// expectedDiff 是一条交互的预期差异：Go 的状态码与响应体，以及它的归属。
type expectedDiff struct {
	status int
	body   string
	origin string
}

// bindingPageBody 是 expectedDiffs 中表示“响应体为 expectedPages 所列绑定列表”的占位响应体。
const bindingPageBody = "<binding page from expectedPages>"

// bindingPage 是按 id 顺序列出的绑定列表响应体。
type bindingPage struct {
	total   int
	hasMore bool
	ids     []string
}

// legacy.db 中被重放引用的绑定 id。
const (
	adminGitLabID        = "cmx69b0k2000jy3ecww9tttpt"
	adminBitbucketID     = "cmx69b0jq000iy3eccpngiuo8"
	adminSnakeCaseID     = "cmx69b0je000hy3ec4swoad79"
	adminFiftyPercentID  = "cmx69b0j2000gy3ecwo9d53o2"
	adminCloudflareID    = "cmx69b0ir000fy3ecfbku40nq"
	adminSalesPercentID  = "cmx69b0if000ey3ecr8nojfam"
	adminDiscordID       = "cmx69b0i2000dy3ecjtjtym4e"
	adminMyUnderscoreID  = "cmx69b0hr000cy3ecr6q2ctpe"
	adminMyPercentNameID = "cmx69b0hf000by3ecnnoyr252"
	aliceBitbucketID     = "cmx69b0kt000ly3ec1l63l8ju"
	aliceGitHubID        = "cmx69b0kg000ky3ecbgsjtx3y"
)

// adminBindingsNewestFirst 是 admin 在 legacy.db 中的全部绑定按创建时间从新到旧的 id。
var adminBindingsNewestFirst = []string{
	adminGitLabID, adminBitbucketID, adminSnakeCaseID, adminFiftyPercentID, adminCloudflareID, adminSalesPercentID,
	adminDiscordID, adminMyUnderscoreID, adminMyPercentNameID, adminAWSID, adminGoogleID, adminOctocatID,
}

// aliceBindingsNewestFirst 是 alice 在 legacy.db 中的全部绑定按创建时间从新到旧的 id。
var aliceBindingsNewestFirst = []string{aliceSlackBindingID, aliceBitbucketID, aliceGitHubID}

// bitbucketPlatformBody 是 legacy.db 中 Bitbucket 平台的响应体。
const bitbucketPlatformBody = `{"id":"` + bitbucketPlatformID + `","name":"Bitbucket","createdAt":"2026-12-02T15:04:14.409Z","updatedAt":"2026-12-02T15:04:14.409Z"}`

// retainedBindings 是 Bitbucket 上录制中没有响应对象的两条 legacy.db 绑定。
var retainedBindings = map[string]string{
	adminBitbucketID: `{"id":"` + adminBitbucketID + `","userId":"` + adminID + `","platformId":"` + bitbucketPlatformID + `",` +
		`"createdAt":"2026-12-02T15:04:14.726Z","updatedAt":"2026-12-02T15:04:14.726Z","platform":` + bitbucketPlatformBody + `}`,
	aliceBitbucketID: `{"id":"` + aliceBitbucketID + `","userId":"` + aliceID + `","platformId":"` + bitbucketPlatformID + `",` +
		`"createdAt":"2026-12-02T15:04:14.766Z","updatedAt":"2026-12-02T15:04:14.766Z","platform":` + bitbucketPlatformBody + `}`,
}

// recordedBindings 收集录制的列表响应中出现过的绑定对象并补上 retainedBindings，按 id 索引，去掉 removedKeys 所列的键。
func (cf contractFile) recordedBindings(t *testing.T) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	add := func(obj map[string]any) {
		for k := range removedKeys {
			delete(obj, k)
		}
		out[obj["id"].(string)] = obj
	}
	for _, ex := range cf.Exchanges {
		var body struct {
			Data []map[string]any `json:"data"`
		}
		if json.Unmarshal([]byte(ex.Response.RawBody), &body) != nil {
			continue
		}
		for _, obj := range body.Data {
			add(obj)
		}
	}
	for id, raw := range retainedBindings {
		var obj map[string]any
		if err := json.Unmarshal([]byte(raw), &obj); err != nil {
			t.Fatalf("retained binding %s: %v", id, err)
		}
		add(obj)
	}
	return out
}

// body 用 recorded 中的绑定对象生成绑定列表响应体文本。
func (p bindingPage) body(t *testing.T, recorded map[string]map[string]any) string {
	t.Helper()
	data := make([]any, 0, len(p.ids))
	for _, id := range p.ids {
		obj, ok := recorded[id]
		if !ok {
			t.Fatalf("binding %s has no recorded response object", id)
		}
		data = append(data, obj)
	}
	b, err := json.Marshal(map[string]any{"data": data, "total": p.total, "hasMore": p.hasMore})
	if err != nil {
		t.Fatalf("encode binding page: %v", err)
	}
	return string(b)
}

// 预期差异的归属说明。
const (
	row1      = "decision 4 row 1 (required field absent or wrongly typed; absent, non-object, or non-JSON body)"
	row2      = "decision 4 row 2 (binding with an unknown platformId)"
	row3      = "decision 4 row 3 (page or limit not a positive decimal integer)"
	row4      = "decision 4 row 4 (platform rename with an unknown extra field)"
	row5      = "decision 4 row 5 (refresh or logout without a request body)"
	jsonText  = "invalid JSON 400 text"
	fromRow4  = "consequence of decision 4 row 4 at platform-rename-extra-field: the rename succeeded"
	emptyBody = ""

	earlierReleaseToken = "user-auth “Tokens issued by an earlier release”: a v1.2.0 token has no typ, jti, or sv and is rejected with 401; the replay no longer writes its hash back as the stored refresh token"
	passwordChangeBody  = "user-account “Change password”: the response adds a new accessToken and refreshToken after message for the client that made the change"
	limitCap            = "api-conventions “Malformed requests are rejected with status 400”: limit greater than 100 is rejected"
	nonJSONBody         = "api-conventions “API routes live under the /api prefix”: a non-empty body whose Content-Type is not JSON is rejected with 415"

	platformInUse  = "platform-catalog “Delete a platform that no binding uses”: Bitbucket still has bindings of admin and alice, so the deletion answers 409 and deletes nothing"
	keptPlatform   = "consequence of platform-delete-with-bindings: the refused deletion keeps Bitbucket, so it is still found"
	keptBindings   = "consequence of platform-delete-with-bindings: the refused deletion keeps the Bitbucket bindings of admin (octocat) and alice (alice-bb), so they are still listed and counted"
	literalSearch  = "totp-bindings “Search characters are literal”: % and _ in search match only themselves instead of acting as LIKE wildcards"
	secretTooShort = "totp-bindings “Secret input is validated”: the empty secret has fewer than 16 Base32 characters after normalization and is rejected with 400"
	batchPartial   = "totp-bindings “Generate codes in batch”: the batch always answers 200 with items for the available bindings and an unavailable list of the other ids in request order, not_found for unknown and foreign ids alike and undecryptable for secrets that do not decrypt, so one bad binding no longer hides the others"
	singleCodeGone = "totp-bindings removes “Generate a single code”: POST /api/user-platforms/{id}/otp returned a code without the secondary password, so it falls through to the 404 for unknown routes for every id; POST /api/user-platforms/{id}/reveal with a grant replaces it"
)

// singleCodeGoneBody 返回已删除的单码路由对绑定 id 的 404 响应体文本，id 可以是占位符。
func singleCodeGoneBody(id string) string {
	return `{"message":"Cannot POST /user-platforms/` + id + `/otp","error":"Not Found","statusCode":404}`
}

// platformInUseBody 是删除仍被绑定引用的平台时的 409 响应体文本。
const platformInUseBody = `{"message":"Platform is in use by one or more accounts","error":"Conflict","statusCode":409}`

// validationBody 返回 message 为字符串数组的 400 响应体文本。
func validationBody(messages ...string) string {
	b, _ := encodeJSON(errorBody{Message: messages, Error: "Bad Request", StatusCode: 400})
	return string(b)
}

// invalidJSONBody 是非法 JSON 时的期望响应体，message 文本不要求与 V8 相同。
var invalidJSONBody = `{"message":"` + anyString + `","error":"Bad Request","statusCode":400}`

// pageBody、limitBody 与 limitCapBody 是分页参数不合法时的期望响应体。
var (
	pageBody     = validationBody("page must be a positive integer")
	limitBody    = validationBody("limit must be a positive integer")
	limitCapBody = validationBody("limit must not be greater than 100")
)

// unsupportedMediaTypeBody 是非空请求体的 Content-Type 不是 JSON 时的 415 响应体文本。
const unsupportedMediaTypeBody = `{"message":"Content-Type must be application/json","error":"Unsupported Media Type","statusCode":415}`

// guardRejectionBody 是 bearer 鉴权失败时的响应体文本。
const guardRejectionBody = `{"message":"Unauthorized","statusCode":401}`

// batchCodesBody 返回批量验证码的期望响应体文本，items 为可用 id，unavailable 为 id 与原因交替的序列，token、serverTime 与 expiresAt 只比较类型。
func batchCodesBody(items []string, unavailable ...string) string {
	view := batchView{Items: []batchItemView{}, Unavailable: []batchUnavailableView{}}
	for _, id := range items {
		view.Items = append(view.Items, batchItemView{ID: id})
	}
	for i := 0; i+1 < len(unavailable); i += 2 {
		view.Unavailable = append(view.Unavailable, batchUnavailableView{ID: unavailable[i], Reason: unavailable[i+1]})
	}
	b, _ := encodeJSON(view)
	return string(b)
}

// expectedDiffs 是重放中允许且必须出现的全部差异，键为交互名。
var expectedDiffs = map[string]expectedDiff{
	"login-invalid-json":                  {400, invalidJSONBody, jsonText},
	"login-json-scalar":                   {400, invalidJSONBody, jsonText + " (body-parser strict mode rejects a top-level scalar)"},
	"login-json-array":                    {400, validationBody("Username must be a string", "Password must be a string"), row1},
	"login-no-body":                       {400, validationBody("Username must be a string", "Password must be a string"), row1},
	"login-text-plain":                    {415, unsupportedMediaTypeBody, nonJSONBody},
	"login-missing-password":              {400, validationBody("Password must be a string"), row1},
	"login-missing-username":              {400, validationBody("Username must be a string"), row1},
	"login-numeric-username":              {400, validationBody("Username must be a string"), row1},
	"login-unknown-user-missing-password": {400, validationBody("Password must be a string"), row1},
	"login-empty-object":                  {400, validationBody("Username must be a string", "Password must be a string"), row1},
	"login-null-password":                 {400, validationBody("Password must be a string"), row1},
	"refresh-no-body":                     {401, `{"message":"Invalid token","error":"Unauthorized","statusCode":401}`, row5},
	"logout-no-body":                      {200, emptyBody, row5},
	"password-empty-object": {400, validationBody(
		"Current password must be a string", "New password must be a string", "Confirm password must be a string"), row1},
	"password-numeric-current":             {400, validationBody("Current password must be a string"), row1},
	"username-missing-field":               {400, validationBody("Username must be a string"), row1},
	"username-numeric":                     {400, validationBody("Username must be a string"), row1},
	"platforms-list-page-abc":              {400, pageBody, row3},
	"platforms-list-limit-0":               {400, limitBody, row3},
	"platforms-list-page-negative":         {400, pageBody, row3},
	"platforms-list-page-fraction":         {400, pageBody, row3},
	"platforms-list-page-trailing-letters": {400, pageBody, row3},
	"platforms-list-page-empty":            {400, pageBody, row3},
	"platforms-list-page-0":                {400, pageBody, row3},
	"platforms-list-limit-abc":             {400, limitBody, row3},
	"platform-create-missing-name":         {400, validationBody("Platform name must be a string"), row1},
	"platform-create-numeric-name":         {400, validationBody("Platform name must be a string"), row1},
	"platform-rename-numeric":              {400, validationBody("Platform name must be a string"), row1},
	"platform-rename-null":                 {400, validationBody("Platform name must be a string"), row1},
	"platform-rename-extra-field": {200,
		`{"id":"{{newPlatformId}}","name":"Notion Extra","createdAt":"","updatedAt":""}`, row4},
	"platform-get-after-extra-field-rename": {200,
		`{"id":"{{newPlatformId}}","name":"Notion Extra","createdAt":"","updatedAt":""}`, fromRow4},
	"bindings-list-page-abc":              {400, pageBody, row3},
	"bindings-list-limit-0":               {400, limitBody, row3},
	"bindings-list-limit-negative":        {400, limitBody, row3},
	"bindings-list-page-fraction":         {400, pageBody, row3},
	"bindings-list-page-0":                {400, pageBody, row3},
	"bindings-list-page-negative":         {400, pageBody, row3},
	"bindings-list-limit-abc":             {400, limitBody, row3},
	"bindings-list-page-trailing-letters": {400, pageBody, row3},
	"binding-create-unknown-platform":     {404, `{"message":"Platform not found","error":"Not Found","statusCode":404}`, row2},
	"binding-create-missing-platform-id":  {400, validationBody("Platform ID must be a string"), row1},
	"binding-create-missing-account-name": {400, validationBody("Account name must be a string"), row1},
	"binding-create-missing-secret":       {400, validationBody("OTP secret must be a string"), row1},
	"binding-create-numeric-secret":       {400, validationBody("OTP secret must be a string"), row1},
	"refresh-alice-golden-token":          {401, `{"message":"Invalid token","error":"Unauthorized","statusCode":401}`, earlierReleaseToken},
	"profile-alice-golden-token":          {401, guardRejectionBody, earlierReleaseToken},
	"password-success-weak": {200,
		`{"message":"Password updated successfully","accessToken":"` + anyString + `","refreshToken":"` + anyString + `"}`, passwordChangeBody},
	"platforms-list-limit-1000":            {400, limitCapBody, limitCap},
	"platform-delete-with-bindings":        {409, platformInUseBody, platformInUse},
	"platform-get-deleted":                 {200, bitbucketPlatformBody, keptPlatform},
	"bindings-admin-after-platform-delete": {200, bindingPageBody, keptBindings},
	"bindings-alice-after-platform-delete": {200, bindingPageBody, keptBindings},
	"bindings-list-default":                {200, bindingPageBody, keptBindings},
	"bindings-list-limit-2":                {200, bindingPageBody, keptBindings},
	"bindings-list-page-2-limit-2":         {200, bindingPageBody, keptBindings},
	"bindings-list-beyond-end":             {200, bindingPageBody, keptBindings},
	"bindings-list-alice":                  {200, bindingPageBody, keptBindings},
	"bindings-search-percent-encoded":      {200, bindingPageBody, literalSearch},
	"bindings-search-percent-raw":          {200, bindingPageBody, literalSearch},
	"bindings-search-underscore":           {200, bindingPageBody, literalSearch},
	"bindings-search-my-underscore-name":   {200, bindingPageBody, literalSearch},
	"bindings-search-my-percent-name":      {200, bindingPageBody, literalSearch},
	"binding-create-empty-secret":          {400, validationBody(secretLengthMessage), secretTooShort},
	"binding-otp-empty-secret":             {404, singleCodeGoneBody("{{emptySecretBindingId}}"), singleCodeGone},
	"binding-otp-own":                      {404, singleCodeGoneBody(adminOctocatID), singleCodeGone},
	"binding-otp-unknown":                  {404, singleCodeGoneBody(unknownID), singleCodeGone},
	"binding-otp-other-user":               {404, singleCodeGoneBody(aliceSlackBindingID), singleCodeGone},
	"binding-otp-undecryptable":            {404, singleCodeGoneBody(bobUndecryptableID), singleCodeGone},
	"batch-own-three":                      {200, batchCodesBody([]string{adminOctocatID, adminGoogleID, adminAWSID}), batchPartial},
	"batch-with-unknown":                   {200, batchCodesBody([]string{adminOctocatID}, unknownID, unavailableNotFound), batchPartial},
	"batch-with-other-user":                {200, batchCodesBody([]string{adminOctocatID}, aliceSlackBindingID, unavailableNotFound), batchPartial},
	"batch-undecryptable":                  {200, batchCodesBody(nil, bobUndecryptableID, unavailableUndecryptable), batchPartial},
}

// expectedPages 是 expectedDiffs 中响应体为 bindingPageBody 的交互所期望的绑定列表，键为交互名。
var expectedPages = map[string]bindingPage{
	"bindings-admin-after-platform-delete": {12, false, adminBindingsNewestFirst},
	"bindings-alice-after-platform-delete": {3, false, aliceBindingsNewestFirst},
	"bindings-list-default":                {12, false, adminBindingsNewestFirst},
	"bindings-list-limit-2":                {12, true, adminBindingsNewestFirst[:2]},
	"bindings-list-page-2-limit-2":         {12, true, adminBindingsNewestFirst[2:4]},
	"bindings-list-beyond-end":             {12, false, nil},
	"bindings-list-alice":                  {3, false, aliceBindingsNewestFirst},
	"bindings-search-percent-encoded":      {3, false, []string{adminFiftyPercentID, adminSalesPercentID, adminMyPercentNameID}},
	"bindings-search-percent-raw":          {3, false, []string{adminFiftyPercentID, adminSalesPercentID, adminMyPercentNameID}},
	"bindings-search-underscore":           {3, false, []string{adminSnakeCaseID, adminFiftyPercentID, adminMyUnderscoreID}},
	"bindings-search-my-underscore-name":   {1, false, []string{adminMyUnderscoreID}},
	"bindings-search-my-percent-name":      {1, false, []string{adminMyPercentNameID}},
}

// captureSubstitutes 是声明了差异、因而不再捕获的交互为后续交互提供的变量值，键为交互名。
var captureSubstitutes = map[string]map[string]string{
	"binding-create-empty-secret": {"emptySecretBindingId": unknownID},
}

// headerChange 是一个响应头相对录制的有意改变：录制值、Go 的取值与原因。
type headerChange struct {
	recorded string
	want     string
	reason   string
}

// intendedHeaderChanges 是每个 API 响应上相对 v1.1.0 有意改变的响应头，键为小写头名。
var intendedHeaderChanges = map[string]headerChange{
	"content-security-policy": {
		recorded: "default-src 'self';base-uri 'self';font-src 'self' https: data:;form-action 'self';frame-ancestors 'self';img-src 'self' data:;object-src 'none';script-src 'self';script-src-attr 'none';style-src 'self' https: 'unsafe-inline';upgrade-insecure-requests",
		want:     "default-src 'self';base-uri 'self';font-src 'self' https: data:;form-action 'self';frame-ancestors 'none';img-src 'self' data:;object-src 'none';script-src 'self';script-src-attr 'none';style-src 'self' https: 'unsafe-inline';upgrade-insecure-requests",
		reason:   "api-conventions “API response headers”: framing is refused entirely, so frame-ancestors is 'none' instead of 'self'; every other directive is unchanged",
	},
	"x-frame-options": {
		recorded: "SAMEORIGIN",
		want:     "DENY",
		reason:   "api-conventions “API response headers”: framing is refused entirely, so X-Frame-Options is DENY instead of SAMEORIGIN",
	},
}

// withIntendedHeaderChanges 返回把录制响应头中 intendedHeaderChanges 所列的录制值换成 Go 取值后的副本，录制值与声明不符时测试失败。
func withIntendedHeaderChanges(t *testing.T, recorded map[string]string) map[string]string {
	t.Helper()
	out := make(map[string]string, len(recorded))
	for k, v := range recorded {
		if change, ok := intendedHeaderChanges[k]; ok {
			if v != change.recorded {
				t.Errorf("recorded header %s = %q, but the declared change expects %q", k, v, change.recorded)
			}
			v = change.want
		}
		out[k] = v
	}
	return out
}

// intendedClaimAdditions 是相对 v1.1.0 令牌 payload 有意新增的声明及其原因。
var intendedClaimAdditions = map[string]string{
	"typ": "user-auth “Token format and lifetime”: typ names the purpose, access or refresh, and a token is accepted only for that purpose",
	"jti": "user-auth “Token format and lifetime”: a random jti makes every token unique, including two issued in the same second",
	"sv":  "user-auth “Token format and lifetime”: sv carries the user's session version, so logout and password change end earlier sessions",
}

// tokenFields 是响应体中的令牌字段及其 typ 取值。
var tokenFields = map[string]string{"accessToken": "access", "refreshToken": "refresh"}

// tokenClaimDiffs 比较录制与 Go 响应体中同名令牌的声明键集合，Go 只能多出 intendedClaimAdditions 所列的键且 typ 与字段相符，返回差异与比较过的令牌数。
func tokenClaimDiffs(recordedBody, gotBody string) ([]string, int) {
	var recorded, got map[string]any
	if json.Unmarshal([]byte(recordedBody), &recorded) != nil || json.Unmarshal([]byte(gotBody), &got) != nil {
		return nil, 0
	}
	var diffs []string
	checked := 0
	for field, kind := range tokenFields {
		recordedToken, ok1 := recorded[field].(string)
		gotToken, ok2 := got[field].(string)
		if !ok1 || !ok2 {
			continue
		}
		recordedClaims, err := jwtPayload(recordedToken)
		if err != nil {
			diffs = append(diffs, fmt.Sprintf("recorded %s: %v", field, err))
			continue
		}
		gotClaims, err := jwtPayload(gotToken)
		if err != nil {
			diffs = append(diffs, fmt.Sprintf("%s: %v", field, err))
			continue
		}
		checked++
		for k := range recordedClaims {
			if _, ok := gotClaims[k]; !ok {
				diffs = append(diffs, fmt.Sprintf("%s: claim %s missing", field, k))
			}
		}
		for k := range gotClaims {
			_, inRecording := recordedClaims[k]
			_, intended := intendedClaimAdditions[k]
			if !inRecording && !intended {
				diffs = append(diffs, fmt.Sprintf("%s: undeclared claim %s", field, k))
			}
			if inRecording && intended {
				diffs = append(diffs, fmt.Sprintf("%s: claim %s is declared as added but was already recorded", field, k))
			}
		}
		for k := range intendedClaimAdditions {
			if _, ok := gotClaims[k]; !ok {
				diffs = append(diffs, fmt.Sprintf("%s: declared claim %s missing", field, k))
			}
		}
		if gotClaims["typ"] != kind {
			diffs = append(diffs, fmt.Sprintf("%s: typ = %v, want %s", field, gotClaims["typ"], kind))
		}
	}
	sort.Strings(diffs)
	return diffs, checked
}

// jwtPayload 解码 JWT 的 payload 段（不校验签名）。
func jwtPayload(token string) (map[string]any, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("not a JWT")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("decode payload: %w", err)
	}
	var claims map[string]any
	if err := json.Unmarshal(raw, &claims); err != nil {
		return nil, fmt.Errorf("parse payload: %w", err)
	}
	return claims, nil
}

// sessionEnd 声明一条交互结束了某个已捕获访问令牌所在的会话：variable 是该令牌的变量名，username 与 password 为空时从本交互的响应取新访问令牌，否则重新登录。
type sessionEnd struct {
	variable string
	username string
	password string
	reason   string
}

// sessionEnds 是相对 v1.1.0 有意结束会话的交互，键为交互名；重放确认旧访问令牌此后返回 401，再为后续交互换上新的访问令牌。
var sessionEnds = map[string]sessionEnd{
	"logout-valid-token": {
		variable: "adminAccess", username: "admin", password: "admin123",
		reason: "user-auth “Logout”: logging out with the stored refresh token ends every session of the user, so adminAccess from login-admin is rejected afterwards; the replay signs in again for the later exchanges",
	},
	"password-success-weak": {
		variable: "aliceAccess",
		reason:   "user-account “Change password”: the change ends every earlier session, so aliceAccess from login-alice is rejected afterwards; the replay continues with the returned accessToken, as the web client does",
	},
}

// limiterReset 是重放在每条交互前清空登录限流记录的有意差异说明。
const limiterReset = "user-auth “Login attempts are throttled”: the recording posts more wrong passwords for admin and from one address than the thresholds allow, so without clearing the limiter login-lang-zh and the later failed logins, and then relogin-first, would answer 429 where v1.1.0 answered 401 or 200; the replay clears the limiter before every exchange to compare each exchange with v1.1.0 on its own, and login_protection_test.go covers the throttling itself"

// longestLoginFailureStreak 按录制顺序统计每个提交用户名的连续 401 登录次数（200 登录清零），返回最长一段的用户名与次数。
func longestLoginFailureStreak(t *testing.T, exchanges []exchange) (string, int) {
	t.Helper()
	streaks := map[string]int{}
	longestUser, longest := "", 0
	for _, ex := range exchanges {
		if ex.Request.Path != "/api/auth/login" || ex.Request.Body == nil {
			continue
		}
		var creds struct {
			Username any `json:"username"`
			Password any `json:"password"`
		}
		if err := json.Unmarshal(ex.Request.Body, &creds); err != nil {
			t.Fatalf("%s: parse login body: %v", ex.Name, err)
		}
		username, userOK := creds.Username.(string)
		_, passwordOK := creds.Password.(string)
		if !userOK || !passwordOK {
			continue
		}
		switch ex.Response.Status {
		case http.StatusUnauthorized:
			streaks[username]++
			if streaks[username] > longest {
				longestUser, longest = username, streaks[username]
			}
		case http.StatusOK:
			delete(streaks, username)
		}
	}
	return longestUser, longest
}

// replayRequest 向重放服务器发送一个不在录制中的请求，token 非空时带上 bearer 头。
func replayRequest(t *testing.T, client *http.Client, method, url, token, body string) replayResult {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return replayResult{status: resp.StatusCode, header: resp.Header, body: string(data)}
}

// endSession 确认 end.variable 中的旧访问令牌已被拒绝，并返回后续交互使用的新访问令牌。
func endSession(t *testing.T, client *http.Client, baseURL string, ex exchange, end sessionEnd, got replayResult, vars map[string]string) string {
	t.Helper()
	old, ok := vars[end.variable]
	if !ok {
		t.Fatalf("%s: session variable %q has not been captured", ex.Name, end.variable)
	}
	probe := replayRequest(t, client, "GET", baseURL+"/api/users/profile", old, "")
	if probe.status != http.StatusUnauthorized || probe.body != guardRejectionBody {
		t.Errorf("%s: %s issued before the exchange still answers %d %s, want 401 (%s)", ex.Name, end.variable, probe.status, probe.body, end.reason)
	}
	source := got
	if end.username != "" {
		credentials, _ := json.Marshal(map[string]string{"username": end.username, "password": end.password})
		source = replayRequest(t, client, "POST", baseURL+"/api/auth/login", "", string(credentials))
		if source.status != http.StatusOK {
			t.Fatalf("%s: signing in again as %s answered %d %s", ex.Name, end.username, source.status, source.body)
		}
	}
	var parsed any
	if err := json.Unmarshal([]byte(source.body), &parsed); err != nil {
		t.Fatalf("%s: renewed session body is not JSON: %q", ex.Name, truncate(source.body))
	}
	token, ok := capturePath(parsed, "accessToken")
	if !ok {
		t.Fatalf("%s: renewed session has no accessToken: %s", ex.Name, truncate(source.body))
	}
	if probe := replayRequest(t, client, "GET", baseURL+"/api/users/profile", token, ""); probe.status != http.StatusOK {
		t.Fatalf("%s: renewed %s answers %d %s", ex.Name, end.variable, probe.status, probe.body)
	}
	return token
}

// legacyIDs 返回库中现有的全部用户、平台与绑定 id。
func (e *testEnv) legacyIDs() map[string]bool {
	e.t.Helper()
	ids := map[string]bool{}
	for _, table := range []string{"users", "platforms", "user_platforms"} {
		rows, err := e.raw.Query(`SELECT "id" FROM "` + table + `"`)
		if err != nil {
			e.t.Fatalf("read ids of %s: %v", table, err)
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				e.t.Fatalf("read ids of %s: %v", table, err)
			}
			ids[id] = true
		}
		if err := rows.Close(); err != nil {
			e.t.Fatalf("read ids of %s: %v", table, err)
		}
	}
	return ids
}

// replayResult 是重放一条交互得到的 Go 响应。
type replayResult struct {
	status int
	header http.Header
	body   string
}

// send 按录制内容构造并发送请求。
func send(t *testing.T, client *http.Client, baseURL string, ex exchange, vars map[string]string) replayResult {
	t.Helper()
	var body io.Reader
	switch {
	case ex.Request.RawBody != nil:
		body = strings.NewReader(expand(t, *ex.Request.RawBody, vars, false))
	case ex.Request.Body != nil:
		var compact bytes.Buffer
		if err := json.Compact(&compact, ex.Request.Body); err != nil {
			t.Fatalf("%s: compact body: %v", ex.Name, err)
		}
		body = strings.NewReader(expand(t, compact.String(), vars, true))
	}
	req, err := http.NewRequest(ex.Request.Method, baseURL+expand(t, ex.Request.Path, vars, false), body)
	if err != nil {
		t.Fatalf("%s: build request: %v", ex.Name, err)
	}
	for k, v := range ex.Request.Headers {
		req.Header.Set(k, expand(t, v, vars, false))
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s: send request: %v", ex.Name, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("%s: read response: %v", ex.Name, err)
	}
	return replayResult{status: resp.StatusCode, header: resp.Header, body: string(data)}
}

// TestContractReplay 在 legacy.db 副本上按顺序重放 contract.json 的全部交互，差异必须且只能是 expectedDiffs、removedKeys、addedKeys、intendedHeaderChanges、intendedClaimAdditions、sessionEnds 与 limiterReset 中声明的；声明了差异的交互不提供捕获。
func TestContractReplay(t *testing.T) {
	cf := loadContract(t)
	env := newEnv(t, envOptions{start: cf.Meta.RecordedAt})
	cmp := bodyComparer{legacyIDs: env.legacyIDs(), removed: map[string]int{}, added: map[string]int{}}
	recordedBindings := cf.recordedBindings(t)
	srv := httptest.NewServer(env.handler)
	defer srv.Close()
	client := srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	vars := map[string]string{}
	seen := map[string]bool{}
	headersChanged := map[string]int{}
	claimsChecked := 0
	var summary []string
	exact := 0
	for _, ex := range cf.Exchanges {
		seen[ex.Name] = true
		env.server.limiter.reset()
		env.clock.Advance(time.Duration(ex.WaitBeforeMs)*time.Millisecond + replayStep)
		got := send(t, client, srv.URL, ex, vars)
		recordedHeaders := withIntendedHeaderChanges(t, ex.Response.Headers)
		for k := range intendedHeaderChanges {
			if _, ok := ex.Response.Headers[k]; ok {
				headersChanged[k]++
			}
		}

		var actual []string
		if got.status != ex.Response.Status {
			actual = append(actual, fmt.Sprintf("status = %d, want %d", got.status, ex.Response.Status))
		}
		actual = append(actual, cmp.bodyDiffs(ex.Response.RawBody, got.body)...)
		actual = append(actual, headerDiffs(recordedHeaders, got.header)...)
		claimDiffs, checked := tokenClaimDiffs(ex.Response.RawBody, got.body)
		claimsChecked += checked
		for _, d := range claimDiffs {
			t.Errorf("%s: undeclared token claim difference: %s", ex.Name, d)
		}

		if want, declared := expectedDiffs[ex.Name]; declared {
			if len(actual) == 0 {
				t.Errorf("%s: declared as an expected difference (%s) but matches the recording", ex.Name, want.origin)
			}
			var problems []string
			if got.status != want.status {
				problems = append(problems, fmt.Sprintf("status = %d, want %d", got.status, want.status))
			}
			wantBody := want.body
			if wantBody == bindingPageBody {
				page, ok := expectedPages[ex.Name]
				if !ok {
					t.Fatalf("%s: declared with a binding page body but has no entry in expectedPages", ex.Name)
				}
				wantBody = page.body(t, recordedBindings)
			}
			problems = append(problems, cmp.bodyDiffs(expand(t, wantBody, vars, true), got.body)...)
			problems = append(problems, headerDiffs(recordedHeaders, got.header, "content-type")...)
			ct := got.header.Get("Content-Type")
			switch {
			case wantBody == emptyBody && ct != "":
				problems = append(problems, fmt.Sprintf("unexpected content-type %q on an empty body", ct))
			case wantBody != emptyBody && ct != "application/json; charset=utf-8":
				problems = append(problems, fmt.Sprintf("content-type = %q", ct))
			}
			for _, p := range problems {
				t.Errorf("%s: expected difference not as declared: %s", ex.Name, p)
			}
			for name, value := range captureSubstitutes[ex.Name] {
				if _, recordedCapture := ex.Capture[name]; !recordedCapture {
					t.Errorf("%s: substitute declared for %s, which the recording does not capture", ex.Name, name)
				}
				vars[name] = value
			}
			summary = append(summary, fmt.Sprintf("%-40s Node %d -> Go %d  %s", ex.Name, ex.Response.Status, got.status, want.origin))
		} else {
			for _, d := range actual {
				t.Errorf("%s: undeclared difference: %s", ex.Name, d)
			}
			if len(actual) == 0 {
				exact++
			}
		}

		if _, declared := expectedDiffs[ex.Name]; !declared && len(ex.Capture) > 0 {
			var parsed any
			if err := json.Unmarshal([]byte(got.body), &parsed); err != nil {
				t.Fatalf("%s: cannot capture from non-JSON body %q", ex.Name, truncate(got.body))
			}
			for name, path := range ex.Capture {
				v, ok := capturePath(parsed, path)
				if !ok {
					t.Fatalf("%s: capture %s from %s failed", ex.Name, name, path)
				}
				vars[name] = v
			}
		}

		if end, ok := sessionEnds[ex.Name]; ok {
			vars[end.variable] = endSession(t, client, srv.URL, ex, end, got, vars)
			summary = append(summary, fmt.Sprintf("%-40s ends the session of %s  %s", ex.Name, end.variable, end.reason))
		}
	}
	for name := range expectedDiffs {
		if !seen[name] {
			t.Errorf("expected difference declared for unknown exchange %q", name)
		}
	}
	for name := range sessionEnds {
		if !seen[name] {
			t.Errorf("session end declared for unknown exchange %q", name)
		}
	}
	for name := range expectedPages {
		if expectedDiffs[name].body != bindingPageBody {
			t.Errorf("expected page declared for %q, whose expected difference does not use bindingPageBody", name)
		}
	}
	for name := range captureSubstitutes {
		if _, declared := expectedDiffs[name]; !declared {
			t.Errorf("capture substitutes declared for %q, which has no expected difference", name)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(intendedHeaderChanges)) {
		change := intendedHeaderChanges[k]
		if headersChanged[k] == 0 {
			t.Errorf("header change declared for %s but no recorded response carries it", k)
		}
		summary = append(summary, fmt.Sprintf("%-40s %q -> %q on %d responses  %s", k, change.recorded, change.want, headersChanged[k], change.reason))
	}
	if claimsChecked == 0 {
		t.Errorf("no recorded token was compared with an issued one")
	}
	for _, k := range slices.Sorted(maps.Keys(removedKeys)) {
		if cmp.removed[k] == 0 {
			t.Errorf("key %s is declared as removed but no recorded response object carries it", k)
		}
		summary = append(summary, fmt.Sprintf("%-40s removed from %d recorded response objects  %s", "key "+k, cmp.removed[k], removedKeys[k]))
	}
	for _, k := range slices.Sorted(maps.Keys(addedKeys)) {
		if cmp.added[k] == 0 {
			t.Errorf("key %s is declared as added but no response object carries it", k)
		}
		summary = append(summary, fmt.Sprintf("%-40s added to %d response objects  %s", "key "+k, cmp.added[k], addedKeys[k].reason))
	}
	streakUser, streak := longestLoginFailureStreak(t, cf.Exchanges)
	if streak <= usernameFailureThreshold {
		t.Errorf("limiter reset declared but no submitted username fails more than %d logins in a row in the recording (longest: %q with %d); the limiterReset declaration is stale", usernameFailureThreshold, streakUser, streak)
	}
	summary = append(summary, fmt.Sprintf("%-40s cleared before each exchange; %q fails %d logins in a row in the recording  %s", "login limiter", streakUser, streak, limiterReset))
	for _, k := range slices.Sorted(maps.Keys(intendedClaimAdditions)) {
		reason := intendedClaimAdditions[k]
		summary = append(summary, fmt.Sprintf("%-40s added to %d issued tokens  %s", "claim "+k, claimsChecked, reason))
	}
	t.Logf("replayed %d exchanges: %d identical to the recording, %d declared differences", len(cf.Exchanges), exact, len(summary))
	for _, line := range summary {
		t.Log(line)
	}
}

// TestContractComparer 确认重放的比较规则能发现键、类型、值、长度与响应头的差异。
func TestContractComparer(t *testing.T) {
	cmp := bodyComparer{legacyIDs: map[string]bool{"legacy-1": true}}
	cases := []struct {
		name      string
		want, got string
		diffs     int
	}{
		{"identical", `{"a":1,"b":[true,null]}`, `{"b":[true,null],"a":1}`, 0},
		{"missing key", `{"a":1,"b":2}`, `{"a":1}`, 1},
		{"extra key", `{"a":1}`, `{"a":1,"b":2}`, 1},
		{"type", `{"a":"1"}`, `{"a":1}`, 1},
		{"value", `{"a":"x"}`, `{"a":"y"}`, 1},
		{"array length", `{"a":[1,2]}`, `{"a":[1]}`, 1},
		{"volatile new id", `{"id":"new-1","createdAt":"t1"}`, `{"id":"new-2","createdAt":"t2"}`, 0},
		{"volatile type", `{"serverTime":"1700000000000"}`, `{"serverTime":1700000000000}`, 1},
		{"legacy id kept", `{"id":"legacy-1"}`, `{"id":"legacy-2"}`, 1},
		{"legacy createdAt kept", `{"id":"legacy-1","createdAt":"t1","updatedAt":"u1"}`, `{"id":"legacy-1","createdAt":"t2","updatedAt":"u2"}`, 1},
		{"any string", `{"message":"` + anyString + `"}`, `{"message":"whatever"}`, 0},
		{"any string type", `{"message":"` + anyString + `"}`, `{"message":["x"]}`, 1},
		{"empty bodies", ``, ``, 0},
		{"empty vs JSON", ``, `{}`, 1},
		{"removed key absent", `{"id":"new-1","encryptedSecret":"a:b:c"}`, `{"id":"new-2"}`, 0},
		{"removed key still sent", `{"id":"new-1","encryptedSecret":"a:b:c"}`, `{"id":"new-2","encryptedSecret":"a:b:c"}`, 1},
		{"removed key nested", `{"data":[{"encryptedSecret":"a:b:c","a":1}]}`, `{"data":[{"a":1}]}`, 0},
		{"added key", `{"id":"new-1","isActive":true}`, `{"id":"new-2","isActive":true,"hasSecondaryPassword":false}`, 0},
		{"added key wrong type", `{"isActive":true}`, `{"isActive":true,"hasSecondaryPassword":"false"}`, 1},
		{"added key outside its object", `{"name":"x"}`, `{"name":"x","hasSecondaryPassword":false}`, 1},
		{"added key already recorded", `{"isActive":true,"hasSecondaryPassword":false}`, `{"isActive":true,"hasSecondaryPassword":false}`, 1},
	}
	for _, tc := range cases {
		if got := cmp.bodyDiffs(tc.want, tc.got); len(got) != tc.diffs {
			t.Errorf("%s: diffs = %v, want %d", tc.name, got, tc.diffs)
		}
	}
	recorded := map[string]string{"x-a": "1", "date": "d", "content-type": "json"}
	got := http.Header{"X-A": {"1"}, "Date": {"other"}, "Content-Type": {"json"}}
	if d := headerDiffs(recorded, got); len(d) != 0 {
		t.Errorf("headerDiffs on equal headers = %v", d)
	}
	got.Set("X-Extra", "1")
	got.Set("X-A", "2")
	if d := headerDiffs(recorded, got); len(d) != 2 {
		t.Errorf("headerDiffs = %v, want a value and an extra-header difference", d)
	}
	got.Del("X-A")
	if d := headerDiffs(recorded, got, "x-extra"); len(d) != 1 {
		t.Errorf("headerDiffs = %v, want only the missing header", d)
	}
}
