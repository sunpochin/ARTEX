package agent

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Autumn-27/artex/sandbox"
	"github.com/Autumn-27/artex/wire"
)

const (
	wireEgressDialTimeout      = 15 * time.Second
	wireEgressHandshakeTimeout = 15 * time.Second
	wireEgressEnsureTimeoutMS  = 15000
)

var (
	errWireProxyDial     = errors.New("task egress proxy dial failed")
	errWireProxyProtocol = errors.New("task egress proxy protocol error")
)

type wireSOCKS5Error struct {
	code  byte
	local bool
	msg   string
}

func (e *wireSOCKS5Error) Error() string { return e.msg }

type wireEgressProxyEntry struct {
	host     string
	port     int // 0 uses sandbox.DefaultSocksPort; set only by package tests.
	scopeKey string
	revision int64
	gen      uint64
}

func (e wireEgressProxyEntry) addr() string {
	if e.host == "" {
		return ""
	}
	port := e.port
	if port <= 0 {
		port = sandbox.DefaultSocksPort
	}
	return net.JoinHostPort(e.host, strconv.Itoa(port))
}

type wireEgressTaskState struct {
	entry    wireEgressProxyEntry
	ensureMu sync.Mutex
}

var (
	wireEgressMu     sync.Mutex
	wireEgressStates = map[string]*wireEgressTaskState{}
)

func wireEgressState(taskID string) *wireEgressTaskState {
	wireEgressMu.Lock()
	defer wireEgressMu.Unlock()
	st := wireEgressStates[taskID]
	if st == nil {
		st = &wireEgressTaskState{}
		wireEgressStates[taskID] = st
	}
	return st
}

// recordWireEgressProxy stores the primary proxy host returned by the runner
// for any task ID (including non-numeric IDs such as retest sessions that
// recordSandboxProxy intentionally excludes from numeric task-scope filtering).
func recordWireEgressProxy(taskID string, revision int64, hosts []string, scopeKey string) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" || len(hosts) == 0 {
		return
	}
	host, ok := sandboxProxyKey(hosts[0])
	if !ok {
		return
	}
	st := wireEgressState(taskID)
	wireEgressMu.Lock()
	defer wireEgressMu.Unlock()
	if revision < st.entry.revision {
		return
	}
	st.entry.host = host
	st.entry.port = 0
	st.entry.revision = revision
	if scopeKey != "" {
		st.entry.scopeKey = scopeKey
	}
	st.entry.gen++
}

// wireEgressScopeKey returns a length-prefixed SHA-256 fingerprint of the
// task's scope, deny rules, and active capture token so wire tools detect when
// the per-task egress proxy must be reconciled before dialing.
func wireEgressScopeKey(info SandboxRunInfo, captureToken string) string {
	h := sha256.New()
	writeStrings := func(items []string) {
		cp := append([]string(nil), items...)
		sort.Strings(cp)
		_, _ = fmt.Fprintf(h, "%d;", len(cp))
		for _, s := range cp {
			_, _ = fmt.Fprintf(h, "%d:%s", len(s), s)
		}
	}
	writeStrings(info.ScopeDomains)
	writeStrings(info.ScopeCIDRs)
	rules := append([]sandbox.DenyRule(nil), info.DenyRules...)
	sort.Slice(rules, func(i, j int) bool {
		if rules[i].Kind != rules[j].Kind {
			return rules[i].Kind < rules[j].Kind
		}
		return rules[i].Pattern < rules[j].Pattern
	})
	_, _ = fmt.Fprintf(h, "%d;", len(rules))
	for _, r := range rules {
		_, _ = fmt.Fprintf(h, "%d:%s%d:%s", len(r.Kind), r.Kind, len(r.Pattern), r.Pattern)
	}
	_, _ = fmt.Fprintf(h, "%d:%s", len(captureToken), captureToken)
	return hex.EncodeToString(h.Sum(nil))
}

func sandboxCaptureToken(ex *SandboxExecutor) string {
	if ex == nil {
		return ""
	}
	capCfg := sandboxCapture(ex)
	if capCfg == nil {
		return ""
	}
	return capCfg.Token
}

// wireEgressTargetAddr preserves domain names for SOCKS5 ATYP=0x03 (socks5h)
// so domain-scoped tasks pass the proxy's own policy check and DNS pinning,
// while IP literals send the already-validated pinned address directly.
func wireEgressTargetAddr(host string, port int, pinned netip.Addr) string {
	bare := strings.TrimPrefix(strings.TrimSuffix(strings.TrimSpace(host), "]"), "[")
	if _, err := netip.ParseAddr(bare); err == nil {
		return net.JoinHostPort(pinned.String(), strconv.Itoa(port))
	}
	return net.JoinHostPort(bare, strconv.Itoa(port))
}

// ensureWireEgressProxy returns the SOCKS5 address of the task's egress proxy
// and reconciles it via the runner when missing, stale, or after a dial failure.
// When retryFromGen > 0, another goroutine that already refreshed the proxy
// skips a redundant runner exec (preventing RaceHTTP thundering herds).
func ensureWireEgressProxy(ctx context.Context, toolName string, info SandboxRunInfo, force bool, retryFromGen uint64) (string, uint64, bool, error) {
	taskID := strings.TrimSpace(info.TaskID)
	execCtx := ctx
	if _, ok := SandboxRunInfoFromContext(execCtx); !ok {
		execCtx = WithSandboxRunInfo(execCtx, info)
	}
	freshInfo, err := CurrentSandboxRunInfo(execCtx)
	if err != nil {
		return "", 0, false, fmt.Errorf("sandbox %s blocked: %w", toolName, err)
	}
	ex := activeSandboxExecutor.Load()
	scopeKey := wireEgressScopeKey(freshInfo, sandboxCaptureToken(ex))
	st := wireEgressState(taskID)

	wireEgressMu.Lock()
	entry := st.entry
	wireEgressMu.Unlock()
	if !force && entry.host != "" && (entry.scopeKey == scopeKey || ex == nil || ex.Runner == nil) {
		return entry.addr(), entry.gen, false, nil
	}

	st.ensureMu.Lock()
	defer st.ensureMu.Unlock()

	wireEgressMu.Lock()
	entry = st.entry
	wireEgressMu.Unlock()
	if force && retryFromGen > 0 && entry.host != "" && entry.gen != retryFromGen {
		return entry.addr(), entry.gen, false, nil
	}
	if !force && entry.host != "" && (entry.scopeKey == scopeKey || ex == nil || ex.Runner == nil) {
		return entry.addr(), entry.gen, false, nil
	}
	if ex == nil || ex.Runner == nil {
		return "", entry.gen, false, fmt.Errorf("sandbox %s blocked: task egress proxy unavailable (no sandbox runner configured)", toolName)
	}

	// Ensure the task's egress proxy is started with the latest scope, deny rules,
	// and capture-net attachment without falling back to a direct panel dial.
	resp, err := execInSandbox(execCtx, []string{"true"}, freshInfo.TaskDir, wireEgressEnsureTimeoutMS, nil, true)
	if err != nil {
		return "", entry.gen, true, fmt.Errorf("sandbox %s blocked: failed to prepare task egress proxy: %w", toolName, err)
	}
	if resp.ExitCode != 0 {
		return "", entry.gen, true, fmt.Errorf("sandbox %s blocked: failed to prepare task egress proxy (exit %d)", toolName, resp.ExitCode)
	}
	wireEgressMu.Lock()
	entry = st.entry
	wireEgressMu.Unlock()
	if entry.host == "" {
		return "", entry.gen, true, fmt.Errorf("sandbox %s blocked: runner did not report a task egress proxy host", toolName)
	}
	return entry.addr(), entry.gen, true, nil
}

// dialTaskEgressSOCKS5 opens a raw TCP tunnel to target through the task's
// per-task egress proxy SOCKS5 listener so wire tools inherit network
// containment, proxy-side policy checks, DNS pinning, and egress.jsonl audit.
func dialTaskEgressSOCKS5(ctx context.Context, toolName string, info SandboxRunInfo, target string) (net.Conn, error) {
	if strings.TrimSpace(info.TaskID) == "" {
		return nil, wire.WrapLocalError(fmt.Errorf("sandbox %s blocked: missing sandbox task context", toolName))
	}
	proxyAddr, gen, ensured, err := ensureWireEgressProxy(ctx, toolName, info, false, 0)
	if err != nil {
		return nil, wire.WrapLocalError(err)
	}
	conn, err := dialSOCKS5Connect(ctx, proxyAddr, target)
	if err == nil {
		return conn, nil
	}
	if errors.Is(err, errWireProxyDial) && !ensured {
		// Only trigger a forced runner refresh when a runner is attached; with
		// no runner, keep the unreachable-proxy diagnostic rather than replacing
		// it with a generic missing-runner message.
		if ex := activeSandboxExecutor.Load(); ex != nil && ex.Runner != nil {
			retryAddr, _, _, rerr := ensureWireEgressProxy(ctx, toolName, info, true, gen)
			if rerr != nil {
				return nil, wire.WrapLocalError(rerr)
			}
			proxyAddr = retryAddr
			conn, err = dialSOCKS5Connect(ctx, proxyAddr, target)
			if err == nil {
				return conn, nil
			}
		}
	}
	if errors.Is(err, errWireProxyDial) {
		return nil, wire.WrapLocalError(fmt.Errorf("sandbox %s blocked: task egress proxy %s unreachable (%w); refusing direct connection from panel (ensure traffic capture chaining is enabled on artex-runner and the panel can reach the proxy on capture-net)", toolName, proxyAddr, err))
	}
	if errors.Is(err, errWireProxyProtocol) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, wire.WrapLocalError(fmt.Errorf("sandbox %s blocked: task egress proxy %s failed (%w)", toolName, proxyAddr, err))
	}
	var se *wireSOCKS5Error
	if errors.As(err, &se) && se.local {
		return nil, wire.WrapLocalError(fmt.Errorf("sandbox %s blocked: %s", toolName, se.msg))
	}
	return nil, err
}

// dialSOCKS5Connect performs an RFC 1928 no-auth SOCKS5 CONNECT without local
// DNS resolution and without buffering past the reply, returning the raw TCP
// connection so wire tools preserve exact framing, TLS/ALPN, and half-close.
func dialSOCKS5Connect(ctx context.Context, proxyAddr, target string) (net.Conn, error) {
	host, portStr, err := net.SplitHostPort(target)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid target %q: %v", errWireProxyProtocol, target, err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("%w: invalid port %q", errWireProxyProtocol, portStr)
	}
	var d net.Dialer
	d.Timeout = wireEgressDialTimeout
	d.KeepAlive = 30 * time.Second
	conn, err := d.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %v", errWireProxyDial, err)
	}
	stopCancel := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopCancel()
	fail := func(err error) (net.Conn, error) {
		_ = conn.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	deadline := time.Now().Add(wireEgressHandshakeTimeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)

	if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		return fail(fmt.Errorf("%w: greeting write: %v", errWireProxyProtocol, err))
	}
	var method [2]byte
	if _, err := io.ReadFull(conn, method[:]); err != nil {
		return fail(fmt.Errorf("%w: greeting read: %v", errWireProxyProtocol, err))
	}
	if method[0] != 0x05 || method[1] != 0x00 {
		return fail(fmt.Errorf("%w: proxy refused SOCKS5 no-auth method", errWireProxyProtocol))
	}

	req := make([]byte, 0, 7+len(host))
	req = append(req, 0x05, 0x01, 0x00)
	if addr, err := netip.ParseAddr(host); err == nil && addr.Zone() == "" {
		addr = addr.Unmap()
		if addr.Is4() {
			b := addr.As4()
			req = append(req, 0x01)
			req = append(req, b[:]...)
		} else {
			b := addr.As16()
			req = append(req, 0x04)
			req = append(req, b[:]...)
		}
	} else {
		if len(host) == 0 || len(host) > 255 {
			return fail(fmt.Errorf("%w: invalid SOCKS5 hostname length %d", errWireProxyProtocol, len(host)))
		}
		req = append(req, 0x03, byte(len(host)))
		req = append(req, host...)
	}
	req = binary.BigEndian.AppendUint16(req, uint16(port))
	if _, err := conn.Write(req); err != nil {
		return fail(fmt.Errorf("%w: CONNECT write: %v", errWireProxyProtocol, err))
	}

	var reply [4]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		return fail(fmt.Errorf("%w: CONNECT reply read: %v", errWireProxyProtocol, err))
	}
	if reply[0] != 0x05 {
		return fail(fmt.Errorf("%w: invalid SOCKS5 reply version %d", errWireProxyProtocol, reply[0]))
	}
	if reply[1] != 0x00 {
		return fail(socks5ReplyError(reply[1], target))
	}
	var addrLen int
	switch reply[3] {
	case 0x01:
		addrLen = 4
	case 0x04:
		addrLen = 16
	case 0x03:
		var l [1]byte
		if _, err := io.ReadFull(conn, l[:]); err != nil {
			return fail(fmt.Errorf("%w: bound domain length read: %v", errWireProxyProtocol, err))
		}
		addrLen = int(l[0])
	default:
		return fail(fmt.Errorf("%w: invalid SOCKS5 reply address type %d", errWireProxyProtocol, reply[3]))
	}
	if _, err := io.ReadFull(conn, make([]byte, addrLen+2)); err != nil {
		return fail(fmt.Errorf("%w: bound address read: %v", errWireProxyProtocol, err))
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

func socks5ReplyError(code byte, target string) error {
	switch code {
	case 0x01:
		return &wireSOCKS5Error{code: code, local: true, msg: fmt.Sprintf("task egress proxy failed (SOCKS5 reply %d) for %s", code, target)}
	case 0x02:
		return &wireSOCKS5Error{code: code, local: true, msg: fmt.Sprintf("egress denied by task egress proxy (SOCKS5 reply %d) for %s", code, target)}
	case 0x03:
		return &wireSOCKS5Error{code: code, msg: fmt.Sprintf("target network unreachable via task egress proxy (SOCKS5 reply %d) for %s", code, target)}
	case 0x04:
		return &wireSOCKS5Error{code: code, msg: fmt.Sprintf("target host unreachable via task egress proxy (SOCKS5 reply %d) for %s", code, target)}
	case 0x05:
		return &wireSOCKS5Error{code: code, msg: fmt.Sprintf("target connection refused via task egress proxy (SOCKS5 reply %d) for %s", code, target)}
	case 0x06:
		return &wireSOCKS5Error{code: code, msg: fmt.Sprintf("target connection timed out via task egress proxy (SOCKS5 reply %d) for %s", code, target)}
	default:
		return &wireSOCKS5Error{code: code, local: true, msg: fmt.Sprintf("task egress proxy rejected CONNECT (SOCKS5 reply %d) for %s", code, target)}
	}
}
