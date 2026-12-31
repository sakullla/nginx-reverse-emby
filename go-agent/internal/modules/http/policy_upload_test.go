package http

import (
	"bytes"
	"context"
	"io"
	stdhttp "net/http"
	"net/http/httptest"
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
