//go:build !integration

package wasm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

// Set NRE_WAF_WASM to target/nre-ci/waf/plugin.wasm from sakullla-plugins.
// The package admission evidence is a fixture. Compilation, initialization,
// host functions, decisions and reports use the supplied production guest.
func TestIntegratedWAFArtifact(t *testing.T) {
	path := os.Getenv("NRE_WAF_WASM")
	if path == "" {
		t.Skip("set NRE_WAF_WASM to the combined WAF guest")
	}
	wasm, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(wasm)
	runtime, err := NewRuntime(t.Context(), RuntimeOptions{MaxMemoryPages: 512})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close(context.Background()) })
	web := fixturePolicyStage("waf-default", model.PolicyKindWAF, path, hex.EncodeToString(digest[:]))
	web.PluginID, web.PluginVersion, web.PolicyID, web.ResourceGroupID = "waf", "0.5.3", web.InstanceID, "group-a"
	web.ResourceBudget = model.PolicyResourceBudget{TimeoutMS: 20, MemoryBytes: 32 << 20, Concurrency: 64, InputBytes: 128 << 10, OutputBytes: 4096}
	web.DeclaredScopes = []string{"event.emit", "dataset.query", "dataset.resolve", "policy.control", "policy.entry-overlays", "l4.inspect", "http.inspect", "http.respond", "policy.read", "policy.atomic-state", "policy.monotonic-clock", "policy.trusted-source"}
	web.GrantedScopes = slices.Clone(web.DeclaredScopes)
	web.Config = []byte(`{"default_mode":"deny","custom_rules":[{"id":"fixture-path","logic":"all","action":"deny","conditions":[{"field":"path","operator":"equals","value":"/test-only"}]}]}`)
	ip := model.ClonePolicyStage(web)
	ip.Kind = model.PolicyKindIP
	ip.ExtensionPoints = []string{policy.ExtensionHTTP, policy.ExtensionL4}
	ip.Config = []byte(`{"schema":"sakullla.ip-policy/v1","default_action":"allow","datasets":[],"province_whitelist":[],"rules":[{"id":"fixture-net","action":"deny","selector":{"type":"cidr","value":"198.51.100.0/24"}}]}`)
	t.Run("uploads", func(t *testing.T) { checkWAFUploadWindow(t, runtime, web, ip) })
	for _, tc := range []struct {
		name                 string
		web, ip, enforce, l4 bool
		deny                 model.PolicyKind
		dispositions         []string
	}{
		{"off", false, false, false, false, "", nil},
		{"web", true, false, false, false, web.Kind, []string{"deny"}},
		{"ip-observe", false, true, false, false, "", []string{"observe"}},
		{"both-observe-ip", true, true, false, false, web.Kind, []string{"observe", "deny"}},
		{"both-enforce-ip", true, true, true, false, ip.Kind, []string{"deny"}},
		{"l4-ip", false, true, true, true, ip.Kind, []string{"deny"}},
		{"l4-off", false, false, false, true, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy.ResetDefaultPolicyEventOutbox()
			t.Cleanup(policy.ResetDefaultPolicyEventOutbox)
			var stages []model.PolicyStage
			if tc.ip {
				mode := sdk.PolicyModeObserve
				if tc.enforce {
					mode = sdk.PolicyModeEnforce
				}
				stage := model.ClonePolicyStage(ip)
				stage.PolicySettings = &sdk.PolicySettingsSnapshot{Version: sdk.PolicySettingsVersion{Revision: 1, InstanceVersion: 1}, Settings: sdk.PolicyModeSettings{Handling: sdk.PolicyModeHandlingRaw, DefaultMode: &mode}}
				stages = append(stages, stage)
			}
			if tc.web {
				stages = append(stages, web)
			}
			spec := policy.GenerationSpec{ID: "generation-" + tc.name}
			var ref *model.PolicyRef
			if len(stages) > 0 {
				ref = &model.PolicyRef{ID: "effective"}
				spec.RequiredPolicyIDs = []string{ref.ID}
				spec.Policies = []model.PluginPolicy{{ID: ref.ID, Revision: 1, Stages: stages}}
			}
			active, err := (GenerationFactory{Runtime: runtime}).PrepareGeneration(t.Context(), spec)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = active.Close(context.Background()) })
			if got := len(active.(*PolicyGeneration).stages); got != len(stages) {
				t.Fatalf("prepared %d stages, want %d", got, len(stages))
			}
			evaluator, err := policy.NewGenerationEvaluator(spec.ID, spec.Policies, active, nil)
			if err != nil {
				t.Fatal(err)
			}
			metadata, err := policy.NewDirectMetadata(&net.TCPAddr{IP: net.ParseIP("198.51.100.27"), Port: 443})
			if err != nil {
				t.Fatal(err)
			}
			body, err := policy.NewBodyWindow(nil, true, policy.BodyNotSkipped)
			if err != nil {
				t.Fatal(err)
			}
			extension := policy.ExtensionHTTP
			fields := map[string][]byte{policy.FieldRequestHost: []byte("example.test"), policy.FieldRequestMethod: []byte("GET"), policy.FieldRequestPath: []byte("/test-only")}
			if tc.l4 {
				extension = policy.ExtensionL4
				fields = nil
			}
			input, err := policy.NewInput(extension, "integrated-request", metadata, fields, body)
			if err != nil {
				t.Fatal(err)
			}
			result := evaluator.Evaluate(t.Context(), ref, input.WithEntryID("entry-1"))
			events := policy.SnapshotPolicyEvents(8)
			wantAction := policy.ActionAllow
			if tc.deny != "" {
				wantAction = policy.ActionDeny
			}
			if result.Degraded || result.Stage != tc.deny || result.Action != wantAction || result.Observed != (tc.ip && !tc.enforce) || len(events) != len(tc.dispositions) {
				t.Fatalf("unexpected decision %+v, events %+v", result, events)
			}
			for i, event := range events {
				if event.InstanceID != web.InstanceID || event.Disposition != tc.dispositions[i] || event.Action != "deny" {
					t.Errorf("unexpected event[%d] %+v", i, event)
				}
			}
		})
	}
}

// Exercise the production guest with an upload that takes longer than the
// guest timeout to arrive. IP observation must survive the delayed read,
// the actual Web check must still run, and the prefix must replay exactly.
func checkWAFUploadWindow(t *testing.T, runtime *Runtime, web, ip model.PolicyStage) {
	mode := sdk.PolicyModeObserve
	ip.PolicySettings = &sdk.PolicySettingsSnapshot{Version: sdk.PolicySettingsVersion{Revision: 1, InstanceVersion: 1}, Settings: sdk.PolicyModeSettings{Handling: sdk.PolicyModeHandlingRaw, DefaultMode: &mode}}
	web.Config = []byte(`{"default_mode":"deny","body_truncated_action":"deny","custom_rules":[{"id":"fixture-body","logic":"all","action":"deny","conditions":[{"field":"body","operator":"contains","value":"sample-marker"}]}]}`)
	spec := policy.GenerationSpec{ID: "upload-check", RequiredPolicyIDs: []string{"upload"}, Policies: []model.PluginPolicy{{ID: "upload", Revision: 1, Stages: []model.PolicyStage{ip, web}}}}
	active, err := (GenerationFactory{Runtime: runtime}).PrepareGeneration(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = active.Close(context.Background()) })
	evaluator, err := policy.NewGenerationEvaluator(spec.ID, spec.Policies, active, nil)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := policy.NewDirectMetadata(&net.TCPAddr{IP: net.ParseIP("198.51.100.27"), Port: 443})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                  string
		size, limit           int
		chunked, marker, deny bool
		overlay               string
	}{
		{"exact", 8192, 8192, false, false, false, ""},
		{"chunked-exact", 8192, 8192, true, false, false, ""},
		{"truncated", 8193, 8192, false, false, true, ""},
		{"chunked-truncated", 8193, 8192, true, false, true, ""},
		{"extended-clean", 12000, 16384, true, false, false, `{"body_inspect_max_bytes":16384}`},
		{"extended-match", 12000, 16384, false, true, true, `{"body_inspect_max_bytes":16384}`},
		{"narrowed", 4097, 4096, true, false, true, `{"body_inspect_max_bytes":4096}`},
		{"skip-truncated", 65537, 4096, true, false, false, `{"body_inspect_max_bytes":4096,"body_truncated_action":"allow_silent"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy.ResetDefaultPolicyEventOutbox()
			t.Cleanup(policy.ResetDefaultPolicyEventOutbox)
			ref := &model.PolicyRef{ID: "upload"}
			if tc.overlay != "" {
				ref.OverlayFormat = sdk.PolicyOverlayFormatEnvelopeV1
				ref.Overlay = []byte(`{"schema":"nre.policy-overlay/v1","stages":[{"kind":"waf","policy_id":"waf-default","payload":` + tc.overlay + `}]}`)
			}
			data := bytes.Repeat([]byte("a"), tc.size)
			if tc.marker {
				const marker = "sample-marker"
				copy(data[len(data)-len(marker):], marker)
			}
			length := int64(tc.size)
			if tc.chunked {
				length = -1
			}
			source := bytes.NewReader(data)
			var replay io.Reader
			var limits []int
			d := policy.EvaluateHTTP(t.Context(), evaluator, ref, "site-1", "test-upload", meta, func(limit int) (map[string][]byte, policy.BodyWindow, string) {
				limits = append(limits, limit)
				fields := map[string][]byte{policy.FieldRequestHost: []byte("example.test"), policy.FieldRequestMethod: []byte("POST"), policy.FieldRequestPath: []byte("/upload")}
				if limit == 0 {
					body, _ := policy.NewBodyWindow(nil, false, policy.BodyLengthUnknown)
					return fields, body, ""
				}
				if tc.name == "exact" {
					time.Sleep(3 * time.Duration(web.ResourceBudget.TimeoutMS) * time.Millisecond)
				}
				w, prefix, err := policy.ReadHTTPBodyWindow(source, length, limit)
				if err != nil {
					t.Fatal(err)
				}
				replay = io.MultiReader(prefix, source)
				return fields, w, ""
			})
			events := policy.SnapshotPolicyEvents(8)
			wantEvents := 1
			if tc.deny {
				wantEvents++
			}
			if !slices.Equal(limits, []int{0, tc.limit}) || d.Degraded || !d.Observed || (d.Action == policy.ActionDeny) != tc.deny || len(events) != wantEvents || events[0].Disposition != "observe" || tc.deny && (d.Stage != web.Kind || events[1].Disposition != "deny") {
				t.Fatalf("windows=%v decision=%+v events=%+v", limits, d, events)
			}
			got, err := io.ReadAll(replay)
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("replayed %d/%d err=%v", len(got), len(data), err)
			}
		})
	}
}
