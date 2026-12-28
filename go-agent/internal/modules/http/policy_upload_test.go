package http

import (
	"bytes"
	"context"
	"fmt"
	"io"
	stdhttp "net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type uploadChecks func(context.Context, policy.ModuleRequest) (policy.ModuleResponse, error)

func (f uploadChecks) Evaluate(ctx context.Context, request policy.ModuleRequest) (policy.ModuleResponse, error) {
	return f(ctx, request)
}

func uploadPolicyServer(t testing.TB, plugin string, mode sdk.PolicyMode, web bool, evaluate uploadChecks) *Server {
	t.Helper()
	webConfig := ""
	if web {
		webConfig = `{"default_mode":"deny"}`
	}
	return uploadPolicyServerWithConfig(t, plugin, "0.5.0", mode, webConfig, evaluate)
}

func uploadPolicyServerWithConfig(t testing.TB, plugin, version string, mode sdk.PolicyMode, webConfig string, evaluate uploadChecks) *Server {
	t.Helper()
	ip := model.PolicyStage{Kind: model.PolicyKindIP, PolicyID: "waf-default", InstanceID: "waf-default", PluginID: plugin, PluginVersion: version,
		PackageDigest: "pkg-digest", ArtifactPath: "verified/policy.wasm", ArtifactDigest: "artifact-digest", SignatureVerified: true, SignerKeyID: "release", SignerFingerprint: "signer-fingerprint",
		ABI: model.PolicyABIV1, ExtensionPoints: []string{policy.ExtensionHTTP, policy.ExtensionL4},
		DeclaredScopes: []string{"http.inspect", "l4.inspect", "policy.trusted-source"}, GrantedScopes: []string{"http.inspect", "l4.inspect", "policy.trusted-source"},
		ResourceGroupID: "group-a", ResourceBudget: model.PolicyResourceBudget{TimeoutMS: 20, MemoryBytes: 32 << 20, Concurrency: 64, InputBytes: 128 << 10, OutputBytes: 4096},
		FailurePolicy:  model.PolicyFailurePolicy{OnError: "fail-closed", OnBudget: "fail-closed", Restart: "never", CoreFallback: "preserve"},
		PolicySettings: &sdk.PolicySettingsSnapshot{Version: sdk.PolicySettingsVersion{Revision: 1, InstanceVersion: 1}, Settings: sdk.PolicyModeSettings{Handling: sdk.PolicyModeHandlingRaw, DefaultMode: &mode}},
	}
	var stages []model.PolicyStage
	if mode != "" {
		stages = append(stages, ip)
	}
	if webConfig != "" {
		stage := model.ClonePolicyStage(ip)
		stage.Config = []byte(webConfig)
		stage.Kind = model.PolicyKindWAF
		stage.PolicySettings = nil
		stage.ExtensionPoints = []string{policy.ExtensionHTTP}
		stages = append(stages, stage)
	}
	evaluator, err := policy.NewGenerationEvaluator("upload", []model.PluginPolicy{{ID: "effective", Revision: 1, Stages: stages}}, evaluate, observability.NewRecorder(nil))
	if err != nil {
		t.Fatal(err)
	}
	return &Server{policyEvaluator: evaluator}
}

func uploadPolicyRule() model.HTTPRule {
	return model.HTTPRule{ID: 4, PolicyRef: &model.PolicyRef{ID: "effective"}, TrustedProxyRanges: []string{"192.0.2.0/24"}}
}

type observedUpload struct {
	io.Reader
	reads, closes int
}

func (b *observedUpload) Read(p []byte) (int, error) { b.reads++; return b.Reader.Read(p) }
func (b *observedUpload) Close() error               { b.closes++; return nil }

func TestUploadDefersWebInspectionUntilAfterIP(t *testing.T) {
	data := bytes.Repeat([]byte("data"), 20000)
	for _, tc := range []struct {
		name                        string
		ip                          sdk.PolicyMode
		web, blockIP, allowed, read bool
		stages                      []model.PolicyKind
	}{
		{"ip-only", sdk.PolicyModeEnforce, false, false, true, false, []model.PolicyKind{model.PolicyKindIP}},
		{"observe-only", sdk.PolicyModeObserve, false, true, true, false, []model.PolicyKind{model.PolicyKindIP}},
		{"ip-block", sdk.PolicyModeEnforce, true, true, false, false, []model.PolicyKind{model.PolicyKindIP}},
		{"ip-allow-web-check", sdk.PolicyModeEnforce, true, false, true, true, []model.PolicyKind{model.PolicyKindIP, model.PolicyKindWAF}},
		{"ip-observe-web-check", sdk.PolicyModeObserve, true, true, true, true, []model.PolicyKind{model.PolicyKindIP, model.PolicyKindWAF}},
		{"web-only", "", true, false, true, true, []model.PolicyKind{model.PolicyKindWAF}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &observedUpload{Reader: bytes.NewReader(data)}
			req := httptest.NewRequest(stdhttp.MethodPost, "https://example.test/upload?item=1", body)
			req.Header.Set("X-Forwarded-For", "198.51.100.84")
			req.Header.Set("X-Test", "present")
			var stages []model.PolicyKind
			srv := uploadPolicyServer(t, "waf", tc.ip, tc.web, func(ctx context.Context, m policy.ModuleRequest) (policy.ModuleResponse, error) {
				stages = append(stages, m.PolicyKind)
				for field, want := range map[string]string{"source.ip": "198.51.100.84", policy.FieldRequestMethod: "POST", policy.FieldRequestHost: "example.test", policy.FieldRequestPath: "/upload"} {
					if got, err := m.Host.ReadField(ctx, field); err != nil || string(got) != want {
						t.Fatalf("%s=%q, %v", field, got, err)
					}
				}
				if m.PolicyKind == model.PolicyKindIP {
					if body.reads != 0 {
						t.Fatalf("IP check waited for %d reads", body.reads)
					}
					if tc.blockIP {
						return policy.ModuleResponse{Action: policy.ActionDeny}, nil
					}
				} else {
					if body.reads == 0 {
						t.Fatal("web checks skipped body")
					}
					got, err := m.Host.ReadBodyWindow(ctx, 0, httpPolicyBodyWindowBytes)
					if err != nil || !bytes.Equal(got, data[:8192]) {
						t.Fatalf("incomplete window %d, %v", len(got), err)
					}
					for field, want := range map[string]string{policy.FieldRequestQuery: "item=1", policy.FieldRequestHeaderPrefix + "x-test": "present"} {
						if got, err := m.Host.ReadField(ctx, field); err != nil || string(got) != want {
							t.Fatalf("%s=%q, %v", field, got, err)
						}
					}
				}
				return policy.ModuleResponse{Action: policy.ActionAllow}, nil
			})
			decision, ok := srv.allowPolicyRequest(req, uploadPolicyRule())
			if ok != tc.allowed || decision.Degraded || !slices.Equal(stages, tc.stages) || (body.reads > 0) != tc.read || (!tc.read && req.Body != body) {
				t.Fatalf("decision %+v stages=%v reads=%d", decision, stages, body.reads)
			}
			if ok {
				replay, err := io.ReadAll(req.Body)
				if err != nil || !bytes.Equal(replay, data) {
					t.Fatalf("modified upload: %d %v", len(replay), err)
				}
			}
			if err := req.Body.Close(); err != nil || body.closes != 1 {
				t.Fatalf("close calls=%d err=%v", body.closes, err)
			}
		})
	}
}

func TestDeferredUploadFailsClosedAndLeavesOtherPluginsUnchanged(t *testing.T) {
	for _, tc := range []struct {
		name, plugin             string
		web, badHeaders, allowed bool
		calls                    int
	}{
		{"ip-only-oversized-header", "waf", false, true, true, 1},
		{"web-bad-headers", "waf", true, true, false, 1},
		{"web-reader-failure", "waf", true, false, false, 1},
		{"other-plugin-read-failure", "other", false, false, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(stdhttp.MethodPost, "https://example.test/upload", failingReader{})
			if tc.badHeaders {
				req.Header.Set("X-Large", strings.Repeat("x", httpPolicyHeaderValueBytes+1))
			}
			calls := 0
			srv := uploadPolicyServer(t, tc.plugin, sdk.PolicyModeEnforce, tc.web, func(ctx context.Context, m policy.ModuleRequest) (policy.ModuleResponse, error) {
				calls++
				return policy.ModuleResponse{Action: policy.ActionAllow}, nil
			})
			d, ok := srv.allowPolicyRequest(req, uploadPolicyRule())
			if ok != tc.allowed || calls != tc.calls {
				t.Fatalf("decision=%+v calls=%d", d, calls)
			}
		})
	}
}

func BenchmarkPolicyUpload(b *testing.B) {
	data := bytes.Repeat([]byte("data"), 20000)
	rule := uploadPolicyRule()
	for _, tc := range []struct {
		name       string
		web, block bool
		size       int64
	}{
		{"IP", false, false, int64(len(data))},
		{"IPBlock", true, true, int64(len(data))},
		{"Web", true, false, int64(len(data))},
		{"Chunked", true, false, -1},
		{"Full", true, false, int64(len(data))},
		{"FullChunked", true, false, -1},
		{"Small", true, false, 400},
	} {
		b.Run(tc.name, func(b *testing.B) {
			req := httptest.NewRequest(stdhttp.MethodPost, "https://example.test/upload?item=1", nil)
			req.ContentLength = tc.size
			req.Header.Set("X-Test", "test")
			cfg := ""
			if tc.web {
				cfg = `{"default_mode":"deny"}`
			}
			if strings.HasPrefix(tc.name, "Full") {
				cfg = `{"default_mode":"deny","body_inspect_max_bytes":65536}`
			}
			srv := uploadPolicyServerWithConfig(b, "waf", "0.5.0", sdk.PolicyModeEnforce, cfg, func(ctx context.Context, m policy.ModuleRequest) (policy.ModuleResponse, error) {
				if tc.block {
					return policy.ModuleResponse{Action: policy.ActionDeny}, nil
				}
				return policy.ModuleResponse{Action: policy.ActionAllow}, nil
			})
			b.ReportAllocs()
			for b.Loop() {
				req.Body = io.NopCloser(bytes.NewReader(data))
				d, ok := srv.allowPolicyRequest(req, rule)
				if d.Degraded || ok == tc.block {
					b.Fatal(d)
				}
				req.Body.Close()
			}
		})
	}
}

func TestPolicyUploadWindowBoundaries(t *testing.T) {
	for _, size := range []int{0, 1, httpPolicyBodyWindowBytes - 1, httpPolicyBodyWindowBytes, httpPolicyBodyWindowBytes + 1, httpPolicyBodyWindowBytes * 3} {
		for _, chunked := range []bool{false, true} {
			data := bytes.Repeat([]byte("s"), size)
			source := bytes.NewReader(data)
			req := httptest.NewRequest(stdhttp.MethodPost, "https://example.test", io.NopCloser(source))
			req.ContentLength = int64(size)
			if chunked {
				req.ContentLength = -1
			}
			win, err := prepareHTTPPolicyBodyWindow(req, httpPolicyBodyWindowBytes)
			if err != nil || win.Complete() != (size <= httpPolicyBodyWindowBytes) {
				t.Fatalf("size=%d chunked=%v complete=%v err=%v", size, chunked, win.Complete(), err)
			}
			prefix := win.Prefix()
			if !bytes.Equal(prefix, data[:min(size, httpPolicyBodyWindowBytes)]) {
				t.Fatalf("size=%d chunked=%v prefix=%d", size, chunked, len(prefix))
			}
			if len(prefix) > 0 {
				prefix[0] = 'x'
			}
			expected := httpPolicyBodyWindowBytes
			if chunked {
				expected++
			}
			if read := size - source.Len(); read > expected {
				t.Fatalf("size=%d chunked=%v consumed=%d", size, chunked, read)
			}
			all, err := io.ReadAll(req.Body)
			if err != nil || !bytes.Equal(all, data) {
				t.Fatalf("size=%d chunked=%v bytes=%d err=%v", size, chunked, len(all), err)
			}
			req.Body.Close()
		}
	}
	reader := &observedUpload{Reader: strings.NewReader("short")}
	req := httptest.NewRequest(stdhttp.MethodPost, "https://example.test", reader)
	req.ContentLength = 30
	if _, err := prepareHTTPPolicyBodyWindow(req, httpPolicyBodyWindowBytes); err == nil || reader.closes != 1 {
		t.Fatalf("short declared body accepted, closes=%d err=%v", reader.closes, err)
	}
}

func TestHTTPPolicyHeadersRetainOrderAndAggregateLimits(t *testing.T) {
	headers := stdhttp.Header{
		"X-List":  {"one", "", "three"},
		"x-list":  {"four", "five"},
		"X-Empty": {},
		"X-Blank": {""},
	}
	fields := make(map[string][]byte)
	if err := projectHTTPPolicyHeaders(fields, headers); err != nil {
		t.Fatal(err)
	}
	if got := string(fields[policy.FieldRequestHeaderPrefix+"x-list"]); got != "one\n\nthree\nfour\nfive" {
		t.Fatalf("combined values = %q", got)
	}
	for _, key := range []string{"x-empty", "x-blank"} {
		if v := fields[policy.FieldRequestHeaderPrefix+key]; v == nil || len(v) != 0 {
			t.Fatalf("missing empty field %s", key)
		}
	}
	headers = stdhttp.Header{"X-Bound": {strings.Repeat("a", httpPolicyHeaderValueBytes-1)}, "x-bound": {""}}
	if err := projectHTTPPolicyHeaders(make(map[string][]byte), headers); err != nil {
		t.Fatal(err)
	}
	headers["x-bound"] = []string{"b"}
	if err := projectHTTPPolicyHeaders(make(map[string][]byte), headers); err == nil {
		t.Fatal("combined header exceeded limit")
	}
	headers = make(stdhttp.Header)
	for index := 0; index < 10; index++ {
		headers[fmt.Sprintf("X-%d", index)] = []string{strings.Repeat("b", httpPolicyHeaderValueBytes)}
	}
	if err := projectHTTPPolicyHeaders(make(map[string][]byte), headers); err == nil {
		t.Fatal("aggregate header limit was ignored")
	}
}

func TestPolicyUploadReadsOnlyEffectiveWindow(t *testing.T) {
	const cfg = `{"default_mode":"deny","body_inspect_max_bytes":16384}`
	for _, tc := range []struct {
		name, plugin, version, config, overlay string
		limit                                  int
	}{
		{"default", "waf", "0.5.0", `{"default_mode":"deny"}`, "", 8192},
		{"instance", "waf", "0.5.0", cfg, "", 16384},
		{"entry-inherits", "waf", "0.5.0", cfg, `{"profile":"strict"}`, 16384},
		{"entry-raises", "waf", "0.5.0", cfg, `{"body_inspect_max_bytes":32768}`, 32768},
		{"entry-lowers", "waf", "0.5.0", cfg, `{"body_inspect_max_bytes":4096}`, 4096},
		{"custom", "waf", "0.5.0", `{"default_mode":"deny","body_inspect_max_bytes":9151}`, "", 9151},
		{"patch-default", "waf", "0.5.1", `{"default_mode":"deny"}`, "", 8192},
		{"patch-instance", "waf", "0.5.1", cfg, "", 16384},
		{"patch-entry", "waf", "0.5.1", cfg, `{"body_inspect_max_bytes":4096}`, 4096},
		{"0.5.2-default", "waf", "0.5.2", `{"default_mode":"deny"}`, "", 8192},
		{"0.5.2-instance", "waf", "0.5.2", cfg, "", 16384},
		{"0.5.2-entry-lowers", "waf", "0.5.2", cfg, `{"body_inspect_max_bytes":4096}`, 4096},
		{"0.5.2-entry-raises", "waf", "0.5.2", cfg, `{"body_inspect_max_bytes":32768}`, 32768},
		{"0.5.3-default", "waf", "0.5.3", `{"default_mode":"deny"}`, "", 8192},
		{"0.5.3-instance", "waf", "0.5.3", cfg, "", 16384},
		{"0.5.3-entry-lowers", "waf", "0.5.3", cfg, `{"body_inspect_max_bytes":4096}`, 4096},
		{"0.5.3-entry-raises", "waf", "0.5.3", cfg, `{"body_inspect_max_bytes":32768}`, 32768},
		{"unknown-patch", "waf", "0.5.4", cfg, "", httpPolicyBodyWindowBytes},
		{"other-package", "other", "0.5.0", cfg, "", httpPolicyBodyWindowBytes},
		{"other-version", "waf", "0.6.0", cfg, "", httpPolicyBodyWindowBytes},
		{"invalid", "waf", "0.5.0", `{"body_inspect_max_bytes":2048}`, "", httpPolicyBodyWindowBytes},
		{"bad-overlay", "waf", "0.5.0", cfg, `{"body_inspect_max_bytes":65537}`, httpPolicyBodyWindowBytes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule := uploadPolicyRule()
			if tc.overlay != "" {
				rule.PolicyRef.OverlayFormat = sdk.PolicyOverlayFormatEnvelopeV1
				rule.PolicyRef.Overlay = []byte(`{"schema":"nre.policy-overlay/v1","stages":[{"kind":"waf","policy_id":"waf-default","payload":` + tc.overlay + `}]}`)
			}
			for _, chunked := range []bool{false, true} {
				for _, size := range []int{tc.limit - 1, tc.limit, tc.limit + 1, 100000} {
					data := bytes.Repeat([]byte("u"), size)
					source := bytes.NewReader(data)
					req := httptest.NewRequest(stdhttp.MethodPost, "https://example.test", source)
					if chunked {
						req.ContentLength = -1
					}
					calls := 0
					srv := uploadPolicyServerWithConfig(t, tc.plugin, tc.version, "", tc.config, func(ctx context.Context, m policy.ModuleRequest) (policy.ModuleResponse, error) {
						calls++
						prefix, err := m.Host.ReadBodyWindow(ctx, 0, httpPolicyBodyWindowBytes)
						if err != nil || !bytes.Equal(prefix, data[:min(size, tc.limit)]) {
							t.Fatalf("window %d, expected %d, err=%v", len(prefix), min(size, tc.limit), err)
						}
						return policy.ModuleResponse{Action: policy.ActionAllow}, nil
					})
					d, ok := srv.allowPolicyRequest(req, rule)
					want := tc.limit
					if chunked {
						want++
					}
					if !ok || calls != 1 || d.Degraded || size-source.Len() != min(size, want) {
						t.Fatalf("size=%d chunked=%v read=%d calls=%d decision=%+v", size, chunked, size-source.Len(), calls, d)
					}
					replay, err := io.ReadAll(req.Body)
					if err != nil || !bytes.Equal(replay, data) {
						t.Fatalf("replayed %d/%d err=%v", len(replay), size, err)
					}
					req.Body.Close()
				}
			}
		})
	}
}

type stalledUpload struct{}

func (stalledUpload) Read([]byte) (int, error) { return 0, nil }

type brokenUpload struct{}

func (brokenUpload) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestPolicyUploadRejectsIncompleteChunks(t *testing.T) {
	for _, source := range []io.Reader{stalledUpload{}, io.MultiReader(strings.NewReader(strings.Repeat("x", 4096)), brokenUpload{})} {
		body := &observedUpload{Reader: source}
		req := httptest.NewRequest(stdhttp.MethodPost, "https://example.test", body)
		if _, err := prepareHTTPPolicyBodyWindow(req, 8192); err == nil || body.closes != 1 {
			t.Fatalf("incomplete stream accepted or leaked, closes=%d err=%v", body.closes, err)
		}
	}
}
