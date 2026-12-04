package httpapi

import (
	"net/http"
	"net/netip"
	"strings"
)

// clientAddr 返回用于限流与日志的客户端地址：对端不在可信代理范围内时取对端地址，否则从右往左取 X-Forwarded-For 中第一个不可信的条目。
func (s *server) clientAddr(r *http.Request) string {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	client := normalizeAddr(peer.Addr())
	if !s.trustedProxy(client) {
		return client.String()
	}
	var entries []string
	for _, value := range r.Header.Values("X-Forwarded-For") {
		entries = append(entries, strings.Split(value, ",")...)
	}
	for i := len(entries) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(entries[i]))
		if err != nil {
			break
		}
		client = normalizeAddr(addr)
		if !s.trustedProxy(client) {
			break
		}
	}
	return client.String()
}

// normalizeAddr 把 IPv4-mapped IPv6 地址还原为 IPv4 并去掉 zone。
func normalizeAddr(addr netip.Addr) netip.Addr {
	return addr.Unmap().WithZone("")
}

// trustedProxy 判断地址是否落在 TRUSTED_PROXIES 的任一范围内。
func (s *server) trustedProxy(addr netip.Addr) bool {
	for _, prefix := range s.trustedProxies {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}
