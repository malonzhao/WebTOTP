package httpapi

import (
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"github.com/malonzhao/WebTOTP/internal/config"
)

// clientAddrFuzzProxies 是 FuzzClientAddr 在 trusted 为真时使用的可信代理范围，与示例测试相同。
const clientAddrFuzzProxies = "172.16.0.0/12"

// clientAddrFuzzInput 是 FuzzClientAddr 的一组输入，forwarded 按换行拆成多个 X-Forwarded-For 头值，为空时不带该头。
type clientAddrFuzzInput struct {
	remote    string
	forwarded string
	trusted   bool
}

// clientAddrFuzzSeeds 是 FuzzClientAddr 的种子及期望结果，取自 login_protection_test.go 的示例测试。
var clientAddrFuzzSeeds = map[clientAddrFuzzInput]string{
	{"203.0.113.5:40000", "198.51.100.7", false}:                       "203.0.113.5",
	{"[::ffff:203.0.113.5]:40000", "", false}:                          "203.0.113.5",
	{"[2001:db8::1]:40000", "198.51.100.7", false}:                     "2001:db8::1",
	{"172.18.0.2:5000", "198.51.100.7, 172.18.0.3", true}:              "198.51.100.7",
	{"172.18.0.2:5000", "198.51.100.7\n172.18.0.3", true}:              "198.51.100.7",
	{"172.18.0.2:5000", "203.0.113.9, 198.51.100.7, 172.18.0.3", true}: "198.51.100.7",
	{"[::ffff:172.18.0.2]:5000", "198.51.100.7", true}:                 "198.51.100.7",
	{"172.18.0.2:5000", "::ffff:198.51.100.7", true}:                   "198.51.100.7",
	{"172.18.0.2:5000", "172.20.0.4, 172.18.0.3", true}:                "172.20.0.4",
	{"172.18.0.2:5000", "", true}:                                      "172.18.0.2",
	{"203.0.113.5:40000", "198.51.100.7", true}:                        "203.0.113.5",
	{"203.0.113.5:40000", "172.18.0.3", true}:                          "203.0.113.5",
	{"203.0.113.5:40000", "198.51.100.7, 172.18.0.3", true}:            "203.0.113.5",
	{"172.18.0.2:5000", "198.51.100.7, garbage, 172.18.0.3", true}:     "172.18.0.3",
	{"172.18.0.2:5000", "198.51.100.7, 172.18.0.3, garbage", true}:     "172.18.0.2",
	{"172.18.0.2:5000", "198.51.100.7:4000", true}:                     "172.18.0.2",
	{"172.18.0.2:5000", "198.51.100.7, ", true}:                        "172.18.0.2",
	{"172.18.0.2:5000", "unknown", true}:                               "172.18.0.2",
	{"[fe80::1%eth0]:5000", "198.51.100.7", true}:                      "fe80::1",
	{"not an address", "198.51.100.7", true}:                           "not an address",
}

// fuzzClientAddr 以给定可信代理计算请求的客户端地址，forwarded 为空时不带 X-Forwarded-For。
func fuzzClientAddr(s *server, remote, forwarded string) string {
	r := &http.Request{RemoteAddr: remote, Header: http.Header{}}
	if forwarded != "" {
		for _, v := range strings.Split(forwarded, "\n") {
			r.Header.Add("X-Forwarded-For", v)
		}
	}
	return s.clientAddr(r)
}

func FuzzClientAddr(f *testing.F) {
	prefixes, err := config.ParseTrustedProxies(clientAddrFuzzProxies)
	if err != nil {
		f.Fatalf("parse trusted proxies %q: %v", clientAddrFuzzProxies, err)
	}
	withProxies := &server{trustedProxies: prefixes}
	withoutProxies := &server{}
	for in := range clientAddrFuzzSeeds {
		f.Add(in.remote, in.forwarded, in.trusted)
	}
	f.Fuzz(func(t *testing.T, remote, forwarded string, trusted bool) {
		s := withoutProxies
		if trusted {
			s = withProxies
		}
		got := fuzzClientAddr(s, remote, forwarded)
		if want, ok := clientAddrFuzzSeeds[clientAddrFuzzInput{remote, forwarded, trusted}]; ok && got != want {
			t.Fatalf("clientAddr(%q, %q, trusted=%v) = %q, want %q", remote, forwarded, trusted, got, want)
		}
		peerPort, err := netip.ParseAddrPort(remote)
		if err != nil {
			if got != remote {
				t.Fatalf("clientAddr(%q, %q) = %q, want the unparsable peer address unchanged", remote, forwarded, got)
			}
			return
		}
		addr, err := netip.ParseAddr(got)
		if err != nil || addr.String() != got || normalizeAddr(addr) != addr {
			t.Fatalf("clientAddr(%q, %q) = %q, want a normalized address without zone or IPv4 mapping", remote, forwarded, got)
		}
		peer := normalizeAddr(peerPort.Addr())
		if !s.trustedProxy(peer) {
			if got != peer.String() {
				t.Fatalf("clientAddr(%q, %q) = %q, want the untrusted peer %q", remote, forwarded, got, peer)
			}
			return
		}
		candidates := map[string]bool{peer.String(): true}
		for _, value := range strings.Split(forwarded, "\n") {
			for _, entry := range strings.Split(value, ",") {
				if a, err := netip.ParseAddr(strings.TrimSpace(entry)); err == nil {
					candidates[normalizeAddr(a).String()] = true
				}
			}
		}
		if !candidates[got] {
			t.Fatalf("clientAddr(%q, %q) = %q, neither the peer nor an X-Forwarded-For entry", remote, forwarded, got)
		}
	})
}
