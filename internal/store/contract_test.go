package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

// contractExchange 是 contract.json 中的一条录制。
type contractExchange struct {
	Name    string `json:"name"`
	Request struct {
		Path string `json:"path"`
	} `json:"request"`
	Response struct {
		Status int             `json:"status"`
		Body   json.RawMessage `json:"body"`
	} `json:"response"`
}

// listBody 是平台列表与绑定列表录制的响应体。
type listBody struct {
	Platforms []struct {
		ID string `json:"id"`
	} `json:"platforms"`
	Data []struct {
		ID string `json:"id"`
	} `json:"data"`
	Total   int   `json:"total"`
	HasMore *bool `json:"hasMore"`
}

// loadContract 按名称索引 contract.json 的录制。
func loadContract(t *testing.T) map[string]contractExchange {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/contract.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Exchanges []contractExchange `json:"exchanges"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string]contractExchange{}
	for _, ex := range doc.Exchanges {
		out[ex.Name] = ex
	}
	return out
}

// recorded 返回指定录制及其列表响应体，缺失或状态不是 200 时让测试失败。
func recorded(t *testing.T, contract map[string]contractExchange, name string) (contractExchange, listBody) {
	t.Helper()
	ex, ok := contract[name]
	if !ok {
		t.Fatalf("contract.json has no exchange %q", name)
	}
	if ex.Response.Status != 200 {
		t.Fatalf("%s: recorded status %d", name, ex.Response.Status)
	}
	var body listBody
	if err := json.Unmarshal(ex.Response.Body, &body); err != nil {
		t.Fatalf("%s: decode body: %v", name, err)
	}
	return ex, body
}

func TestPlatformListMatchesContract(t *testing.T) {
	contract := loadContract(t)
	db := openLegacy(t, nil)
	ctx := context.Background()
	tests := []struct {
		name          string
		limit, offset int
	}{
		{"platforms-list-default", 10, 0},
		{"platforms-list-page-2", 10, 10},
		{"platforms-list-page-99", 10, 980},
		{"platforms-list-limit-1000", 1000, 0},
		{"platforms-list-as-alice", 100, 0},
	}
	for _, tc := range tests {
		_, body := recorded(t, contract, tc.name)
		want := []string{}
		for _, p := range body.Platforms {
			want = append(want, p.ID)
		}
		got, total, err := db.ListPlatforms(ctx, tc.limit, tc.offset)
		if err != nil {
			t.Fatal(err)
		}
		if total != body.Total || !reflect.DeepEqual(ids(got), want) {
			t.Errorf("%s: got %v (total %d), recorded %v (total %d)", tc.name, ids(got), total, want, body.Total)
		}
	}
}

func TestBindingListMatchesContract(t *testing.T) {
	contract := loadContract(t)
	db := openLegacy(t, nil)
	ctx := context.Background()
	if err := db.DeletePlatform(ctx, legacyBitbucketID); !errors.Is(err, ErrInUse) {
		t.Fatalf("platform-delete-with-bindings: err = %v, want ErrInUse", err)
	}
	mustExec(t, db, `DELETE FROM "user_platforms" WHERE "platformId" = ?`, legacyBitbucketID)
	if err := db.DeletePlatform(ctx, legacyBitbucketID); err != nil {
		t.Fatalf("delete Bitbucket after removing its bindings as the recorded cascade did: %v", err)
	}
	over200Exchange, _ := recorded(t, contract, "bindings-search-over-200-chars")
	over200 := strings.TrimPrefix(over200Exchange.Request.Path, "/api/user-platforms?search=")
	if len(over200) <= 200 || strings.TrimSpace(over200) != over200 {
		t.Fatalf("over-200 search value has %d bytes, want an untrimmed value longer than 200", len(over200))
	}
	const (
		myPercentName = "cmx69b0hf000by3ecnnoyr252"
		myUnderscore  = "cmx69b0hr000cy3ecr6q2ctpe"
		salesPercent  = "cmx69b0if000ey3ecr8nojfam"
		fiftyPercent  = "cmx69b0j2000gy3ecwo9d53o2"
		snakeCase     = "cmx69b0je000hy3ec4swoad79"
	)
	tests := []struct {
		name          string
		userID        string
		search        string
		limit, offset int
		literal       []string
	}{
		{"bindings-admin-after-platform-delete", legacyAdminID, "", 100, 0, nil},
		{"bindings-alice-after-platform-delete", legacyAliceID, "", 100, 0, nil},
		{"bindings-list-default", legacyAdminID, "", 20, 0, nil},
		{"bindings-list-limit-2", legacyAdminID, "", 2, 0, nil},
		{"bindings-list-page-2-limit-2", legacyAdminID, "", 2, 2, nil},
		{"bindings-list-beyond-end", legacyAdminID, "", 20, 1960, nil},
		{"bindings-search-git", legacyAdminID, "git", 20, 0, nil},
		{"bindings-search-git-upper", legacyAdminID, "GIT", 20, 0, nil},
		{"bindings-search-percent-encoded", legacyAdminID, "%", 20, 0, []string{fiftyPercent, salesPercent, myPercentName}},
		{"bindings-search-percent-raw", legacyAdminID, "%", 20, 0, []string{fiftyPercent, salesPercent, myPercentName}},
		{"bindings-search-underscore", legacyAdminID, "_", 20, 0, []string{snakeCase, fiftyPercent, myUnderscore}},
		{"bindings-search-my-underscore-name", legacyAdminID, "my_name", 20, 0, []string{myUnderscore}},
		{"bindings-search-my-percent-name", legacyAdminID, "my%name", 20, 0, []string{myPercentName}},
		{"bindings-search-padded", legacyAdminID, "git", 20, 0, nil},
		{"bindings-search-over-200-chars", legacyAdminID, over200[:200], 20, 0, nil},
		{"bindings-search-platform-name", legacyAdminID, "50%_off", 20, 0, nil},
		{"bindings-list-alice", legacyAliceID, "", 20, 0, nil},
	}
	for _, tc := range tests {
		_, body := recorded(t, contract, tc.name)
		want := []string{}
		for _, b := range body.Data {
			want = append(want, b.ID)
		}
		wantTotal := body.Total
		if tc.literal != nil {
			if reflect.DeepEqual(tc.literal, want) {
				t.Errorf("%s: the literal result equals the recorded wildcard result", tc.name)
			}
			want, wantTotal = tc.literal, len(tc.literal)
		}
		got, total, err := db.ListBindings(ctx, tc.userID, tc.search, tc.limit, tc.offset)
		if err != nil {
			t.Fatal(err)
		}
		if total != wantTotal || !reflect.DeepEqual(ids(got), want) {
			t.Errorf("%s: got %v (total %d), want %v (total %d)", tc.name, ids(got), total, want, wantTotal)
		}
		if body.HasMore == nil || (tc.offset+len(got) < total) != *body.HasMore {
			t.Errorf("%s: hasMore derived from offset %d, %d rows, total %d does not match the recording", tc.name, tc.offset, len(got), total)
		}
	}
}
