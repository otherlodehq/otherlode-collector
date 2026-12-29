//go:build unix

package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	otherlodepb "buf.build/gen/go/otherlode/otherlode/protocolbuffers/go/otherlode/v1"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	"go.otherlode.dev/collector/ingest"
	"go.otherlode.dev/collector/internal/tokenfile"
)

const (
	childMarker = "COLLECTOR_TEST_CHILD"

	processSecret      = "0123456789abcdef0123456789abcdef"
	processFingerprint = "427a00b7cb261746"

	blockedLiteral = "blocked-9f1c"
	hiddenLiteral  = "hidden-5d08"
	unknownValue   = "unknown-c41e"
	keptLiteral    = "kept-4ab2"

	processDeadline = 20 * time.Second
)

func TestMain(m *testing.M) {
	if os.Getenv(childMarker) != "" {
		tokenReloadInterval = 20 * time.Millisecond
		decodeSlotWait = 100 * time.Millisecond
		readHeaderTimeout = time.Second
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			os.Exit(3)
		}()
		os.Args = os.Args[:1]
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type process struct {
	t       *testing.T
	cmd     *exec.Cmd
	url     string
	mu      sync.Mutex
	output  strings.Builder
	changed chan struct{}
	exited  chan struct{}
	err     error
}

func startProcess(t *testing.T, env map[string]string) *process {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = []string{childMarker + "=1", "GOMAXPROCS=4"}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	if _, err := cmd.StdinPipe(); err != nil {
		t.Fatalf("stdin pipe: %v", err)
	}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	p := &process{t: t, cmd: cmd, changed: make(chan struct{}, 1), exited: make(chan struct{})}
	go func() {
		lines := bufio.NewReader(pipe)
		for {
			line, err := lines.ReadString('\n')
			p.mu.Lock()
			p.output.WriteString(line)
			p.mu.Unlock()
			select {
			case p.changed <- struct{}{}:
			default:
			}
			if err != nil {
				break
			}
		}
		p.err = cmd.Wait()
		close(p.exited)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-p.exited
	})
	return p
}

func (p *process) logs() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.output.String()
}

func (p *process) logged(substrings []string) bool {
	for line := range strings.Lines(p.logs()) {
		found := true
		for _, s := range substrings {
			found = found && strings.Contains(line, s)
		}
		if found {
			return true
		}
	}
	return false
}

func (p *process) awaitLog(substrings ...string) bool {
	p.t.Helper()
	deadline := time.After(processDeadline)
	for !p.logged(substrings) {
		select {
		case <-p.changed:
		case <-p.exited:
			return p.logged(substrings)
		case <-deadline:
			p.t.Fatalf("collector did not log %q\n%s", substrings, p.logs())
		}
	}
	return true
}

func (p *process) waitLog(substrings ...string) {
	p.t.Helper()
	if !p.awaitLog(substrings...) {
		p.t.Fatalf("collector exited before logging %q: %v\n%s", substrings, p.err, p.logs())
	}
}

func (p *process) waitExit() int {
	p.t.Helper()
	select {
	case <-p.exited:
	case <-time.After(processDeadline):
		p.t.Fatalf("collector did not exit\n%s", p.logs())
	}
	var exit *exec.ExitError
	if errors.As(p.err, &exit) {
		return exit.ExitCode()
	}
	if p.err != nil {
		p.t.Fatalf("wait: %v", p.err)
	}
	return 0
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find a free port: %v", err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	return addr
}

func serveProcess(t *testing.T, env map[string]string) *process {
	t.Helper()
	for attempt := 1; ; attempt++ {
		addr := freeAddr(t)
		env["OTHERLODE_COLLECTOR_ADDR"] = addr
		p := startProcess(t, env)
		p.url = "http://" + addr
		if p.awaitLog(`"msg":"otherlode-collector listening"`, `"addr":"`+addr+`"`) {
			return p
		}
		if attempt == 5 || !strings.Contains(p.logs(), "address already in use") {
			t.Fatalf("collector did not start: %v\n%s", p.err, p.logs())
		}
	}
}

func (p *process) stop() {
	p.t.Helper()
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		p.t.Fatalf("signal: %v", err)
	}
	if code := p.waitExit(); code != 0 {
		p.t.Fatalf("exit code %d after SIGTERM\n%s", code, p.logs())
	}
}

type answer struct {
	status     int
	retryAfter string
	err        error
}

func (p *process) post(service, token, client string) answer {
	manifest := &otherlodepb.ProbeManifest{
		Resource: &otherlodepb.ResourceAttributes{
			ServiceName: service, ServiceInstanceId: "i1", RunId: "r1",
			Environment: proto.String("staging"), ServiceNamespace: proto.String("other"),
		},
		Probes: []*otherlodepb.ProbeLocation{{ClassName: "com.example.A", BranchSites: []*otherlodepb.BranchSite{{
			Condition: []*otherlodepb.ConditionPart{
				{Kind: otherlodepb.ConditionPartKind_STRING_LITERAL, Text: blockedLiteral},
				{Kind: otherlodepb.ConditionPartKind_STRING_LITERAL, Text: keptLiteral},
			},
		}}}},
	}
	return p.send(ingest.ManifestPath, manifest, token, client)
}

func (p *process) send(path string, msg proto.Message, token, client string) answer {
	body, err := proto.Marshal(msg)
	if err != nil {
		return answer{err: err}
	}
	ctx, cancel := context.WithTimeout(context.Background(), processDeadline)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url+path, bytes.NewReader(body))
	if err != nil {
		return answer{err: err}
	}
	req.Header.Set("Content-Type", "application/x-protobuf")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if client != "" {
		req.Header.Set("X-Test-Client", client)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return answer{err: err}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return answer{status: resp.StatusCode, retryAfter: resp.Header.Get("Retry-After")}
}

func (p *process) postAsync(service, token, client string) <-chan answer {
	got := make(chan answer, 1)
	go func() { got <- p.post(service, token, client) }()
	return got
}

func (p *process) expect(a answer, status int) {
	p.t.Helper()
	if a.err != nil || a.status != status {
		p.t.Fatalf("answer = %d, %v, want %d\n%s", a.status, a.err, status, p.logs())
	}
}

func (p *process) metrics() string {
	p.t.Helper()
	resp, err := http.Get(p.url + "/metrics")
	if err != nil {
		p.t.Fatalf("metrics: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		p.t.Fatalf("metrics: %v", err)
	}
	return string(body)
}

func receive[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(processDeadline):
		t.Fatalf("nothing arrived: %s", what)
		panic("unreachable")
	}
}

var ingestPaths = []string{ingest.DeltaBatchPath, ingest.ManifestPath, ingest.StaticBaselinePath, ingest.ClassListingPath}

type resourced interface {
	proto.Message
	GetResource() *otherlodepb.ResourceAttributes
}

func emptyPayload(path string) resourced {
	switch path {
	case ingest.DeltaBatchPath:
		return new(otherlodepb.DeltaBatch)
	case ingest.ManifestPath:
		return new(otherlodepb.ProbeManifest)
	case ingest.StaticBaselinePath:
		return new(otherlodepb.StaticBaseline)
	default:
		return new(otherlodepb.ClassListing)
	}
}

func payloadWithSecrets(path string) resourced {
	resource := &otherlodepb.ResourceAttributes{ServiceName: "svc", ServiceInstanceId: "i1", RunId: "r1"}
	sites := []*otherlodepb.BranchSite{{Condition: []*otherlodepb.ConditionPart{
		{Kind: otherlodepb.ConditionPartKind_STRING_LITERAL, Text: blockedLiteral},
		{Kind: otherlodepb.ConditionPartKind_STRING_LITERAL, Text: hiddenLiteral},
	}}}
	var msg resourced
	switch path {
	case ingest.DeltaBatchPath:
		msg = &otherlodepb.DeltaBatch{Resource: resource}
	case ingest.ManifestPath:
		msg = &otherlodepb.ProbeManifest{Resource: resource, Probes: []*otherlodepb.ProbeLocation{{ClassName: "com.example.A", BranchSites: sites}}}
	case ingest.StaticBaselinePath:
		msg = &otherlodepb.StaticBaseline{Resource: resource, ScannedAt: 1, ChunkCount: 1, DeclaredClasses: []*otherlodepb.DeclaredClass{{
			ClassName: "com.example.A", Methods: []*otherlodepb.DeclaredMethod{{MethodName: "a", BranchSites: sites}},
		}}}
	default:
		msg = &otherlodepb.ClassListing{Resource: resource, ListedAt: 1, ChunkCount: 1}
	}
	msg.ProtoReflect().SetUnknown(protowire.AppendString(protowire.AppendTag(nil, 999, protowire.BytesType), unknownValue))
	return msg
}

type backendRequest struct {
	header  http.Header
	path    string
	body    []byte
	message resourced
}

type standInBackend struct {
	*httptest.Server
	requests chan backendRequest
	release  chan struct{}
}

func newStandInBackend(t *testing.T) *standInBackend {
	t.Helper()
	b := &standInBackend{requests: make(chan backendRequest, 100), release: make(chan struct{})}
	done := make(chan struct{})
	b.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		message := emptyPayload(r.URL.Path)
		if err != nil || proto.Unmarshal(body, message) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		b.requests <- backendRequest{header: r.Header.Clone(), path: r.URL.Path, body: body, message: message}
		if message.GetResource().GetServiceName() == "held" {
			select {
			case <-b.release:
			case <-done:
			}
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(func() {
		close(done)
		b.Close()
	})
	return b
}

func (b *standInBackend) next(t *testing.T) backendRequest {
	t.Helper()
	return receive(t, b.requests, "a request at the backend")
}

func checkForwarded(t *testing.T, got backendRequest, key string, texts ...string) {
	t.Helper()
	if v := got.header.Get("Authorization"); v != "Bearer "+key {
		t.Errorf("backend Authorization = %q, want the forward key %q", v, key)
	}
	if v := got.header.Get("Otherlode-Redaction"); v != processFingerprint {
		t.Errorf("Otherlode-Redaction = %q, want %q", v, processFingerprint)
	}
	manifest, ok := got.message.(*otherlodepb.ProbeManifest)
	if !ok {
		t.Fatalf("the backend got %T, want a manifest", got.message)
	}
	condition := manifest.GetProbes()[0].GetBranchSites()[0].GetCondition()
	for i, want := range texts {
		if condition[i].GetText() != want {
			t.Errorf("forwarded literal %d = %q, want %q", i, condition[i].GetText(), want)
		}
	}
}

func checkNoSecretsLogged(t *testing.T, p *process, never ...string) {
	t.Helper()
	logs := p.logs()
	for _, s := range never {
		if strings.Contains(logs, s) {
			t.Errorf("the log holds %q:\n%s", s, logs)
		}
	}
}

func TestMain_EveryDocumentedSettingTakesEffect(t *testing.T) {
	t.Run("token files, patterns, stamps and limits", func(t *testing.T) {
		backend := newStandInBackend(t)
		agentFile := writeTokenFile(t, "agent-one\n")
		keyFile := writeTokenFile(t, "key-one\n")
		p := serveProcess(t, map[string]string{
			"OTHERLODE_COLLECTOR_LOG_LEVEL":                "debug",
			"OTHERLODE_COLLECTOR_AUTH_TOKEN_FILE":          agentFile,
			"OTHERLODE_COLLECTOR_FORWARD_URL":              backend.URL,
			"OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN_FILE":  keyFile,
			"OTHERLODE_COLLECTOR_REDACT_BLOCKED_VALUES":    "^blocked\n^hidden",
			"OTHERLODE_COLLECTOR_REDACT_SECRET":            processSecret,
			"OTHERLODE_COLLECTOR_ENVIRONMENT":              "prod",
			"OTHERLODE_COLLECTOR_ENVIRONMENT_ACTION":       "upsert",
			"OTHERLODE_COLLECTOR_SERVICE_NAMESPACE":        "shop",
			"OTHERLODE_COLLECTOR_SERVICE_NAMESPACE_ACTION": "upsert",
			"OTHERLODE_COLLECTOR_RATE_LIMIT_RPS":           "0.001",
			"OTHERLODE_COLLECTOR_RATE_LIMIT_BURST":         "2",
			"OTHERLODE_COLLECTOR_RATE_LIMIT_IPV6_PREFIX":   "64",
			"OTHERLODE_COLLECTOR_CLIENT_IP_HEADER":         "X-Test-Client",
			"OTHERLODE_COLLECTOR_MAX_CONCURRENT_DECODES":   "1",
			"OTHERLODE_COLLECTOR_MAX_CONCURRENT_FORWARDS":  "1",
		})

		p.expect(p.post("svc", "", "192.0.2.1"), http.StatusUnauthorized)
		p.expect(p.post("svc", "agent-one", "192.0.2.2"), http.StatusAccepted)
		got := backend.next(t)
		checkForwarded(t, got, "key-one", "…", keptLiteral)
		if res := got.message.GetResource(); res.GetEnvironment() != "prod" || res.GetServiceNamespace() != "shop" {
			t.Errorf("forwarded environment %q and namespace %q, want prod and shop", res.GetEnvironment(), res.GetServiceNamespace())
		}
		p.waitLog(`"level":"DEBUG"`, `"msg":"redacted string literals"`)

		slow, err := net.Dial("tcp", strings.TrimPrefix(p.url, "http://"))
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		defer slow.Close()
		if _, err := slow.Write([]byte("GET /healthz HTTP/1.1\r\n")); err != nil {
			t.Fatalf("write: %v", err)
		}

		for i, path := range ingestPaths {
			p.expect(p.send(path, payloadWithSecrets(path), "agent-one", fmt.Sprintf("198.51.100.%d", i+1)), http.StatusAccepted)
			got := backend.next(t)
			if got.path != path {
				t.Errorf("backend path = %q, want %q", got.path, path)
			}
			for _, s := range []string{blockedLiteral, hiddenLiteral, unknownValue} {
				if bytes.Contains(got.body, []byte(s)) {
					t.Errorf("%s forwarded %q", path, s)
				}
			}
			if !got.message.GetResource().GetFieldsStripped() {
				t.Errorf("%s was not marked fields_stripped", path)
			}
		}

		p.expect(p.post("svc", "agent-one", "2001:db8::1"), http.StatusAccepted)
		backend.next(t)
		p.expect(p.post("svc", "agent-one", "2001:db8::2"), http.StatusAccepted)
		backend.next(t)
		limited := p.post("svc", "agent-one", "2001:db8::3")
		p.expect(limited, http.StatusTooManyRequests)
		if len(limited.retryAfter) < 3 {
			t.Errorf("Retry-After = %q, want the wait at 0.001 requests a second", limited.retryAfter)
		}

		replaceTokenFile(t, agentFile, "agent-two\n")
		replaceTokenFile(t, keyFile, "key-two\n")
		p.waitLog(`"msg":"token file changed"`, `"file":"auth"`)
		p.waitLog(`"msg":"token file changed"`, `"file":"forward"`)
		p.expect(p.post("svc", "agent-one", "192.0.2.3"), http.StatusUnauthorized)
		p.expect(p.post("svc", "agent-two", "192.0.2.4"), http.StatusAccepted)
		checkForwarded(t, backend.next(t), "key-two", "…", keptLiteral)

		held := p.postAsync("held", "agent-two", "192.0.2.5")
		backend.next(t)
		second := p.postAsync("svc", "agent-two", "192.0.2.6")
		third := p.postAsync("svc", "agent-two", "192.0.2.7")
		var refused answer
		var waiting <-chan answer
		select {
		case refused = <-second:
			waiting = third
		case refused = <-third:
			waiting = second
		case <-time.After(processDeadline):
			t.Fatal("neither request was refused while one forward and one decode were taken")
		}
		p.expect(refused, http.StatusServiceUnavailable)
		if want := `otherlode_collector_ingest_rejected_total{payload="manifest",reason="busy"} 1`; !strings.Contains(p.metrics(), want) {
			t.Fatalf("the refusal was not for a decode slot, want %s in\n%s", want, p.metrics())
		}
		if n := len(backend.requests); n != 0 {
			t.Fatalf("%d more requests reached the backend while one forward was in flight", n)
		}
		backend.release <- struct{}{}
		p.expect(receive(t, held, "the held answer"), http.StatusAccepted)
		p.expect(receive(t, waiting, "the waiting answer"), http.StatusAccepted)
		backend.next(t)

		if err := slow.SetReadDeadline(time.Now().Add(processDeadline)); err != nil {
			t.Fatalf("deadline: %v", err)
		}
		if _, err := io.ReadAll(slow); errors.Is(err, os.ErrDeadlineExceeded) {
			t.Error("the server kept a connection that never finished its headers")
		}

		inFlight := p.postAsync("held", "agent-two", "192.0.2.8")
		backend.next(t)
		if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatalf("signal: %v", err)
		}
		p.waitLog(`"msg":"shutting down"`)
		waitUntil(t, processDeadline, func() bool {
			conn, err := net.Dial("tcp", strings.TrimPrefix(p.url, "http://"))
			if err != nil {
				return true
			}
			conn.Close()
			return false
		})
		select {
		case backend.release <- struct{}{}:
		case <-time.After(processDeadline):
			t.Fatal("the backend gave up on the request in flight")
		}
		p.expect(receive(t, inFlight, "the answer to the request in flight"), http.StatusAccepted)
		if code := p.waitExit(); code != 0 {
			t.Fatalf("exit code %d after SIGTERM\n%s", code, p.logs())
		}
		checkNoSecretsLogged(t, p, blockedLiteral, hiddenLiteral, processSecret, "agent-one", "agent-two", "key-one", "key-two")
	})

	t.Run("token values, secret file and all literals", func(t *testing.T) {
		backend := newStandInBackend(t)
		p := serveProcess(t, map[string]string{
			"OTHERLODE_COLLECTOR_LOG_LEVEL":           "debug",
			"OTHERLODE_COLLECTOR_AUTH_TOKEN":          "agent-one",
			"OTHERLODE_COLLECTOR_FORWARD_URL":         backend.URL,
			"OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN":  "key-one",
			"OTHERLODE_COLLECTOR_REDACT_ALL_LITERALS": "true",
			"OTHERLODE_COLLECTOR_REDACT_SECRET_FILE":  writeTokenFile(t, processSecret+"\n"),
		})
		p.expect(p.post("svc", "", ""), http.StatusUnauthorized)
		p.expect(p.post("svc", "agent-one", ""), http.StatusAccepted)
		checkForwarded(t, backend.next(t), "key-one", "…", "…")
		p.stop()
		checkNoSecretsLogged(t, p, blockedLiteral, keptLiteral, processSecret, "agent-one", "key-one")
	})

	t.Run("no auth and forward request timeout", func(t *testing.T) {
		backend := newStandInBackend(t)
		p := serveProcess(t, map[string]string{
			"OTHERLODE_COLLECTOR_INSECURE_NO_AUTH":        "1",
			"OTHERLODE_COLLECTOR_FORWARD_URL":             backend.URL,
			"OTHERLODE_COLLECTOR_FORWARD_REQUEST_TIMEOUT": "1ns",
		})
		p.expect(p.post("svc", "", ""), http.StatusServiceUnavailable)
		if want := `otherlode_collector_forward_failed_total{payload="manifest",reason="timeout"} 1`; !strings.Contains(p.metrics(), want) {
			t.Errorf("want %s in\n%s", want, p.metrics())
		}
		p.stop()
	})

	t.Run("redaction with no forward URL", func(t *testing.T) {
		p := serveProcess(t, map[string]string{
			"OTHERLODE_COLLECTOR_LOG_LEVEL":           "debug",
			"OTHERLODE_COLLECTOR_INSECURE_NO_AUTH":    "true",
			"OTHERLODE_COLLECTOR_REDACT_ALL_LITERALS": "true",
			"OTHERLODE_COLLECTOR_REDACT_SECRET":       processSecret,
		})
		for _, path := range ingestPaths {
			p.expect(p.send(path, payloadWithSecrets(path), "", ""), http.StatusAccepted)
		}
		got := p.metrics()
		for _, want := range []string{
			`redacted_literals_total{payload="manifest"} 2`,
			`redacted_literals_total{payload="static_baseline"} 2`,
			`fields_stripped_total{payload="deltas"} 1`,
			`fields_stripped_total{payload="manifest"} 1`,
			`fields_stripped_total{payload="static_baseline"} 1`,
			`fields_stripped_total{payload="class_listing"} 1`,
		} {
			if !strings.Contains(got, "otherlode_collector_"+want) {
				t.Errorf("want %s in\n%s", want, got)
			}
		}
		p.stop()
		checkNoSecretsLogged(t, p, blockedLiteral, hiddenLiteral, unknownValue, processSecret)
	})

	t.Run("no forward key and a misspelled setting", func(t *testing.T) {
		backend := newStandInBackend(t)
		p := serveProcess(t, map[string]string{
			"OTHERLODE_COLLECTOR_AUTH_TOKEN":    "agent-one",
			"OTHERLODE_COLLECTOR_FORWARD_URL":   backend.URL,
			"OTHERLODE_COLLECTOR_FORWARD_TOKEN": "key-one",
		})
		p.waitLog(`"level":"WARN"`, "OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN and OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN_FILE not set; payloads are forwarded without a key")
		p.waitLog(`"level":"WARN"`, "not a setting of the collector", `"variable":"OTHERLODE_COLLECTOR_FORWARD_TOKEN"`)
		p.expect(p.post("svc", "agent-two", ""), http.StatusUnauthorized)
		p.waitLog(`"level":"WARN"`, "refusing a request whose token is not an agent token")
		p.stop()
		checkNoSecretsLogged(t, p, "key-one", "agent-one", "agent-two")
	})

	refusals := map[string]struct {
		env  map[string]string
		want string
	}{
		"the secret is the agent token": {
			env: map[string]string{
				"OTHERLODE_COLLECTOR_AUTH_TOKEN":          processSecret,
				"OTHERLODE_COLLECTOR_REDACT_ALL_LITERALS": "true",
				"OTHERLODE_COLLECTOR_REDACT_SECRET":       processSecret,
			},
			want: "equals an agent auth token",
		},
		"the secret is the forward key": {
			env: map[string]string{
				"OTHERLODE_COLLECTOR_AUTH_TOKEN":          "agent-one",
				"OTHERLODE_COLLECTOR_FORWARD_URL":         "http://127.0.0.1:1",
				"OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN":  processSecret,
				"OTHERLODE_COLLECTOR_REDACT_ALL_LITERALS": "true",
				"OTHERLODE_COLLECTOR_REDACT_SECRET":       processSecret,
			},
			want: "equals the forward key",
		},
		"a redaction setting is misspelled": {
			env: map[string]string{
				"OTHERLODE_COLLECTOR_AUTH_TOKEN":      "agent-one",
				"OTHERLODE_COLLECTOR_REDACT_LITERALS": "true",
			},
			want: "OTHERLODE_COLLECTOR_REDACT_LITERALS is not a setting of the collector",
		},
		"a pattern does not compile": {
			env: map[string]string{
				"OTHERLODE_COLLECTOR_AUTH_TOKEN":            "agent-one",
				"OTHERLODE_COLLECTOR_REDACT_BLOCKED_VALUES": "[",
			},
			want: "OTHERLODE_COLLECTOR_REDACT_BLOCKED_VALUES line 1",
		},
	}
	for name, c := range refusals {
		t.Run(name, func(t *testing.T) {
			c.env["OTHERLODE_COLLECTOR_ADDR"] = "127.0.0.1:0"
			p := startProcess(t, c.env)
			p.waitLog(`"level":"ERROR"`, c.want)
			if code := p.waitExit(); code != 1 {
				t.Errorf("exit code %d, want 1", code)
			}
			checkNoSecretsLogged(t, p, processSecret)
		})
	}
}

func TestTokenReloadInterval_Is30Seconds(t *testing.T) {
	if tokenfile.ReloadInterval != 30*time.Second {
		t.Errorf("tokenfile.ReloadInterval = %v, want 30s", tokenfile.ReloadInterval)
	}
	if tokenReloadInterval != 30*time.Second {
		t.Errorf("tokenReloadInterval = %v, want 30s", tokenReloadInterval)
	}
}

func TestShutdownTimeout_CoversARequestAndFitsDockerStop(t *testing.T) {
	if shutdownTimeout <= requestBudget {
		t.Errorf("shutdownTimeout = %v, want above requestBudget %v", shutdownTimeout, requestBudget)
	}
	if shutdownTimeout > 10*time.Second {
		t.Errorf("shutdownTimeout = %v, want at most the 10s docker stop waits", shutdownTimeout)
	}
}

func TestServer_Timeouts(t *testing.T) {
	if got := newServer(nil).ReadHeaderTimeout; got != 5*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 5s", got)
	}
	if got := newServer(nil).WriteTimeout; got <= requestBudget {
		t.Errorf("WriteTimeout = %v, want above requestBudget %v", got, requestBudget)
	}
}

func documentedReasons(t *testing.T, counter string) []string {
	t.Helper()
	page, err := os.ReadFile("../../docs/site/monitoring.md")
	if err != nil {
		t.Fatalf("read the docs page: %v", err)
	}
	heading := map[string]string{
		"ingest_rejected_total": "The reasons for a rejected request:",
		"forward_failed_total":  "The reasons for a failed forward",
	}[counter]
	_, rest, found := strings.Cut(string(page), heading)
	if !found {
		t.Fatalf("the docs page has no %q", heading)
	}
	_, table, _ := strings.Cut(rest, "|---|")
	table, _, _ = strings.Cut(table, "\n\n")
	var reasons []string
	for _, row := range strings.Split(table, "\n")[1:] {
		cell := strings.Split(row, "|")[1]
		for reason := range strings.SplitSeq(cell, ",") {
			reasons = append(reasons, strings.Trim(reason, " `"))
		}
	}
	return reasons
}

func TestMetrics_EverySeriesOfAFeatureThatIsOnStartsAtZero(t *testing.T) {
	p := serveProcess(t, map[string]string{
		"OTHERLODE_COLLECTOR_AUTH_TOKEN": "agent-token", "OTHERLODE_COLLECTOR_ENVIRONMENT": "staging", "OTHERLODE_COLLECTOR_SERVICE_NAMESPACE": "shop",
		"OTHERLODE_COLLECTOR_FORWARD_URL": "https://backend.invalid", "OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN": "forward-key",
		"OTHERLODE_COLLECTOR_REDACT_ALL_LITERALS": "true", "OTHERLODE_COLLECTOR_REDACT_SECRET": processSecret,
	})
	var want []string
	add := func(series string, args ...any) {
		want = append(want, fmt.Sprintf("otherlode_collector_"+series+" 0", args...))
	}
	for _, payload := range []string{"deltas", "manifest", "static_baseline", "class_listing"} {
		for _, counter := range []string{"ingest_accepted", "forward_delivered", "fields_stripped", "environment_mismatch", "namespace_mismatch"} {
			add("%s_total{payload=%q}", counter, payload)
		}
		for _, counter := range []string{"ingest_rejected_total", "forward_failed_total"} {
			for _, reason := range documentedReasons(t, counter) {
				add("%s{payload=%q,reason=%q}", counter, payload, reason)
			}
		}
	}
	for _, payload := range []string{"manifest", "static_baseline"} {
		add("redacted_literals_total{payload=%q}", payload)
		add("redacted_case_keys_total{payload=%q}", payload)
	}
	for _, notice := range []string{"service-over-cap", "environment-not-tracked", "unknown"} {
		add("forward_notices_total{notice=%q}", notice)
	}
	add("auth_rejected_total")
	add("rate_limited_total")

	var got []string
	for line := range strings.Lines(p.metrics()) {
		if !strings.HasPrefix(line, "#") {
			got = append(got, strings.TrimSpace(line))
		}
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("series at startup:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestMetrics_AFeatureThatIsOffHasNoSeries(t *testing.T) {
	p := serveProcess(t, map[string]string{"OTHERLODE_COLLECTOR_AUTH_TOKEN": "agent-token"})
	for line := range strings.Lines(p.metrics()) {
		for _, counter := range []string{"forward_", "redacted_", "fields_stripped_", "environment_mismatch_", "namespace_mismatch_"} {
			if strings.HasPrefix(line, "otherlode_collector_"+counter) {
				t.Errorf("series %q for a feature that is off", strings.TrimSpace(line))
			}
		}
	}
}

func TestStartup_SaysWhetherRedactionIsOn(t *testing.T) {
	const off = `"msg":"redaction is off; string literals and branch keys pass through as the agent sent them"`
	plain := serveProcess(t, map[string]string{"OTHERLODE_COLLECTOR_AUTH_TOKEN": "agent-token"})
	plain.waitLog(`"level":"INFO"`, off)

	redacting := serveProcess(t, map[string]string{
		"OTHERLODE_COLLECTOR_AUTH_TOKEN": "agent-token", "OTHERLODE_COLLECTOR_REDACT_ALL_LITERALS": "true", "OTHERLODE_COLLECTOR_REDACT_SECRET": processSecret,
	})
	if strings.Contains(redacting.logs(), off) {
		t.Errorf("a collector that redacts says redaction is off:\n%s", redacting.logs())
	}
}
