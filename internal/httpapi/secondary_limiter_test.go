package httpapi

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// secondaryLimiterEpoch 是二级密码限流测试使用的固定起始时刻。
var secondaryLimiterEpoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// peekSecondaryLock 在锁内返回用户 id 距离解锁的剩余时间，未锁定时返回 0，不修改任何记录。
func peekSecondaryLock(l *secondaryLimiter, userID string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if rec, ok := l.users.get(userID); ok {
		return max(rec.lockedFor(now), 0)
	}
	return 0
}

// TestSecondaryLimiterThreshold 确认前 5 次预占放行且第 5 次后立刻锁定 30 秒，被拒绝的预占不计数也不延长锁定。
func TestSecondaryLimiterThreshold(t *testing.T) {
	l := newSecondaryLimiter(100)
	now := secondaryLimiterEpoch
	for i := range secondaryFailureThreshold {
		if wait := l.reserve("user-1", now); wait != 0 {
			t.Fatalf("reservation %d refused for %v", i+1, wait)
		}
		if i < secondaryFailureThreshold-1 && peekSecondaryLock(l, "user-1", now) != 0 {
			t.Fatalf("user locked after %d failures", i+1)
		}
	}
	if wait := l.reserve("user-1", now); wait != baseLoginBackoff {
		t.Fatalf("reservation after the threshold = %v, want %v", wait, baseLoginBackoff)
	}
	if wait := l.reserve("user-1", now.Add(10*time.Second)); wait != 20*time.Second {
		t.Fatalf("reservation 10s into the lock = %v, want 20s", wait)
	}
	for range 50 {
		l.reserve("user-1", now.Add(10*time.Second))
	}
	l.mu.Lock()
	rec, _ := l.users.get("user-1")
	failures, lockedUntil := rec.failures, rec.lockedUntil
	l.mu.Unlock()
	if failures != secondaryFailureThreshold || !lockedUntil.Equal(now.Add(baseLoginBackoff)) {
		t.Fatalf("refused reservations changed the record: %d failures, locked until %v", failures, lockedUntil)
	}
	if wait := l.reserve("user-2", now); wait != 0 {
		t.Fatalf("another user was refused for %v", wait)
	}
}

// TestSecondaryLimiterBackoffDoublesToCap 确认超过阈值后每次失败的锁定按 30 秒起翻倍并封顶 15 分钟。
func TestSecondaryLimiterBackoffDoublesToCap(t *testing.T) {
	want := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 15 * time.Minute, 15 * time.Minute, 15 * time.Minute}
	l := newSecondaryLimiter(100)
	now := secondaryLimiterEpoch
	for i := range secondaryFailureThreshold - 1 {
		if wait := l.reserve("user-1", now); wait != 0 {
			t.Fatalf("reservation %d refused for %v", i+1, wait)
		}
	}
	for i, w := range want {
		if wait := l.reserve("user-1", now); wait != 0 {
			t.Fatalf("reservation %d refused for %v", secondaryFailureThreshold+i, wait)
		}
		if wait := peekSecondaryLock(l, "user-1", now); wait != w {
			t.Fatalf("failure %d: lock = %v, want %v", secondaryFailureThreshold+i, wait, w)
		}
		if wait := l.reserve("user-1", now.Add(w-time.Second)); wait != time.Second {
			t.Fatalf("failure %d: reservation one second before unlock = %v, want 1s", secondaryFailureThreshold+i, wait)
		}
		now = now.Add(w)
		if wait := peekSecondaryLock(l, "user-1", now); wait != 0 {
			t.Fatalf("failure %d: still locked after %v", secondaryFailureThreshold+i, w)
		}
	}
}

// TestSecondaryLimiterResetOnSuccess 确认校验通过后记录被删除，计数从零重新开始。
func TestSecondaryLimiterResetOnSuccess(t *testing.T) {
	l := newSecondaryLimiter(100)
	now := secondaryLimiterEpoch
	for range secondaryFailureThreshold + 2 {
		l.reserve("user-1", now)
		now = now.Add(peekSecondaryLock(l, "user-1", now))
	}
	if wait := l.reserve("user-1", now); wait != 0 {
		t.Fatalf("reservation after the backoff refused for %v", wait)
	}
	l.recordSuccess("user-1")
	if l.users.len() != 0 {
		t.Fatalf("success kept %d records", l.users.len())
	}
	for i := range secondaryFailureThreshold {
		if wait := l.reserve("user-1", now); wait != 0 {
			t.Fatalf("reservation %d after success refused for %v", i+1, wait)
		}
	}
	if wait := l.reserve("user-1", now); wait != baseLoginBackoff {
		t.Fatalf("lock after success and %d new failures = %v, want %v", secondaryFailureThreshold, wait, baseLoginBackoff)
	}
	l.recordSuccess("user-unknown")
}

// TestSecondaryLimiterIndependentOfLogin 确认 server 上的二级密码限流与登录限流各用各的表，一方锁定不影响另一方。
func TestSecondaryLimiterIndependentOfLogin(t *testing.T) {
	s := newServer(Deps{})
	if s.secondaryLimiter == nil || s.secondaryLimiter.users.capacity != secondaryLimiterCapacity || secondaryLimiterCapacity != 10_000 {
		t.Fatal("server has no secondary limiter with the default capacity")
	}
	now := secondaryLimiterEpoch
	for range secondaryFailureThreshold {
		s.secondaryLimiter.reserve("user-1", now)
	}
	if wait := s.secondaryLimiter.reserve("user-1", now); wait == 0 {
		t.Fatal("secondary limiter did not lock after the threshold")
	}
	if wait := s.limiter.reserve("198.51.100.7", "user-1", now); wait != 0 {
		t.Fatalf("login refused for %v while only secondary checks are locked", wait)
	}
	s.limiter.recordSuccess("198.51.100.7", "user-1")
	if s.limiter.usernames.len() != 0 || s.limiter.addresses.len() != 0 {
		t.Fatal("secondary failures reached the login tables")
	}
	if wait := s.secondaryLimiter.reserve("user-1", now); wait != baseLoginBackoff {
		t.Fatalf("login success changed the secondary lock to %v, want %v", wait, baseLoginBackoff)
	}

	for range usernameFailureThreshold {
		s.limiter.reserve("198.51.100.7", "admin", now)
	}
	if wait := s.limiter.reserve("198.51.100.7", "admin", now); wait == 0 {
		t.Fatal("login limiter did not lock after the threshold")
	}
	if wait := s.secondaryLimiter.reserve("admin", now); wait != 0 {
		t.Fatalf("secondary check refused for %v while only login is locked", wait)
	}
	s.secondaryLimiter.recordSuccess("admin")
	if wait := s.limiter.reserve("198.51.100.7", "admin", now); wait == 0 {
		t.Fatal("secondary success cleared the login lock")
	}
}

// TestSecondaryLimiterEvictsOldestAtCapacity 确认用户表达到容量后淘汰最久未更新的用户 id，且不会超过容量。
func TestSecondaryLimiterEvictsOldestAtCapacity(t *testing.T) {
	l := newSecondaryLimiter(3)
	now := secondaryLimiterEpoch
	for range secondaryFailureThreshold - 1 {
		l.reserve("u1", now)
	}
	l.reserve("u2", now)
	l.reserve("u3", now)
	l.reserve("u1", now)
	l.reserve("u4", now)
	if l.users.len() != 3 {
		t.Fatalf("user table holds %d keys, want 3", l.users.len())
	}
	if _, ok := l.users.get("u2"); ok {
		t.Error("u2 was kept, want it evicted as the oldest")
	}
	if peekSecondaryLock(l, "u1", now) == 0 {
		t.Fatal("u1 lost its lock")
	}
	for i := range 100 {
		l.reserve(fmt.Sprintf("v%d", i), now)
	}
	if l.users.len() != 3 || l.users.order.Len() != 3 {
		t.Fatalf("user table grew beyond capacity: %d keys", l.users.len())
	}
}

// TestSecondaryLimiterConcurrentUse 在 -race 下确认限流器可被并发调用。
func TestSecondaryLimiterConcurrentUse(t *testing.T) {
	l := newSecondaryLimiter(50)
	now := secondaryLimiterEpoch
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			for i := range 200 {
				user := fmt.Sprintf("user-%d-%d", g, i%11)
				l.reserve(user, now)
				if i%13 == 0 {
					l.recordSuccess(user)
				}
			}
		})
	}
	wg.Wait()
	if l.users.len() > 50 {
		t.Fatalf("user table exceeds capacity: %d", l.users.len())
	}
}
