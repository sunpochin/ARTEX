package sandbox

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func TestParseStrictPort(t *testing.T) {
	t.Parallel()
	valid := map[string]int{
		"1":     1,
		"80":    80,
		"443":   443,
		"19321": 19321,
		"65535": 65535,
	}
	for in, want := range valid {
		got, err := ParseStrictPort(in)
		if err != nil || got != want {
			t.Errorf("ParseStrictPort(%q) = (%d, %v), want (%d, nil)", in, got, err, want)
		}
	}
	invalid := []string{
		"", "0", "00", "080", "00443", "65536", "99999", "123456",
		"-1", "+80", "80a", "http", "https", " 80", "80 ", "80\n",
	}
	for _, in := range invalid {
		if got, err := ParseStrictPort(in); err == nil {
			t.Errorf("ParseStrictPort(%q) = %d, want error", in, got)
		}
	}
}

func TestSplitScopeDomainPort(t *testing.T) {
	t.Parallel()
	valid := []struct {
		in    string
		host  string
		port  int
		exact bool
		fmt   string
	}{
		{"example.com", "example.com", 0, false, "example.com"},
		{"example.com:8443", "example.com", 8443, false, "example.com:8443"},
		{"API.Example.COM.:8443", "api.example.com", 8443, false, "api.example.com:8443"},
		{"*.example.com:8443", "example.com", 8443, false, "example.com:8443"},
		{"=api.example.com", "api.example.com", 0, true, "=api.example.com"},
		{"=API.Example.COM.:8443", "api.example.com", 8443, true, "=api.example.com:8443"},
		{"=bücher.example:8443", "bücher.example", 8443, true, "=bücher.example:8443"},
	}
	for _, tc := range valid {
		h, p, ex, err := SplitScopeDomainPort(tc.in)
		if err != nil {
			t.Errorf("SplitScopeDomainPort(%q): unexpected err %v", tc.in, err)
			continue
		}
		if h != tc.host || p != tc.port || ex != tc.exact {
			t.Errorf("SplitScopeDomainPort(%q) = (%q, %d, %v), want (%q, %d, %v)", tc.in, h, p, ex, tc.host, tc.port, tc.exact)
		}
		if got := FormatScopeDomainPort(h, p, ex); got != tc.fmt {
			t.Errorf("FormatScopeDomainPort(%q) = %q, want %q", tc.in, got, tc.fmt)
		}
	}
	invalid := []string{
		"", "example.com:", "example.com:0", "example.com:080", "example.com:65536",
		"example.com:https", "example.com:80:443", "[::1]:8080", "=*.example.com:8443",
		"==api.example.com:8443", "example..com:8443", ":8443", "example.com: 80",
	}
	for _, in := range invalid {
		if h, p, ex, err := SplitScopeDomainPort(in); err == nil {
			t.Errorf("SplitScopeDomainPort(%q) = (%q, %d, %v), want error", in, h, p, ex)
		}
	}
}

func TestParseScopeCIDRPort(t *testing.T) {
	t.Parallel()
	valid := []struct {
		in     string
		prefix string
		port   int
		single bool
		fmt    string
	}{
		{"10.0.0.2", "10.0.0.2/32", 0, true, "10.0.0.2"},
		{"10.0.0.2:19321", "10.0.0.2/32", 19321, true, "10.0.0.2:19321"},
		{"10.0.0.2/32:19321", "10.0.0.2/32", 19321, true, "10.0.0.2:19321"},
		{"10.0.0.10/24:8080", "10.0.0.0/24", 8080, false, "10.0.0.0/24:8080"},
		{"2001:db8::1", "2001:db8::1/128", 0, true, "2001:db8::1"},
		{"2001:db8::1:8080", "2001:db8::1:8080/128", 0, true, "2001:db8::1:8080"},
		{"[::1]:8080", "::1/128", 8080, true, "[::1]:8080"},
		{"[2001:DB8::1]:443", "2001:db8::1/128", 443, true, "[2001:db8::1]:443"},
		{"[::ffff:192.0.2.1]:8443", "192.0.2.1/32", 8443, true, "192.0.2.1:8443"},
		{"[2001:db8::/32]:443", "2001:db8::/32", 443, false, "[2001:db8::/32]:443"},
		{"[::ffff:192.0.2.0/120]:8080", "192.0.2.0/24", 8080, false, "192.0.2.0/24:8080"},
		{"[2001:db8::1]", "2001:db8::1/128", 0, true, "2001:db8::1"},
	}
	for _, tc := range valid {
		pfx, port, single, err := ParseScopeCIDRPort(tc.in)
		if err != nil {
			t.Errorf("ParseScopeCIDRPort(%q): unexpected err %v", tc.in, err)
			continue
		}
		if pfx.String() != tc.prefix || port != tc.port || single != tc.single {
			t.Errorf("ParseScopeCIDRPort(%q) = (%s, %d, %v), want (%s, %d, %v)", tc.in, pfx, port, single, tc.prefix, tc.port, tc.single)
		}
		if got := FormatScopeCIDRPort(pfx, port); got != tc.fmt {
			t.Errorf("FormatScopeCIDRPort(%q) = %q, want %q", tc.in, got, tc.fmt)
		}
	}
	invalid := []string{
		"", "10.0.0.2:", "10.0.0.2:0", "10.0.0.2:080", "10.0.0.2:65536",
		"10.0.0.2:abc", "10.0.0.2:80:443", "[10.0.0.2]:80", "[::1]:",
		"[::1]:0", "[::1]:080", "[::1:8080", "::1]:8080", "2001:db8::/32:80",
		"fe80::1%eth0", "[fe80::1%eth0]:80", " 10.0.0.2:80", "10.0.0.2:80 ",
		"10.0.0.0/24:", "10.0.0.0/24:0", "10.0.0.0/24:65536", "[::1]extra",
	}
	for _, in := range invalid {
		if pfx, port, single, err := ParseScopeCIDRPort(in); err == nil {
			t.Errorf("ParseScopeCIDRPort(%q) = (%s, %d, %v), want error", in, pfx, port, single)
		}
	}
}

func TestEgressPolicyPortGranularity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// Malformed port entries must fail closed at policy construction.
	for _, bad := range []string{"example.com:0", "example.com:080", "example.com:65536", "example.com:", "example.com:https"} {
		if _, err := NewEgressPolicy("t", []string{bad}, nil, nil); err == nil {
			t.Errorf("NewEgressPolicy accepted malformed domain port %q", bad)
		}
	}
	for _, bad := range []string{"10.0.0.2:0", "10.0.0.2:080", "10.0.0.2:65536", "10.0.0.2:", "[::1]:abc", "2001:db8::/32:443"} {
		if _, err := NewEgressPolicy("t", nil, []string{bad}, nil); err == nil {
			t.Errorf("NewEgressPolicy accepted malformed CIDR port %q", bad)
		}
	}

	// Single IP with single port: allows only that port.
	p, err := NewEgressPolicy("t", nil, []string{"10.0.0.2:19321", "10.0.0.0/24:8080", "[2001:4860:4860::8888]:443"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.CIDRs) != 0 {
		t.Fatalf("port-scoped CIDRs leaked into portless CIDRs slice: %v", p.CIDRs)
	}
	if _, err := p.Check(ctx, "10.0.0.2", 19321, "http"); err != nil {
		t.Fatalf("10.0.0.2:19321 denied: %v", err)
	}
	for _, denied := range []struct {
		host string
		port int
	}{
		{"10.0.0.2", 22},
		{"10.0.0.2", 80},
		{"10.0.0.2", 443},
		{"10.0.0.2", 19322},
		{"10.0.0.3", 19321},
		{"10.0.1.5", 8080},
		{"2001:4860:4860::8888", 80},
	} {
		if _, err := p.Check(ctx, denied.host, denied.port, "http"); !errors.Is(err, ErrEgressDenied) {
			t.Errorf("expected deny for %s:%d, got %v", denied.host, denied.port, err)
		}
	}
	if _, err := p.Check(ctx, "10.0.0.5", 8080, "http"); err != nil {
		t.Fatalf("10.0.0.5:8080 denied: %v", err)
	}
	if _, err := p.Check(ctx, "2001:4860:4860::8888", 443, "https-connect"); err != nil {
		t.Fatalf("IPv6 :443 denied: %v", err)
	}
	if p.HostInScope("10.0.0.2") || p.HostPortInScope("10.0.0.2", 22) {
		t.Fatal("port-restricted IP falsely reported whole-host or wrong-port in scope")
	}
	if !p.HostPortInScope("10.0.0.2", 19321) {
		t.Fatal("HostPortInScope denied matching IP:port")
	}
	if _, err := p.ResolveAndCheck(ctx, "10.0.0.2"); !errors.Is(err, ErrEgressDenied) {
		t.Fatalf("portless ResolveAndCheck allowed port-restricted IP: %v", err)
	}

	// Explicit portless IP remains backward-compatible and allows all ports.
	legacy, err := NewEgressPolicy("t", []string{"legacy.example.test"}, []string{"10.0.0.2"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	legacy.Resolver = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
	}
	for _, port := range []int{22, 80, 443, 19321} {
		if _, err := legacy.Check(ctx, "10.0.0.2", port, "tcp"); err != nil {
			t.Errorf("legacy portless IP denied port %d: %v", port, err)
		}
		if _, err := legacy.Check(ctx, "sub.legacy.example.test", port, "tcp"); err != nil {
			t.Errorf("legacy portless domain denied port %d: %v", port, err)
		}
	}
	if !legacy.HostInScope("10.0.0.2") || !legacy.HostInScope("legacy.example.test") {
		t.Fatal("legacy portless HostInScope regressed")
	}

	// Domain suffix, exact host, and IDN with ports.
	dp, err := NewEgressPolicy("t", []string{"example.test:8443", "=api.exact.test:9443", "=bücher.example:8443"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dp.Resolver = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
	}
	if len(dp.Domains) != 0 {
		t.Fatalf("port-scoped domains leaked into portless Domains slice: %v", dp.Domains)
	}
	if dp.AllowsDomain("example.test") || dp.HostInScope("example.test") {
		t.Fatal("port-scoped domain falsely matched portless query")
	}
	if _, err := dp.Check(ctx, "example.test", 8443, "https-connect"); err != nil {
		t.Fatalf("example.test:8443 denied: %v", err)
	}
	if _, err := dp.Check(ctx, "sub.example.test", 8443, "https-connect"); err != nil {
		t.Fatalf("sub.example.test:8443 denied: %v", err)
	}
	if _, err := dp.Check(ctx, "sub.example.test", 443, "https-connect"); !errors.Is(err, ErrEgressDenied) {
		t.Fatalf("sub.example.test:443 allowed: %v", err)
	}
	if _, err := dp.Check(ctx, "api.exact.test", 9443, "https-connect"); err != nil {
		t.Fatalf("api.exact.test:9443 denied: %v", err)
	}
	if _, err := dp.Check(ctx, "www.api.exact.test", 9443, "https-connect"); !errors.Is(err, ErrEgressDenied) {
		t.Fatalf("www.api.exact.test:9443 allowed: %v", err)
	}
	if _, err := dp.Check(ctx, "xn--bcher-kva.example", 8443, "https-connect"); err != nil {
		t.Fatalf("IDN punycode :8443 denied: %v", err)
	}
	if _, err := dp.Check(ctx, "xn--bcher-kva.example", 443, "https-connect"); !errors.Is(err, ErrEgressDenied) {
		t.Fatalf("IDN punycode :443 allowed: %v", err)
	}

	// Domain resolving to a private IP approved on a different port must fail closed.
	mixed, err := NewEgressPolicy("t", []string{"app.internal.test:8443"}, []string{"10.0.0.2:9999"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	mixed.Resolver = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("10.0.0.2")}, nil
	}
	if _, err := mixed.Check(ctx, "app.internal.test", 8443, "https-connect"); !errors.Is(err, ErrEgressDenied) {
		t.Fatalf("domain:8443 reached private IP approved only on :9999: %v", err)
	}
	if err := mixed.CheckURL(ctx, "https://app.internal.test:8443/"); !errors.Is(err, ErrEgressDenied) {
		t.Fatalf("CheckURL allowed domain:8443 on private IP approved only on :9999: %v", err)
	}
	if err := mixed.CheckURLPinned(ctx, "https://app.internal.test:8443/", netip.MustParseAddr("10.0.0.2")); !errors.Is(err, ErrEgressDenied) {
		t.Fatalf("CheckURLPinned allowed domain:8443 on private IP approved only on :9999: %v", err)
	}

	// CheckURL / CheckURLPinned port checks including trailing empty colon.
	if err := p.CheckURL(ctx, "http://10.0.0.2:19321/api"); err != nil {
		t.Fatalf("CheckURL denied allowed IP:port: %v", err)
	}
	if err := p.CheckURL(ctx, "http://10.0.0.2/api"); !errors.Is(err, ErrEgressDenied) {
		t.Fatalf("CheckURL allowed default port 80 when only :19321 approved: %v", err)
	}
	if err := p.CheckURL(ctx, "http://10.0.0.2:/api"); !errors.Is(err, ErrEgressDenied) {
		t.Fatalf("CheckURL allowed trailing empty colon: %v", err)
	}
	if err := dp.CheckURL(ctx, "https://example.test:8443/"); err != nil {
		t.Fatalf("CheckURL denied allowed domain:port: %v", err)
	}
	if err := dp.CheckURL(ctx, "https://example.test/"); !errors.Is(err, ErrEgressDenied) {
		t.Fatalf("CheckURL allowed default port 443 when only :8443 approved: %v", err)
	}
	if err := dp.CheckURLPinned(ctx, "https://example.test:8443/", netip.MustParseAddr("93.184.216.34")); err != nil {
		t.Fatalf("CheckURLPinned denied allowed domain:port: %v", err)
	}
	if err := dp.CheckURLPinned(ctx, "https://example.test/", netip.MustParseAddr("93.184.216.34")); !errors.Is(err, ErrEgressDenied) {
		t.Fatalf("CheckURLPinned allowed wrong port: %v", err)
	}
}

func TestValidateExecRequestPortEntries(t *testing.T) {
	t.Parallel()
	req := ExecRequest{
		Argv:         []string{"true"},
		ScopeDomains: []string{"=API.Example.COM.:8443", "=bücher.example:8443", "bad.example:0", "bad.example:080", "bad.example:"},
		ScopeCIDRs:   []string{"10.0.0.2/32:19321", "[::ffff:192.0.2.1]:8443", "[2001:DB8::1]:443", "10.0.0.2:65536", "10.0.0.2:abc", "2001:db8::/32:443"},
	}
	if err := ValidateExecRequest(&req); err != nil {
		t.Fatal(err)
	}
	wantDomains := []string{"=api.example.com:8443", "=bücher.example:8443"}
	wantCIDRs := []string{"10.0.0.2:19321", "192.0.2.1:8443", "[2001:db8::1]:443"}
	if !slices.Equal(req.ScopeDomains, wantDomains) {
		t.Fatalf("ScopeDomains = %v, want %v", req.ScopeDomains, wantDomains)
	}
	if !slices.Equal(req.ScopeCIDRs, wantCIDRs) {
		t.Fatalf("ScopeCIDRs = %v, want %v", req.ScopeCIDRs, wantCIDRs)
	}
}

func TestEgressProxyEnforcesPortScope(t *testing.T) {
	t.Parallel()
	targetLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer targetLn.Close()
	allowedPort := targetLn.Addr().(*net.TCPAddr).Port
	blockedPort := allowedPort + 1
	if blockedPort > 65535 {
		blockedPort = allowedPort - 1
	}

	targetSrv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	})}
	go func() { _ = targetSrv.Serve(targetLn) }()
	defer targetSrv.Close()

	// Route through a custom dialer targeting 10.0.0.2 (non-loopback) so the test
	// does not depend on runner loopback overrides.
	pol, err := NewEgressPolicy("t", nil, []string{FormatScopeCIDRPort(netip.MustParsePrefix("10.0.0.2/32"), allowedPort)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	pol.Dialer = func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, targetLn.Addr().String())
	}

	ep := NewEgressProxy(pol)
	httpLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	socksLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		httpLn.Close()
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = ep.httpServer.Serve(wireListener{httpLn}) }()
	go func() { _ = ep.ServeSOCKS5(ctx, socksLn) }()
	defer ep.Close()

	proxyURL, _ := url.Parse("http://" + httpLn.Addr().String())
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}

	// Plain HTTP to allowed port succeeds.
	resp, err := client.Get("http://" + FormatScopeCIDRPort(netip.MustParsePrefix("10.0.0.2/32"), allowedPort) + "/")
	if err != nil {
		t.Fatalf("allowed plain HTTP failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("allowed plain HTTP status = %d, want 200", resp.StatusCode)
	}

	// Plain HTTP to non-approved port is denied with 403.
	resp, err = client.Get("http://" + FormatScopeCIDRPort(netip.MustParsePrefix("10.0.0.2/32"), blockedPort) + "/")
	if err != nil {
		t.Fatalf("blocked plain HTTP errored: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("blocked plain HTTP status = %d, want 403", resp.StatusCode)
	}

	// HTTP CONNECT to non-approved port is denied with 403.
	conn, err := net.Dial("tcp", httpLn.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	blockedTarget := FormatScopeCIDRPort(netip.MustParsePrefix("10.0.0.2/32"), blockedPort)
	_, _ = io.WriteString(conn, "CONNECT "+blockedTarget+" HTTP/1.1\r\nHost: "+blockedTarget+"\r\n\r\n")
	cresp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatal(err)
	}
	cresp.Body.Close()
	if cresp.StatusCode != http.StatusForbidden {
		t.Fatalf("blocked CONNECT status = %d, want 403", cresp.StatusCode)
	}

	// SOCKS5 CONNECT to non-approved port returns 0x02 (not allowed by ruleset).
	sc, err := net.Dial("tcp", socksLn.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer sc.Close()
	_, _ = sc.Write([]byte{0x05, 0x01, 0x00})
	greeting := make([]byte, 2)
	if _, err := io.ReadFull(sc, greeting); err != nil {
		t.Fatal(err)
	}
	req := []byte{0x05, 0x01, 0x00, 0x01, 10, 0, 0, 2, byte(blockedPort >> 8), byte(blockedPort)}
	_, _ = sc.Write(req)
	reply := make([]byte, 10)
	if _, err := io.ReadFull(sc, reply); err != nil {
		t.Fatal(err)
	}
	if reply[1] != 0x02 {
		t.Fatalf("blocked SOCKS5 reply code = 0x%02x, want 0x02", reply[1])
	}
}

func TestSplitHostPortDefaultRejectsMalformed(t *testing.T) {
	t.Parallel()
	if h, p, err := splitHostPortDefault("[::1]", 443); err != nil || h != "::1" || p != 443 {
		t.Fatalf("bare bracketed IPv6 = (%q, %d, %v), want (::1, 443, nil)", h, p, err)
	}
	if h, p, err := splitHostPortDefault("::1", 443); err != nil || h != "::1" || p != 443 {
		t.Fatalf("bare IPv6 = (%q, %d, %v), want (::1, 443, nil)", h, p, err)
	}
	for _, bad := range []string{"10.0.0.2:19321:80", "example.com:bad", "10.0.0.2:"} {
		if h, p, err := splitHostPortDefault(bad, 443); err == nil {
			t.Errorf("splitHostPortDefault(%q) = (%q, %d), want error", bad, h, p)
		}
	}
}

func TestScopeFingerprintAndKubePortRules(t *testing.T) {
	t.Parallel()
	fpA := scopeFingerprint(nil, []string{"10.0.0.2:19321"}, nil)
	fpB := scopeFingerprint(nil, []string{"10.0.0.2:8080"}, nil)
	fpC := scopeFingerprint(nil, []string{"10.0.0.2"}, nil)
	if fpA == fpB || fpA == fpC || fpB == fpC {
		t.Fatalf("scopeFingerprint did not distinguish ports: %q %q %q", fpA, fpB, fpC)
	}

	b := &KubernetesBackend{}
	filtered := b.scopeForCluster([]string{"203.0.113.5:8443", "10.0.0.2:19321"})
	if !slices.Equal(filtered, []string{"203.0.113.5:8443"}) {
		t.Fatalf("scopeForCluster = %v, want [203.0.113.5:8443]", filtered)
	}
	rules := scopeCIDRRules([]string{"203.0.113.5:8443", "198.51.100.0/24", "[2001:db8::1]:443", "bad:0"})
	if len(rules) != 3 || rules[0].port != 8443 || rules[1].port != 0 || rules[2].port != 443 {
		t.Fatalf("scopeCIDRRules = %+v", rules)
	}
	if !strings.Contains(FormatScopeCIDRPort(rules[2].prefix, rules[2].port), "[2001:db8::1]:443") {
		t.Fatalf("unexpected IPv6 rule format: %+v", rules[2])
	}
}
