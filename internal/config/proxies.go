package config

import (
	"fmt"
	"net/netip"
	"strings"
)

// ParseTrustedProxies 把逗号分隔的 IP 与 CIDR 列表解析为规范化的前缀，单个地址成为 /32 或 /128，IPv4-mapped IPv6 还原为 IPv4。
func ParseTrustedProxies(raw string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		prefix, ok := parseProxyEntry(entry)
		if !ok {
			return nil, fmt.Errorf("TRUSTED_PROXIES: %q is not an IP address or CIDR range", entry)
		}
		out = append(out, prefix)
	}
	return out, nil
}

// parseProxyEntry 把单个 IP 或 CIDR 条目解析为去掉主机位、还原 IPv4-mapped 地址后的前缀。
func parseProxyEntry(entry string) (netip.Prefix, bool) {
	if strings.Contains(entry, "/") {
		prefix, err := netip.ParsePrefix(entry)
		if err != nil {
			return netip.Prefix{}, false
		}
		addr, bits := prefix.Addr(), prefix.Bits()
		if addr.Is4In6() && bits >= 96 {
			addr, bits = addr.Unmap(), bits-96
		}
		return netip.PrefixFrom(addr, bits).Masked(), true
	}
	addr, err := netip.ParseAddr(entry)
	if err != nil || addr.Zone() != "" {
		return netip.Prefix{}, false
	}
	addr = addr.Unmap()
	return netip.PrefixFrom(addr, addr.BitLen()), true
}
