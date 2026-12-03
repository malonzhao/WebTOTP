package store

import (
	"regexp"
	"strconv"
	"sync"
	"testing"
	"time"
)

// cuidPattern 是早期版本 id 的形状。
var cuidPattern = regexp.MustCompile(`^c[a-z0-9]{24}$`)

func TestNewIDShapeAndUniqueness(t *testing.T) {
	const n = 100_000
	seen := make(map[string]struct{}, n)
	for range n {
		id := NewID()
		if len(id) != 25 || !cuidPattern.MatchString(id) {
			t.Fatalf("id %q does not match %s", id, cuidPattern)
		}
		if _, dup := seen[id]; dup {
			t.Fatalf("duplicate id %q", id)
		}
		seen[id] = struct{}{}
	}
}

func TestNewIDConcurrent(t *testing.T) {
	const workers, perWorker = 16, 5000
	results := make([][]string, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			out := make([]string, perWorker)
			for i := range out {
				out[i] = NewID()
			}
			results[w] = out
		})
	}
	wg.Wait()
	seen := make(map[string]struct{}, workers*perWorker)
	for _, out := range results {
		for _, id := range out {
			if !cuidPattern.MatchString(id) {
				t.Fatalf("id %q does not match %s", id, cuidPattern)
			}
			if _, dup := seen[id]; dup {
				t.Fatalf("duplicate id %q", id)
			}
			seen[id] = struct{}{}
		}
	}
}

func TestNewIDLayout(t *testing.T) {
	before := time.Now().UnixMilli()
	id := NewID()
	after := time.Now().UnixMilli()
	ts, err := strconv.ParseInt(id[1:9], 36, 64)
	if err != nil {
		t.Fatal(err)
	}
	if ts < before || ts > after {
		t.Fatalf("timestamp block %q = %d, want within [%d, %d]", id[1:9], ts, before, after)
	}
	if id[13:17] != cuidFingerprint {
		t.Fatalf("fingerprint block %q, want %q", id[13:17], cuidFingerprint)
	}
	legacy := "cmx69azdq0001y3e9urr2zcib"
	if legacyTS, _ := strconv.ParseInt(legacy[1:9], 36, 64); legacyTS != 1796223853214 {
		t.Fatalf("legacy id timestamp block decodes to %d, want the row's createdAt", legacyTS)
	}
}

func TestBase36Pad(t *testing.T) {
	tests := []struct {
		n    uint64
		size int
		want string
	}{
		{0, 4, "0000"},
		{35, 2, "0z"},
		{36*36*36*36 - 1, 4, "zzzz"},
		{36 * 36, 2, "00"},
		{1796223853214, 8, "mx69azdq"},
	}
	for _, tc := range tests {
		if got := base36Pad(tc.n, tc.size); got != tc.want {
			t.Errorf("base36Pad(%d, %d) = %q, want %q", tc.n, tc.size, got, tc.want)
		}
	}
}
