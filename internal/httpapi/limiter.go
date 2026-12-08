package httpapi

import (
	"container/list"
	"crypto/sha256"
	"sync"
	"time"
)

// 登录限流的阈值、窗口、退避与容量。
const (
	addressFailureThreshold  = 10
	addressFailureWindow     = 15 * time.Minute
	usernameFailureThreshold = 5
	baseLoginBackoff         = 30 * time.Second
	maxLoginBackoff          = 15 * time.Minute
	loginLimiterCapacity     = 10_000
)

// 二级密码限流的阈值与容量。
const (
	secondaryFailureThreshold = 5
	secondaryLimiterCapacity  = 10_000
)

// addressRecord 是一个客户端地址在滑动窗口内的失败时刻与锁定截止时刻。
type addressRecord struct {
	failures    []time.Time
	lockedUntil time.Time
}

// failureStreak 是一个键的连续失败次数与锁定截止时刻。
type failureStreak struct {
	failures    int
	lockedUntil time.Time
}

// lockedFor 返回距离解锁的剩余时间，未锁定时返回非正值。
func (r *failureStreak) lockedFor(now time.Time) time.Duration {
	return r.lockedUntil.Sub(now)
}

// fail 记一次失败，失败次数达到 threshold 时按超出次数设置锁定截止时刻。
func (r *failureStreak) fail(now time.Time, threshold int) {
	r.failures++
	if r.failures >= threshold {
		r.lockedUntil = now.Add(loginBackoff(r.failures - threshold))
	}
}

// usernameRecord 是用户名表中一个用户名的连续失败记录。
type usernameRecord = failureStreak

// loginLimiter 是按客户端地址与提交用户名的 SHA-256 统计失败登录并计算退避的内存限流器，可并发使用。
type loginLimiter struct {
	mu        sync.Mutex
	addresses *boundedMap[addressRecord]
	usernames *boundedMap[usernameRecord]
}

// newLoginLimiter 返回两张表各最多容纳 capacity 个键的限流器。
func newLoginLimiter(capacity int) *loginLimiter {
	return &loginLimiter{
		addresses: newBoundedMap[addressRecord](capacity),
		usernames: newBoundedMap[usernameRecord](capacity),
	}
}

// reserve 是登录前的限流检查与失败预占，被锁定时返回距离解锁的最长剩余时间，放行时返回 0。
func (l *loginLimiter) reserve(address, username string, now time.Time) time.Duration {
	userKey := usernameKey(username)
	l.mu.Lock()
	defer l.mu.Unlock()
	if wait := l.lockedFor(address, userKey, now); wait > 0 {
		return wait
	}
	l.countFailure(address, userKey, now)
	return 0
}

// lockedFor 返回地址或用户名键被锁定时距离解锁的最长剩余时间，均未锁定时返回 0，调用方须持有 mu。
func (l *loginLimiter) lockedFor(address, userKey string, now time.Time) time.Duration {
	var wait time.Duration
	if rec, ok := l.addresses.get(address); ok {
		wait = max(wait, rec.lockedUntil.Sub(now))
	}
	if rec, ok := l.usernames.get(userKey); ok {
		wait = max(wait, rec.lockedFor(now))
	}
	return wait
}

// countFailure 为地址与用户名键各记一次失败，键达到阈值时按超出次数设置锁定截止时刻，调用方须持有 mu。
func (l *loginLimiter) countFailure(address, userKey string, now time.Time) {
	addr := l.addresses.update(address)
	kept := addr.failures[:0]
	for _, at := range addr.failures {
		if now.Sub(at) < addressFailureWindow {
			kept = append(kept, at)
		}
	}
	addr.failures = append(kept, now)
	if n := len(addr.failures); n >= addressFailureThreshold {
		addr.lockedUntil = now.Add(loginBackoff(n - addressFailureThreshold))
	}
	l.usernames.update(userKey).fail(now, usernameFailureThreshold)
}

// recordSuccess 在凭据校验通过后删除地址与用户名的记录，连同本次预占一并清除。
func (l *loginLimiter) recordSuccess(address, username string) {
	userKey := usernameKey(username)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.addresses.remove(address)
	l.usernames.remove(userKey)
}

// usernameKey 返回用户名在限流表中的定长键，即其 SHA-256 摘要。
func usernameKey(username string) string {
	sum := sha256.Sum256([]byte(username))
	return string(sum[:])
}

// secondaryLimiter 是按用户 id 统计二级密码连续校验失败并计算退避的内存限流器，与登录限流相互独立，可并发使用。
type secondaryLimiter struct {
	mu    sync.Mutex
	users *boundedMap[failureStreak]
}

// newSecondaryLimiter 返回最多容纳 capacity 个用户 id 的限流器。
func newSecondaryLimiter(capacity int) *secondaryLimiter {
	return &secondaryLimiter{users: newBoundedMap[failureStreak](capacity)}
}

// reserve 是比对二级密码或登录密码前的限流检查与失败预占，被锁定时返回距离解锁的剩余时间，放行时返回 0。
func (l *secondaryLimiter) reserve(userID string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if rec, ok := l.users.get(userID); ok {
		if wait := rec.lockedFor(now); wait > 0 {
			return wait
		}
	}
	l.users.update(userID).fail(now, secondaryFailureThreshold)
	return 0
}

// recordSuccess 在校验通过后删除该用户的记录，连同本次预占一并清除。
func (l *secondaryLimiter) recordSuccess(userID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.users.remove(userID)
}

// loginBackoff 返回超出阈值 excess 次时的退避时长：30 秒起每次翻倍，封顶 15 分钟，登录与二级密码限流共用。
func loginBackoff(excess int) time.Duration {
	d := baseLoginBackoff
	for range excess {
		d *= 2
		if d >= maxLoginBackoff {
			return maxLoginBackoff
		}
	}
	return d
}

// boundedEntry 是 boundedMap 中的一个键值对。
type boundedEntry[V any] struct {
	key   string
	value V
}

// boundedMap 是容量有限、满时淘汰最久未更新条目的映射，本身不做并发保护。
type boundedMap[V any] struct {
	capacity int
	order    *list.List
	items    map[string]*list.Element
}

// newBoundedMap 返回最多容纳 capacity 个键的空映射。
func newBoundedMap[V any](capacity int) *boundedMap[V] {
	return &boundedMap[V]{capacity: max(capacity, 1), order: list.New(), items: make(map[string]*list.Element)}
}

// get 返回键对应的值，不改变更新顺序。
func (m *boundedMap[V]) get(key string) (*V, bool) {
	el, ok := m.items[key]
	if !ok {
		return nil, false
	}
	return &el.Value.(*boundedEntry[V]).value, true
}

// update 返回键对应的值以便修改并把它标记为最近更新，键不存在时先创建零值，满时淘汰最久未更新的条目。
func (m *boundedMap[V]) update(key string) *V {
	if el, ok := m.items[key]; ok {
		m.order.MoveToBack(el)
		return &el.Value.(*boundedEntry[V]).value
	}
	for len(m.items) >= m.capacity {
		oldest := m.order.Front()
		m.order.Remove(oldest)
		delete(m.items, oldest.Value.(*boundedEntry[V]).key)
	}
	entry := &boundedEntry[V]{key: key}
	m.items[key] = m.order.PushBack(entry)
	return &entry.value
}

// remove 删除键。
func (m *boundedMap[V]) remove(key string) {
	if el, ok := m.items[key]; ok {
		m.order.Remove(el)
		delete(m.items, key)
	}
}
