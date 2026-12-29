package agent

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Autumn-27/artex/sandbox"
	"github.com/Autumn-27/artex/wire"
	actool "github.com/Autumn-27/norma/tool"
)

func setWireEgressProxyForTest(t *testing.T, taskID, addr string) {
	t.Helper()
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split proxy addr %q: %v", addr, err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("parse proxy port %q: %v", portStr, err)
	}
	st := wireEgressState(taskID)
	wireEgressMu.Lock()
	prev := st.entry
	st.entry = wireEgressProxyEntry{host: host, port: port, scopeKey: "test", revision: 1, gen: prev.gen + 1}
	wireEgressMu.Unlock()
	t.Cleanup(func() {
		wireEgressMu.Lock()
		delete(wireEgressStates, taskID)
		wireEgressMu.Unlock()
	})
}

func startTestSOCKSEgressProxy(t *testing.T, taskID string, domains, cidrs []string, deny []sandbox.DenyRule) (string, string) {
	t.Helper()
	logPath := filepath.Join(t.TempDir(), "egress.jsonl")
	logger := sandbox.NewEgressLogger(taskID, logPath, io.Discard)
	t.Cleanup(logger.Close)
	pol, err := sandbox.NewEgressPolicy(taskID, domains, cidrs, logger)
	if err != nil {
		t.Fatalf("NewEgressPolicy: %v", err)
	}
	if len(deny) > 0 {
		if err := pol.SetDeny(deny); err != nil {
			t.Fatalf("SetDeny: %v", err)
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen socks5: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	proxy := sandbox.NewEgressProxy(pol)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = proxy.ServeSOCKS5(ctx, ln) }()
	return ln.Addr().String(), logPath
}

func readEgressEntries(t *testing.T, logPath string, wantMin int) []sandbox.EgressLogEntry {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		raw, err := os.ReadFile(logPath)
		if err == nil {
			var entries []sandbox.EgressLogEntry
			sc := bufio.NewScanner(strings.NewReader(string(raw)))
			for sc.Scan() {
				var e sandbox.EgressLogEntry
				if json.Unmarshal(sc.Bytes(), &e) == nil {
					entries = append(entries, e)
				}
			}
			if len(entries) >= wantMin || time.Now().After(deadline) {
				return entries
			}
		} else if time.Now().After(deadline) {
			t.Fatalf("read egress log %s: %v", logPath, err)
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func TestWireToolsSandboxRoutesThroughTaskEgressProxyAndAudits(t *testing.T) {
	requireSandboxForTest(t)
	const taskID = "2580-route"

	var traceSeen atomic.Bool
	var dupCLSeen atomic.Bool
	var raceHits atomic.Int32
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				data := readSent(c)
				s := string(data)
				if strings.HasPrefix(s, "TRACE ") {
					traceSeen.Store(true)
				}
				if strings.Count(s, "Content-Length:") >= 2 {
					dupCLSeen.Store(true)
				}
				if strings.Contains(s, "/race") {
					raceHits.Add(1)
				}
				if strings.Contains(s, "UNION+SELECT") {
					_, _ = io.WriteString(c, "HTTP/1.1 403 Forbidden\r\nContent-Length: 7\r\nConnection: close\r\n\r\nblocked")
					return
				}
				_, _ = io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok")
			}(conn)
		}
	}()

	proxyAddr, logPath := startTestSOCKSEgressProxy(t, taskID, nil, []string{"127.0.0.1/32"}, nil)
	setWireEgressProxyForTest(t, taskID, proxyAddr)

	rec := &fakeWireRecorder{}
	ctx := wireTestContext(taskID, []string{"127.0.0.1/32"}, rec)
	// Even with a panel-level global proxy configured, required sandbox mode
	// must route wire traffic strictly through the task egress proxy.
	ctx = WithWireUpstreamProxy(ctx, "http://127.0.0.1:1")
	base := "http://" + ln.Addr().String()
	ts := NewToolSet(nil, "worker")

	rawWireIn, _ := json.Marshal(map[string]any{
		"url":      base + "/trace",
		"raw_wire": "TRACE /trace HTTP/1.1\r\nHost: internal.vhost\r\nContent-Length: 0\r\nContent-Length: 0\r\n\r\n",
	})
	if res, err := ts.rawHTTPTool().Call(ctx, rawWireIn, &actool.ToolContext{}); err != nil || res.IsError {
		t.Fatalf("RawHTTP raw_wire via SOCKS5 egress proxy failed: err=%v res=%s", err, res.Flatten())
	}
	if !traceSeen.Load() || !dupCLSeen.Load() {
		t.Fatalf("raw TCP framing altered: trace=%v dupCL=%v", traceSeen.Load(), dupCLSeen.Load())
	}

	wafIn, _ := json.Marshal(map[string]any{
		"waf_differential": map[string]any{
			"benign_baseline": map[string]any{
				"method":  "POST",
				"url":     base + "/search",
				"headers": []map[string]string{{"name": "Content-Type", "value": "application/x-www-form-urlencoded"}},
				"body":    "q=hello",
			},
			"blocked_probe": map[string]any{
				"method":  "POST",
				"url":     base + "/search",
				"headers": []map[string]string{{"name": "Content-Type", "value": "application/x-www-form-urlencoded"}},
				"body":    "q=UNION+SELECT",
			},
			"variants": []string{wire.WAFChunkedSplit},
		},
	})
	if res, err := ts.rawHTTPTool().Call(ctx, wafIn, &actool.ToolContext{}); err != nil || res.IsError {
		t.Fatalf("WAFDifferential via SOCKS5 egress proxy failed: err=%v res=%s", err, res.Flatten())
	}

	desyncIn, _ := json.Marshal(map[string]any{
		"desync_probe": map[string]any{
			"carrier": map[string]any{
				"method":  "POST",
				"url":     base + "/car",
				"headers": []map[string]string{{"name": "Host", "value": "internal.vhost.invalid"}, {"name": "Content-Length", "value": "1"}},
				"body":    "x",
			},
			"smuggled": map[string]any{"method": "GET", "url": "/admin", "headers": []map[string]string{{"name": "Host", "value": "internal.router"}}},
			"follower": map[string]any{"method": "GET", "url": "/witness", "headers": []map[string]string{{"name": "Host", "value": "internal.vhost.invalid"}}},
			"variants": []string{"cl_te"},
		},
	})
	if res, err := ts.rawHTTPTool().Call(ctx, desyncIn, &actool.ToolContext{}); err != nil || res.IsError {
		t.Fatalf("DesyncProbe via SOCKS5 egress proxy failed: err=%v res=%s", err, res.Flatten())
	}

	raceIn, _ := json.Marshal(map[string]any{
		"mode":   wire.ModeLastByteH1,
		"count":  3,
		"single": map[string]any{"url": base + "/race", "method": "GET"},
	})
	if res, err := ts.raceHTTPTool().Call(ctx, raceIn, &actool.ToolContext{}); err != nil || res.IsError {
		t.Fatalf("RaceHTTP via SOCKS5 egress proxy failed: err=%v res=%s", err, res.Flatten())
	}
	if raceHits.Load() != 3 {
		t.Fatalf("RaceHTTP hits = %d, want 3", raceHits.Load())
	}

	entries := readEgressEntries(t, logPath, 4)
	if len(entries) < 4 {
		t.Fatalf("egress.jsonl entries = %d, want >= 4: %+v", len(entries), entries)
	}
	var allowedBytes int64
	for _, e := range entries {
		if e.TaskID != taskID || e.Protocol != "socks5" || e.Decision != "allow" || e.ResolvedIP != "127.0.0.1" {
			t.Fatalf("unexpected egress.jsonl entry: %+v", e)
		}
		allowedBytes += e.Bytes
	}
	if allowedBytes == 0 {
		t.Fatalf("expected non-zero audited bytes in egress.jsonl: %+v", entries)
	}
}

func TestWirePolicyDialSandboxPreservesDomainForSOCKS5H(t *testing.T) {
	requireSandboxForTest(t)
	const taskID = "2580-domain"

	type socksReq struct {
		atyp byte
		host string
		port uint16
	}
	gotCh := make(chan socksReq, 2)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				var greet [3]byte
				if _, err := io.ReadFull(conn, greet[:]); err != nil {
					return
				}
				_, _ = conn.Write([]byte{0x05, 0x00})
				var hdr [4]byte
				if _, err := io.ReadFull(conn, hdr[:]); err != nil {
					return
				}
				var host string
				switch hdr[3] {
				case 0x01:
					var b [4]byte
					if _, err := io.ReadFull(conn, b[:]); err != nil {
						return
					}
					host = net.IP(b[:]).String()
				case 0x03:
					var l [1]byte
					if _, err := io.ReadFull(conn, l[:]); err != nil {
						return
					}
					b := make([]byte, int(l[0]))
					if _, err := io.ReadFull(conn, b); err != nil {
						return
					}
					host = string(b)
				default:
					return
				}
				var portBuf [2]byte
				if _, err := io.ReadFull(conn, portBuf[:]); err != nil {
					return
				}
				gotCh <- socksReq{atyp: hdr[3], host: host, port: binary.BigEndian.Uint16(portBuf[:])}
				_, _ = conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
			}(c)
		}
	}()

	setWireEgressProxyForTest(t, taskID, ln.Addr().String())
	ctx := WithSandboxRunInfo(t.Context(), SandboxRunInfo{
		TaskID:       taskID,
		ScopeDomains: []string{"app.example.test"},
		ScopeCIDRs:   []string{"198.51.100.10/32"},
	})
	ctx = sandbox.WithResolver(ctx, offlineResolver(map[string]string{
		"app.example.test": "198.51.100.10",
	}))

	dial := wirePolicyDial(ctx, "RawHTTP")
	conn, err := dial(ctx, "tcp", "app.example.test:443")
	if err != nil {
		t.Fatalf("domain dial via socks5h: %v", err)
	}
	_ = conn.Close()
	got := <-gotCh
	if got.atyp != 0x03 || got.host != "app.example.test" || got.port != 443 {
		t.Fatalf("domain SOCKS5 request = %+v, want atyp=3 host=app.example.test port=443", got)
	}

	conn, err = dial(ctx, "tcp", "198.51.100.10:8080")
	if err != nil {
		t.Fatalf("IP literal dial via socks5: %v", err)
	}
	_ = conn.Close()
	got = <-gotCh
	if got.atyp != 0x01 || got.host != "198.51.100.10" || got.port != 8080 {
		t.Fatalf("IP SOCKS5 request = %+v, want atyp=1 host=198.51.100.10 port=8080", got)
	}
}

func TestWirePolicyDialSandboxFailsClosedWithoutProxy(t *testing.T) {
	requireSandboxForTest(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, "direct-bypass")
	}))
	defer srv.Close()

	// Case 1: missing task context.
	missingCtx := WithSandboxRunInfo(t.Context(), SandboxRunInfo{ScopeCIDRs: []string{"127.0.0.1/32"}})
	if conn, err := wirePolicyDial(missingCtx, "RawHTTP")(missingCtx, "tcp", srv.Listener.Addr().String()); err == nil || !wire.IsLocalError(err) {
		if conn != nil {
			_ = conn.Close()
		}
		t.Fatalf("missing task id = err=%v local=%v, want local error", err, wire.IsLocalError(err))
	}

	// Case 2: no runner and no registered task egress proxy.
	const taskNoRunner = "2580-no-runner"
	ctx := WithSandboxRunInfo(t.Context(), SandboxRunInfo{TaskID: taskNoRunner, ScopeCIDRs: []string{"127.0.0.1/32"}})
	if conn, err := wirePolicyDial(ctx, "RawHTTP")(ctx, "tcp", srv.Listener.Addr().String()); err == nil || !wire.IsLocalError(err) || !strings.Contains(err.Error(), "no sandbox runner configured") {
		if conn != nil {
			_ = conn.Close()
		}
		t.Fatalf("no runner = err=%v local=%v", err, wire.IsLocalError(err))
	}

	// Case 3: unreachable registered proxy must never fall back to a direct dial.
	const taskDead = "2580-dead-proxy"
	deadLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadAddr := deadLn.Addr().String()
	_ = deadLn.Close()
	setWireEgressProxyForTest(t, taskDead, deadAddr)
	deadCtx := WithSandboxRunInfo(t.Context(), SandboxRunInfo{TaskID: taskDead, ScopeCIDRs: []string{"127.0.0.1/32"}})
	if conn, err := wirePolicyDial(deadCtx, "RawHTTP")(deadCtx, "tcp", srv.Listener.Addr().String()); err == nil || !wire.IsLocalError(err) || !strings.Contains(err.Error(), "refusing direct connection from panel") {
		if conn != nil {
			_ = conn.Close()
		}
		t.Fatalf("dead proxy = err=%v local=%v", err, wire.IsLocalError(err))
	}

	if hits.Load() != 0 {
		t.Fatalf("target reached directly %d times", hits.Load())
	}
}

type stubWireEnsureRunner struct {
	mu      sync.Mutex
	calls   int
	lastReq sandbox.ExecRequest
	hosts   []string
}

func (r *stubWireEnsureRunner) Exec(ctx context.Context, taskID string, req sandbox.ExecRequest) (sandbox.ExecResponse, error) {
	r.mu.Lock()
	r.calls++
	r.lastReq = req
	hosts := append([]string(nil), r.hosts...)
	r.mu.Unlock()
	time.Sleep(30 * time.Millisecond)
	return sandbox.ExecResponse{ExitCode: 0, ProxyHosts: hosts, ProxyRevision: 1}, nil
}

func (r *stubWireEnsureRunner) CancelExec(context.Context, string, string) error { return nil }

func TestWireEnsureProxyDeduplicatesAndFailsClosedOnMissingHost(t *testing.T) {
	requireSandboxForTest(t)
	runner := &stubWireEnsureRunner{}
	SetSandboxExecutor(&SandboxExecutor{Mode: sandbox.ModeRequired, Runner: runner})
	const taskID = "2580-ensure"
	t.Cleanup(func() {
		wireEgressMu.Lock()
		delete(wireEgressStates, taskID)
		wireEgressMu.Unlock()
	})
	info := SandboxRunInfo{TaskID: taskID, ScopeCIDRs: []string{"127.0.0.1/32"}}
	ctx := WithSandboxRunInfo(t.Context(), info)

	// Concurrent callers without a recorded proxy serialize into one runner exec
	// and fail closed when the runner omits ProxyHosts.
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, _, _, errs[idx] = ensureWireEgressProxy(ctx, "RawHTTP", info, false, 0)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err == nil || !strings.Contains(err.Error(), "did not report a task egress proxy host") {
			t.Fatalf("errs[%d] = %v, want missing proxy host error", i, err)
		}
	}
	runner.mu.Lock()
	if runner.calls == 0 || len(runner.lastReq.Argv) != 1 || runner.lastReq.Argv[0] != "true" {
		t.Fatalf("unexpected runner calls=%d argv=%v", runner.calls, runner.lastReq.Argv)
	}
	runner.mu.Unlock()

	// Once a proxy host is returned, concurrent cold-start callers share a single
	// runner exec, stale-gen retries skip duplicate refreshes, and a changed
	// deny rule forces reconciliation.
	runner.mu.Lock()
	runner.hosts = []string{"artex-egress-2580"}
	before := runner.calls
	runner.mu.Unlock()

	var coldWG sync.WaitGroup
	coldErrs := make([]error, 4)
	gens := make([]uint64, 4)
	for i := range coldErrs {
		coldWG.Add(1)
		go func(idx int) {
			defer coldWG.Done()
			var addr string
			addr, gens[idx], _, coldErrs[idx] = ensureWireEgressProxy(ctx, "RawHTTP", info, false, 0)
			if coldErrs[idx] == nil && addr != "artex-egress-2580:1080" {
				t.Errorf("cold-start addr[%d] = %q, want artex-egress-2580:1080", idx, addr)
			}
		}(i)
	}
	coldWG.Wait()
	for i, err := range coldErrs {
		if err != nil {
			t.Fatalf("coldErrs[%d] = %v", i, err)
		}
	}
	runner.mu.Lock()
	after := runner.calls
	runner.mu.Unlock()
	if after != before+1 {
		t.Fatalf("concurrent cold-start runner calls = %d, want %d", after-before, 1)
	}

	firstGen := gens[0]
	_, secondGen, ensuredForce, err := ensureWireEgressProxy(ctx, "RawHTTP", info, true, firstGen)
	if err != nil || !ensuredForce || secondGen == firstGen {
		t.Fatalf("force refresh = gen=%d ensured=%v err=%v", secondGen, ensuredForce, err)
	}
	addr2, _, ensured2, err := ensureWireEgressProxy(ctx, "RawHTTP", info, true, firstGen)
	if err != nil || ensured2 || addr2 != "artex-egress-2580:1080" {
		t.Fatalf("stale-gen retry = addr=%q ensured=%v err=%v", addr2, ensured2, err)
	}

	narrowInfo := SandboxRunInfo{
		TaskID:     taskID,
		ScopeCIDRs: []string{"127.0.0.1/32"},
		DenyRules:  []sandbox.DenyRule{{Kind: "exact_ip", Pattern: "127.0.0.1"}},
	}
	narrowCtx := WithSandboxRunInfo(t.Context(), narrowInfo)
	_, _, ensuredScope, err := ensureWireEgressProxy(narrowCtx, "RawHTTP", narrowInfo, false, 0)
	if err != nil || !ensuredScope {
		t.Fatalf("changed deny rule did not reconcile proxy: ensured=%v err=%v", ensuredScope, err)
	}
}

func TestWirePolicyDialSandboxProxyDenialIsLocalError(t *testing.T) {
	requireSandboxForTest(t)
	const taskID = "2580-deny"
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer srv.Close()

	// Proxy enforces a deny rule that the panel context does not yet reflect.
	proxyAddr, logPath := startTestSOCKSEgressProxy(t, taskID, nil, []string{"127.0.0.1/32"}, []sandbox.DenyRule{
		{Kind: "exact_ip", Pattern: "127.0.0.1"},
	})
	setWireEgressProxyForTest(t, taskID, proxyAddr)

	ctx := WithSandboxRunInfo(t.Context(), SandboxRunInfo{TaskID: taskID, ScopeCIDRs: []string{"127.0.0.1/32"}})
	conn, err := wirePolicyDial(ctx, "RawHTTP")(ctx, "tcp", srv.Listener.Addr().String())
	if conn != nil {
		_ = conn.Close()
	}
	if err == nil || !wire.IsLocalError(err) || !strings.Contains(err.Error(), "egress denied by task egress proxy") {
		t.Fatalf("proxy denial = err=%v local=%v", err, wire.IsLocalError(err))
	}
	if hits.Load() != 0 {
		t.Fatalf("denied target reached %d times", hits.Load())
	}
	entries := readEgressEntries(t, logPath, 1)
	if len(entries) != 1 || entries[0].Decision != "deny" || entries[0].Protocol != "socks5" {
		t.Fatalf("egress.jsonl entries = %+v, want single socks5 deny", entries)
	}
}

func TestDialSOCKS5ConnectReplyCodesAndProtocolMismatch(t *testing.T) {
	cases := []struct {
		code  byte
		local bool
	}{
		{0x01, true},
		{0x02, true},
		{0x03, false},
		{0x04, false},
		{0x05, false},
		{0x06, false},
		{0x07, true},
		{0x08, true},
	}
	for _, tc := range cases {
		err := socks5ReplyError(tc.code, "198.51.100.1:443")
		se, ok := err.(*wireSOCKS5Error)
		if !ok || se.local != tc.local {
			t.Errorf("code 0x%02x: got %#v, want local=%v", tc.code, err, tc.local)
		}
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_, _ = io.WriteString(c, "HTTP/1.1 400 Bad Request\r\n\r\n")
	}()
	if conn, err := dialSOCKS5Connect(t.Context(), ln.Addr().String(), "198.51.100.1:443"); err == nil || !strings.Contains(err.Error(), errWireProxyProtocol.Error()) {
		if conn != nil {
			_ = conn.Close()
		}
		t.Fatalf("non-SOCKS5 answer = %v, want %v", err, errWireProxyProtocol)
	}
}
