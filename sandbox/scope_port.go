package sandbox

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// ParseStrictPort parses a TCP/UDP port strictly as a canonical decimal
// integer in 1..65535 with no sign, whitespace, or leading zeros.
func ParseStrictPort(raw string) (int, error) {
	if len(raw) == 0 || len(raw) > 5 {
		return 0, fmt.Errorf("invalid port %q: expected 1-65535", raw)
	}
	// Reject leading zeros (e.g. "0", "080") so ambiguous octal/decimal forms
	// cannot diverge between validation and dialing.
	if raw[0] < '1' || raw[0] > '9' {
		return 0, fmt.Errorf("invalid port %q: expected 1-65535 without leading zeros", raw)
	}
	for i := 1; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, fmt.Errorf("invalid port %q: expected decimal digits", raw)
		}
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid port %q: expected 1-65535", raw)
	}
	return port, nil
}

// SplitScopeDomainPort splits an optional exact marker ("=") and trailing
// ":port" from a domain scope entry. It fails closed on malformed ports,
// brackets, double ports, or invalid exact-host markers instead of stripping
// the suffix and widening access to all ports.
func SplitScopeDomainPort(raw string) (host string, port int, exact bool, err error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", 0, false, fmt.Errorf("empty scope domain")
	}
	if strings.HasPrefix(s, "=") {
		exact = true
		s = s[1:]
		if s == "" || strings.Contains(s, "=") || strings.HasPrefix(s, "*.") || strings.HasPrefix(s, ".") {
			return "", 0, false, fmt.Errorf("invalid exact host scope %q", raw)
		}
	}
	if strings.ContainsAny(s, "[]") {
		return "", 0, false, fmt.Errorf("invalid scope domain %q: brackets are only valid for IPv6 literals", raw)
	}
	if idx := strings.LastIndexByte(s, ':'); idx >= 0 {
		hostPart := s[:idx]
		portPart := s[idx+1:]
		if strings.ContainsRune(hostPart, ':') {
			return "", 0, false, fmt.Errorf("invalid scope domain %q: multiple colons", raw)
		}
		p, perr := ParseStrictPort(portPart)
		if perr != nil {
			return "", 0, false, fmt.Errorf("invalid scope domain %q: %w", raw, perr)
		}
		s = hostPart
		port = p
	}
	if exact {
		if s == "" || strings.HasPrefix(s, "*.") || strings.HasPrefix(s, ".") {
			return "", 0, false, fmt.Errorf("invalid exact host scope %q", raw)
		}
	} else {
		s = strings.TrimPrefix(s, "*.")
		s = strings.TrimPrefix(s, ".")
	}
	s = strings.TrimSuffix(s, ".")
	if s == "" || strings.Contains(s, "..") || strings.HasPrefix(s, ".") {
		return "", 0, false, fmt.Errorf("invalid scope domain %q", raw)
	}
	return s, port, exact, nil
}

// FormatScopeDomainPort renders a canonical domain scope string, preserving
// the exact-host "=" marker and optional ":port" suffix.
func FormatScopeDomainPort(host string, port int, exact bool) string {
	var b strings.Builder
	if exact {
		b.WriteByte('=')
	}
	b.WriteString(host)
	if port > 0 {
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(port))
	}
	return b.String()
}

// ParseScopeCIDRPort parses a scope IP, CIDR, host:port, [ipv6]:port,
// ipv4-cidr:port, or [ipv6-cidr]:port entry without trimming interior space.
// Unbracketed IPv6 values are always treated as portless addresses/prefixes
// because colons are part of the address syntax. IPv4-mapped IPv6 addresses
// and /96..128 prefixes are unmapped to IPv4 so they match unmapped runtime IPs.
func ParseScopeCIDRPort(raw string) (prefix netip.Prefix, port int, isSingleIP bool, err error) {
	if raw == "" {
		return netip.Prefix{}, 0, false, fmt.Errorf("empty scope CIDR")
	}
	if strings.HasPrefix(raw, "[") {
		closeIdx := strings.IndexByte(raw, ']')
		if closeIdx < 0 {
			return netip.Prefix{}, 0, false, fmt.Errorf("invalid scope CIDR %q: unclosed '['", raw)
		}
		inside := raw[1:closeIdx]
		rest := raw[closeIdx+1:]
		if strings.ContainsAny(inside, "[]") {
			return netip.Prefix{}, 0, false, fmt.Errorf("invalid scope CIDR %q: nested brackets", raw)
		}
		if rest != "" {
			if !strings.HasPrefix(rest, ":") {
				return netip.Prefix{}, 0, false, fmt.Errorf("invalid scope CIDR %q: unexpected trailing text", raw)
			}
			p, perr := ParseStrictPort(rest[1:])
			if perr != nil {
				return netip.Prefix{}, 0, false, fmt.Errorf("invalid scope CIDR %q: %w", raw, perr)
			}
			port = p
		}
		pfx, single, perr := parseIPv6OnlyCIDROrAddr(inside)
		if perr != nil {
			return netip.Prefix{}, 0, false, fmt.Errorf("invalid scope CIDR %q: %w", raw, perr)
		}
		return pfx, port, single, nil
	}
	if strings.ContainsRune(raw, ']') {
		return netip.Prefix{}, 0, false, fmt.Errorf("invalid scope CIDR %q: unexpected ']'", raw)
	}
	if slashIdx := strings.IndexByte(raw, '/'); slashIdx >= 0 {
		// Check only for a colon after the prefix length: colons before '/'
		// belong to an IPv6 address.
		if colonAfter := strings.IndexByte(raw[slashIdx+1:], ':'); colonAfter >= 0 {
			splitAt := slashIdx + 1 + colonAfter
			pfxPart := raw[:splitAt]
			portPart := raw[splitAt+1:]
			// Unbracketed IPv6 CIDRs with a port are rejected; require [cidr]:port.
			if strings.ContainsRune(pfxPart, ':') {
				return netip.Prefix{}, 0, false, fmt.Errorf("invalid scope CIDR %q: bracket IPv6 CIDR before :port", raw)
			}
			p, perr := ParseStrictPort(portPart)
			if perr != nil {
				return netip.Prefix{}, 0, false, fmt.Errorf("invalid scope CIDR %q: %w", raw, perr)
			}
			pfx, err := netip.ParsePrefix(pfxPart)
			if err != nil || !pfx.Addr().Is4() || pfx.Addr().Zone() != "" {
				return netip.Prefix{}, 0, false, fmt.Errorf("invalid scope CIDR %q", raw)
			}
			pfx = pfx.Masked()
			return pfx, p, pfx.Bits() == pfx.Addr().BitLen(), nil
		}
		pfx, err := netip.ParsePrefix(raw)
		if err != nil || pfx.Addr().Zone() != "" {
			return netip.Prefix{}, 0, false, fmt.Errorf("invalid scope CIDR %q", raw)
		}
		pfx = normalizeScopePrefix(pfx)
		return pfx, 0, pfx.Bits() == pfx.Addr().BitLen(), nil
	}
	switch strings.Count(raw, ":") {
	case 0:
		addr, err := netip.ParseAddr(raw)
		if err != nil || !addr.Is4() || addr.Zone() != "" {
			return netip.Prefix{}, 0, false, fmt.Errorf("invalid scope IP %q", raw)
		}
		return netip.PrefixFrom(addr, 32), 0, true, nil
	case 1:
		hostPart, portPart, _ := strings.Cut(raw, ":")
		addr, err := netip.ParseAddr(hostPart)
		if err != nil || !addr.Is4() || addr.Zone() != "" {
			return netip.Prefix{}, 0, false, fmt.Errorf("invalid scope IP:port %q", raw)
		}
		p, perr := ParseStrictPort(portPart)
		if perr != nil {
			return netip.Prefix{}, 0, false, fmt.Errorf("invalid scope IP:port %q: %w", raw, perr)
		}
		return netip.PrefixFrom(addr, 32), p, true, nil
	default:
		// Bare IPv6 literals contain two or more colons; never guess a trailing port.
		addr, err := netip.ParseAddr(raw)
		if err != nil || !addr.Is6() || addr.Zone() != "" {
			return netip.Prefix{}, 0, false, fmt.Errorf("invalid scope IPv6 %q", raw)
		}
		addr = addr.Unmap()
		return netip.PrefixFrom(addr, addr.BitLen()), 0, true, nil
	}
}

func parseIPv6OnlyCIDROrAddr(raw string) (netip.Prefix, bool, error) {
	if strings.IndexByte(raw, '/') >= 0 {
		pfx, err := netip.ParsePrefix(raw)
		if err != nil || !pfx.Addr().Is6() || pfx.Addr().Zone() != "" {
			return netip.Prefix{}, false, fmt.Errorf("expected IPv6 CIDR")
		}
		pfx = normalizeScopePrefix(pfx)
		return pfx, pfx.Bits() == pfx.Addr().BitLen(), nil
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil || !addr.Is6() || addr.Zone() != "" {
		return netip.Prefix{}, false, fmt.Errorf("expected IPv6 address")
	}
	addr = addr.Unmap()
	return netip.PrefixFrom(addr, addr.BitLen()), true, nil
}

func normalizeScopePrefix(pfx netip.Prefix) netip.Prefix {
	if pfx.Addr().Is4In6() && pfx.Bits() >= 96 {
		pfx = netip.PrefixFrom(pfx.Addr().Unmap(), pfx.Bits()-96)
	}
	return pfx.Masked()
}

// FormatScopeCIDRPort formats a parsed scope prefix and optional port in its
// canonical comma- and space-free form.
func FormatScopeCIDRPort(pfx netip.Prefix, port int) string {
	pfx = normalizeScopePrefix(pfx)
	isSingle := pfx.Bits() == pfx.Addr().BitLen()
	if port == 0 {
		if isSingle {
			return pfx.Addr().String()
		}
		return pfx.String()
	}
	if isSingle {
		return netip.AddrPortFrom(pfx.Addr(), uint16(port)).String()
	}
	if pfx.Addr().Is6() {
		return "[" + pfx.String() + "]:" + strconv.Itoa(port)
	}
	return pfx.String() + ":" + strconv.Itoa(port)
}
