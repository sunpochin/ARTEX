package server

import (
	"testing"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/sandbox"
)

func TestEgressDenialsRespectPortGrants(t *testing.T) {
	t.Parallel()
	p19321 := 19321
	grants := []db.ScopeEgress{
		{Kind: "cidr", Value: "10.0.0.2/32", Port: &p19321},
		{Kind: "exact_host", Value: "api.example.com", Port: &p19321},
	}
	if egressGranted("10.0.0.2", grants) || egressGranted("api.example.com", grants) {
		t.Fatal("port-scoped grants marked portless host approved")
	}
	if !egressGrantedPort("10.0.0.2", 19321, grants) || egressGrantedPort("10.0.0.2", 22, grants) {
		t.Fatal("egressGrantedPort did not enforce IP port")
	}
	if !egressGrantedPort("api.example.com", 19321, grants) || egressGrantedPort("api.example.com", 443, grants) {
		t.Fatal("egressGrantedPort did not enforce exact_host port")
	}
	entries := []sandbox.EgressLogEntry{
		{TS: "2026-12-30T00:00:01Z", Host: "10.0.0.2", Port: 22, Decision: "deny"},
		{TS: "2026-12-30T00:00:02Z", Host: "api.example.com", Port: 19321, Decision: "deny"},
	}
	got := egressDenials(entries, grants)
	approved := map[string]bool{}
	for _, h := range got {
		approved[h.Host] = h.Approved
	}
	if approved["10.0.0.2"] {
		t.Fatal("denied port 22 on 10.0.0.2 was falsely marked approved by :19321 grant")
	}
	if !approved["api.example.com"] {
		t.Fatal("denied port 19321 on api.example.com was not marked approved by :19321 grant")
	}
}

func TestPortScopedHelpersFailClosed(t *testing.T) {
	t.Parallel()
	p8443 := 8443
	if hostCoveredByScopeDomains("example.com", []string{"example.com:8443", "=example.com:8443"}) {
		t.Fatal("port-scoped domain covered entire host")
	}
	if !hostCoveredByScopeDomains("example.com", []string{"example.com"}) {
		t.Fatal("portless domain stopped covering host")
	}
	if hostCoveredByApprovedTaskScopes("example.com", []db.TaskScope{{Kind: "subdomain", Domain: "example.com", ApprovedByOperator: true, Port: &p8443}}) {
		t.Fatal("port-scoped TaskScope covered entire host")
	}
	if hosts := singleLabelScopeHosts([]string{"intranet:8443"}, []db.TaskScope{{Kind: "subdomain", Domain: "svc", ApprovedByOperator: true, Port: &p8443}}); len(hosts) != 0 {
		t.Fatalf("singleLabelScopeHosts included port-scoped entries: %v", hosts)
	}
	targets := extractDeclaredSignalTargets(
		[]db.ScopeEgress{{Kind: "domain", Value: "example.com", Port: &p8443}},
		[]db.TaskScope{{Kind: "subdomain", Domain: "api.example.com", Source: "manual", Port: &p8443}},
	)
	if len(targets) != 0 {
		t.Fatalf("extractDeclaredSignalTargets included port-scoped entries: %+v", targets)
	}
	if got := scopeApprovalTarget(db.TaskScope{Kind: "ip", Net: "10.0.0.2/32", Port: &p8443}); got != "10.0.0.2/32:8443" {
		t.Fatalf("scopeApprovalTarget = %q, want 10.0.0.2/32:8443", got)
	}
}
