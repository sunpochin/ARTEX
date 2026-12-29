package db

import (
	"strings"
	"testing"
)

func TestParseTaskScopeDomainPortStrict(t *testing.T) {
	t.Parallel()
	valid := []struct {
		kind, in, wantDom string
		wantPort          int
	}{
		{"subdomain", "api.example.com", "api.example.com", 0},
		{"subdomain", "API.Example.COM.:8443", "api.example.com", 8443},
		{"exact_host", "app.example.com:9443", "app.example.com", 9443},
		{"root_domain", "sub.example.com:8080", "example.com", 8080},
	}
	for _, tc := range valid {
		dom, port, err := parseTaskScopeDomain(tc.kind, tc.in)
		if err != nil {
			t.Errorf("parseTaskScopeDomain(%q, %q): unexpected err %v", tc.kind, tc.in, err)
			continue
		}
		if dom != tc.wantDom || portValOrZero(port) != tc.wantPort {
			t.Errorf("parseTaskScopeDomain(%q, %q) = (%q, %d), want (%q, %d)", tc.kind, tc.in, dom, portValOrZero(port), tc.wantDom, tc.wantPort)
		}
	}
	invalid := []string{
		"example.com:", "example.com:0", "example.com:080", "example.com:65536",
		"example.com:https", "example.com:80:443", "[::1]:8080",
	}
	for _, in := range invalid {
		if dom, port, err := parseTaskScopeDomain("exact_host", in); err == nil {
			t.Errorf("parseTaskScopeDomain(exact_host, %q) = (%q, %d), want error", in, dom, portValOrZero(port))
		}
	}
}

func TestParseTaskScopeIPCIDRPort(t *testing.T) {
	t.Parallel()
	valid := []struct {
		kind, in, wantKind, wantNet string
		wantPort                    int
	}{
		{"ip", "10.0.0.2:19321", "ip", "10.0.0.2/32", 19321},
		{"cidr", "10.0.0.2/32:19321", "ip", "10.0.0.2/32", 19321},
		{"cidr", "10.0.0.10/24:8080", "cidr", "10.0.0.0/24", 8080},
		{"ip", "[2001:DB8::1]:443", "ip", "2001:db8::1/128", 443},
		{"ip", "[::ffff:192.0.2.1]:8443", "ip", "192.0.2.1/32", 8443},
		{"cidr", "[2001:db8::/32]:443", "cidr", "2001:db8::/32", 443},
		{"ip", "10.0.0.2", "ip", "10.0.0.2/32", 0},
	}
	for _, tc := range valid {
		k, n, port, err := parseTaskScopeIPCIDRPort(tc.kind, tc.in)
		if err != nil {
			t.Errorf("parseTaskScopeIPCIDRPort(%q, %q): unexpected err %v", tc.kind, tc.in, err)
			continue
		}
		if k != tc.wantKind || n != tc.wantNet || portValOrZero(port) != tc.wantPort {
			t.Errorf("parseTaskScopeIPCIDRPort(%q, %q) = (%q, %q, %d), want (%q, %q, %d)",
				tc.kind, tc.in, k, n, portValOrZero(port), tc.wantKind, tc.wantNet, tc.wantPort)
		}
	}
	invalid := []string{
		"10.0.0.2:", "10.0.0.2:0", "10.0.0.2:080", "10.0.0.2:65536",
		"10.0.0.2:abc", "[10.0.0.2]:80", "2001:db8::/32:80", "0.0.0.0/0:80",
	}
	for _, in := range invalid {
		if k, n, port, err := parseTaskScopeIPCIDRPort("ip", in); err == nil {
			t.Errorf("parseTaskScopeIPCIDRPort(ip, %q) = (%q, %q, %d), want error", in, k, n, portValOrZero(port))
		}
	}
}

func TestPortScopeCoverageAndGuards(t *testing.T) {
	t.Parallel()
	p19321 := 19321
	p22 := 22
	p8443 := 8443

	// Port-restricted row never covers portless or a different port.
	if scopeRowCovers(TaskScope{Kind: "ip", Net: "10.0.0.2/32", Port: &p19321}, TaskScope{Kind: "ip", Net: "10.0.0.2/32"}) {
		t.Fatal("port-scoped ip row covered portless ip row")
	}
	if scopeRowCovers(TaskScope{Kind: "ip", Net: "10.0.0.2/32", Port: &p19321}, TaskScope{Kind: "ip", Net: "10.0.0.2/32", Port: &p22}) {
		t.Fatal("port-scoped ip row covered different port")
	}
	if !scopeRowCovers(TaskScope{Kind: "ip", Net: "10.0.0.2/32", Port: &p19321}, TaskScope{Kind: "ip", Net: "10.0.0.2/32", Port: &p19321}) {
		t.Fatal("port-scoped ip row did not cover identical ip:port")
	}
	if !scopeRowCovers(TaskScope{Kind: "ip", Net: "10.0.0.2/32"}, TaskScope{Kind: "ip", Net: "10.0.0.2/32", Port: &p19321}) {
		t.Fatal("portless ip row did not cover port-scoped ip row")
	}

	grants := []ScopeEgress{
		{Kind: "cidr", Value: "10.0.0.2/32", Port: &p19321},
		{Kind: "exact_host", Value: "api.example.com", Port: &p8443},
	}
	if grantsCoverScope(grants, "ip", 0, "", "10.0.0.2/32", "") {
		t.Fatal("port-scoped CIDR grant covered portless ip")
	}
	if grantsCoverScopePort(grants, "ip", 0, "", "10.0.0.2/32", "", &p22) {
		t.Fatal("port-scoped CIDR grant covered different port")
	}
	if !grantsCoverScopePort(grants, "ip", 0, "", "10.0.0.2/32", "", &p19321) {
		t.Fatal("port-scoped CIDR grant did not cover matching port")
	}
	if grantsCoverScope(grants, "exact_host", 0, "api.example.com", "", "") {
		t.Fatal("port-scoped exact_host grant covered portless exact_host")
	}
	if !grantsCoverScopePort(grants, "exact_host", 0, "api.example.com", "", "", &p8443) {
		t.Fatal("port-scoped exact_host grant did not cover matching port")
	}

	if !strings.Contains(declaredScopeFilter, "d.port IS NULL OR (ts.port IS NOT NULL AND ts.port = d.port)") {
		t.Fatal("declaredScopeFilter missing port restriction guard")
	}
	if !strings.Contains(coverageScopeMatches, "ts.port IS NULL") || !strings.Contains(contextIPMatch, "port IS NULL") {
		t.Fatal("coverage CTEs missing port IS NULL guard")
	}
}
