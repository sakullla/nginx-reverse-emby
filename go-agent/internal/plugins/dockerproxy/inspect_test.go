package dockerproxy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

func TestInspectSafeScrubsEnvValuesAndPreservesStructuredFields(t *testing.T) {
	t.Parallel()

	longUTF8 := strings.Repeat("健康检测输出", 30) // 540 bytes (> 256 bytes)
	rawJSON := fmt.Sprintf(`[
		{
			"Id": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			"Created": "2026-12-17T08:00:00Z",
			"Name": "/media-web-1",
			"Image": "sha256:1111111111111111111111111111111111111111111111111111111111111111",
			"RestartCount": 3,
			"Platform": "linux",
			"State": {
				"Status": "running",
				"OOMKilled": true,
				"ExitCode": 137,
				"StartedAt": "2026-12-17T08:01:00Z",
				"FinishedAt": "0001-01-01T00:00:00Z",
				"Health": {
					"Status": "healthy",
					"Log": [
						{"Start": "2026-12-17T08:01:00Z", "End": "2026-12-17T08:01:01Z", "ExitCode": 1, "Output": "drop-1"},
						{"Start": "2026-12-17T08:02:00Z", "End": "2026-12-17T08:02:01Z", "ExitCode": 1, "Output": "drop-2"},
						{"Start": "2026-12-17T08:03:00Z", "End": "2026-12-17T08:03:01Z", "ExitCode": 0, "Output": "keep-3"},
						{"Start": "2026-12-17T08:04:00Z", "End": "2026-12-17T08:04:01Z", "ExitCode": 0, "Output": "keep-4"},
						{"Start": "2026-12-17T08:05:00Z", "End": "2026-12-17T08:05:01Z", "ExitCode": 0, "Output": "keep-5"},
						{"Start": "2026-12-17T08:06:00Z", "End": "2026-12-17T08:06:01Z", "ExitCode": 0, "Output": "keep-6"},
						{"Start": "2026-12-17T08:07:00Z", "End": "2026-12-17T08:07:01Z", "ExitCode": 0, "Output": %q}
					]
				}
			},
			"Config": {
				"Image": "nginx:1.27",
				"Env": [
					"DATABASE_PASSWORD=SUPER_SECRET_DB_PASS",
					"CONN_STR=postgres://admin:ANOTHER_SECRET@db:5432/app?ssl=true",
					"API_TOKEN=tok_live_secret_value_123",
					"EMPTY_VAR=",
					"BARE_KEY",
					"=ORPHAN_SECRET_VALUE",
					"API_TOKEN=duplicate_secret_value"
				],
				"Entrypoint": ["/docker-entrypoint.sh"],
				"Cmd": ["nginx", "-g", "daemon off;"],
				"WorkingDir": "/app",
				"User": "1000:1000",
				"Labels": {
					"com.docker.compose.project": "media",
					"com.docker.compose.service": "web"
				}
			},
			"HostConfig": {
				"NetworkMode": "media_default",
				"Memory": 536870912,
				"NanoCpus": 2000000000,
				"Privileged": true,
				"CapAdd": ["NET_ADMIN"],
				"RestartPolicy": {"Name": "on-failure", "MaximumRetryCount": 5},
				"PortBindings": {
					"80/tcp": [{"HostIp": "0.0.0.0", "HostPort": "8080"}]
				}
			},
			"Mounts": [
				{
					"Type": "volume",
					"Name": "media_data",
					"Source": "/var/lib/docker/volumes/media_data/_data",
					"Destination": "/data",
					"Mode": "rw",
					"RW": true
				},
				{
					"Type": "bind",
					"Source": "/srv/config.yaml",
					"Destination": "/etc/app/config.yaml",
					"Mode": "ro",
					"RW": false
				}
			],
			"NetworkSettings": {
				"Ports": {
					"80/tcp": [{"HostIp": "0.0.0.0", "HostPort": "8080"}],
					"443/tcp": null
				},
				"Networks": {
					"zeta_net": {
						"IPAddress": "172.19.0.5",
						"Gateway": "172.19.0.1",
						"Aliases": ["web-zeta"],
						"MacAddress": "02:42:ac:13:00:05"
					},
					"alpha_net": {
						"IPAddress": "172.18.0.2",
						"Gateway": "172.18.0.1",
						"Aliases": ["media-web-1", "web"],
						"MacAddress": "02:42:ac:12:00:02"
					}
				}
			}
		},
		{
			"Id": "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210",
			"Created": "2026-12-16T00:00:00Z",
			"Name": "/stopped-worker",
			"Image": "sha256:2222222222222222222222222222222222222222222222222222222222222222",
			"State": {
				"Status": "exited",
				"ExitCode": 0,
				"StartedAt": "2026-12-16T00:00:01Z",
				"FinishedAt": "2026-12-16T01:00:00Z"
			},
			"Config": {
				"Image": "alpine:3.21",
				"Env": ["WORKER_KEY=WORKER_SECRET_999"]
			},
			"HostConfig": {
				"NetworkMode": "bridge",
				"RestartPolicy": {"Name": "unless-stopped", "MaximumRetryCount": 0},
				"PortBindings": {
					"9000/udp": [{"HostIp": "127.0.0.1", "HostPort": "9000"}]
				}
			},
			"NetworkSettings": {
				"Ports": {}
			}
		}
	]`, longUTF8)

	runner := &recordingRunner{output: []byte(rawJSON)}
	h := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
	payload, err := json.Marshal(Request{Args: []string{"container", "inspect-safe", "0123456789ab", "stopped-worker"}})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
	req.Header.Set(credentialHeader, "secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("inspect-safe status=%d body=%s", rec.Code, rec.Body.String())
	}
	if runner.dir != "" {
		t.Fatalf("inspect-safe dir=%q want empty", runner.dir)
	}
	wantRunnerArgs := []string{"container", "inspect", "0123456789ab", "stopped-worker"}
	if !reflect.DeepEqual(runner.args, wantRunnerArgs) {
		t.Fatalf("runner args=%q want %q", runner.args, wantRunnerArgs)
	}

	// Physical security boundary: NO env secret value may appear anywhere in wire response.
	bodyText := rec.Body.String()
	for _, secret := range []string{
		"SUPER_SECRET_DB_PASS",
		"ANOTHER_SECRET",
		"tok_live_secret_value_123",
		"ORPHAN_SECRET_VALUE",
		"duplicate_secret_value",
		"WORKER_SECRET_999",
	} {
		if strings.Contains(bodyText, secret) {
			t.Fatalf("scrubbed inspect response leaked secret %q", secret)
		}
	}

	var resp Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ExitCode != 0 || resp.Error != "" {
		t.Fatalf("unexpected error response: %+v", resp)
	}

	var items []ScrubbedContainer
	if err := json.Unmarshal(resp.Output, &items); err != nil {
		t.Fatalf("unmarshal scrubbed containers: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("len(items)=%d want 2", len(items))
	}

	first := items[0]
	if first.Name != "media-web-1" || first.Image != "nginx:1.27" || !strings.HasPrefix(first.ImageID, "sha256:1111") {
		t.Fatalf("first identity/image = %+v", first)
	}
	if first.State != "running" || first.Status != "running" || first.Health != "healthy" || first.FinishedAt != "" {
		t.Fatalf("first state/health = %+v", first)
	}
	if first.RestartCount != 3 || !first.OOMKilled || first.ExitCode != 137 || first.Platform != "linux" {
		t.Fatalf("first runtime flags = %+v", first)
	}
	if first.RestartPolicy != "on-failure:5" || first.WorkingDir != "/app" || first.User != "1000:1000" {
		t.Fatalf("first config = %+v", first)
	}
	if first.MemoryLimit != 536870912 || first.NanoCPUs != 2000000000 || !first.Privileged || first.NetworkMode != "media_default" {
		t.Fatalf("first host config = %+v", first)
	}
	if !reflect.DeepEqual(first.CapAdd, []string{"NET_ADMIN"}) {
		t.Fatalf("CapAdd = %q", first.CapAdd)
	}
	wantEnvKeys := []string{"API_TOKEN", "BARE_KEY", "CONN_STR", "DATABASE_PASSWORD", "EMPTY_VAR"}
	if !reflect.DeepEqual(first.EnvKeys, wantEnvKeys) {
		t.Fatalf("EnvKeys = %q want %q", first.EnvKeys, wantEnvKeys)
	}
	if len(first.HealthLog) != maxHealthLogEntries {
		t.Fatalf("len(HealthLog)=%d want %d", len(first.HealthLog), maxHealthLogEntries)
	}
	if first.HealthLog[0].Output != "keep-3" {
		t.Fatalf("HealthLog did not keep the 5 most recent entries: %+v", first.HealthLog)
	}
	lastHealthOut := first.HealthLog[len(first.HealthLog)-1].Output
	if len(lastHealthOut) > maxHealthLogOutput || !utf8.ValidString(lastHealthOut) || lastHealthOut == "" {
		t.Fatalf("truncated HealthLog output invalid: len=%d valid=%v", len(lastHealthOut), utf8.ValidString(lastHealthOut))
	}
	if len(first.Ports) != 2 || first.Ports[0].ContainerPort != "443" || first.Ports[1].HostPort != "8080" {
		t.Fatalf("Ports = %+v", first.Ports)
	}
	if len(first.Mounts) != 2 || first.Mounts[0].Name != "media_data" || first.Mounts[1].RW {
		t.Fatalf("Mounts = %+v", first.Mounts)
	}
	if len(first.Networks) != 2 || first.Networks[0].Name != "alpha_net" || first.Networks[0].IPAddress != "172.18.0.2" || first.Networks[1].Name != "zeta_net" {
		t.Fatalf("Networks = %+v", first.Networks)
	}
	if first.Labels["com.docker.compose.project"] != "media" {
		t.Fatalf("Labels = %+v", first.Labels)
	}

	// Stopped container falls back to HostConfig.PortBindings when NetworkSettings.Ports is empty.
	second := items[1]
	if second.Name != "stopped-worker" || second.RestartPolicy != "unless-stopped" || second.FinishedAt != "2026-12-16T01:00:00Z" {
		t.Fatalf("second = %+v", second)
	}
	if !reflect.DeepEqual(second.EnvKeys, []string{"WORKER_KEY"}) {
		t.Fatalf("second EnvKeys = %q", second.EnvKeys)
	}
	if len(second.Ports) != 1 || second.Ports[0].ContainerPort != "9000" || second.Ports[0].Protocol != "udp" || second.Ports[0].HostIP != "127.0.0.1" || second.Ports[0].HostPort != "9000" {
		t.Fatalf("second Ports = %+v", second.Ports)
	}
}

func TestInspectSafeNeverLeaksRawOutputOnRunnerErrorOrMalformedJSON(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		output []byte
		err    error
	}{
		{
			name:   "partial docker inspect failure with raw env secrets",
			output: []byte(`[{"Id":"abc","Config":{"Env":["DB_PASS=TOP_SECRET_LEAK"]}}]` + "\nError: No such container: missing\n"),
			err:    errors.New("exit status 1"),
		},
		{
			name:   "malformed json containing raw env secrets",
			output: []byte(`[{"Id":"abc","Config":{"Env":["DB_PASS=TOP_SECRET_LEAK"]}`),
			err:    nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runner := &recordingRunner{output: tc.output, err: tc.err}
			h := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
			payload, _ := json.Marshal(Request{Args: []string{"container", "inspect-safe", "0123456789ab", "missing"}})
			req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
			req.Header.Set(credentialHeader, "secret")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "TOP_SECRET_LEAK") {
				t.Fatalf("response leaked raw inspect output: %s", rec.Body.String())
			}
			var resp Response
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			if resp.ExitCode != 1 || len(resp.Output) != 0 || resp.Error == "" {
				t.Fatalf("expected error without output, got %+v", resp)
			}
		})
	}
}

func TestInspectSafeEnforcesMaxOutputBytes(t *testing.T) {
	t.Parallel()

	hugeLabel := strings.Repeat("x", maxOutputBytes)
	raw := fmt.Sprintf(`[{"Id":"abc","Name":"/huge","Config":{"Labels":{"big":%q}}}]`, hugeLabel)
	runner := &recordingRunner{output: []byte(raw)}
	h := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
	payload, _ := json.Marshal(Request{Args: []string{"container", "inspect-safe", "0123456789ab"}})
	req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
	req.Header.Set(credentialHeader, "secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	var resp Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ExitCode != 1 || len(resp.Output) != 0 || !strings.Contains(resp.Error, "exceeds the limit") {
		t.Fatalf("expected output limit error, got %+v", resp)
	}
}

func TestInspectSafeTargetLimitsAndAdversarialRejection(t *testing.T) {
	t.Parallel()

	// Exactly 64 targets is allowed.
	targets64 := make([]string, maxInspectTargets)
	for i := range targets64 {
		targets64[i] = fmt.Sprintf("container-%02d", i)
	}
	args64 := append([]string{"container", "inspect-safe"}, targets64...)
	runner := &recordingRunner{output: []byte(`[]`)}
	h := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
	payload64, _ := json.Marshal(Request{Args: args64})
	req64 := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload64))
	req64.Header.Set(credentialHeader, "secret")
	rec64 := httptest.NewRecorder()
	h.ServeHTTP(rec64, req64)
	if rec64.Code != http.StatusOK {
		t.Fatalf("64 targets status=%d body=%s", rec64.Code, rec64.Body.String())
	}
	var resp64 Response
	if err := json.Unmarshal(rec64.Body.Bytes(), &resp64); err != nil {
		t.Fatal(err)
	}
	if resp64.ExitCode != 0 || string(resp64.Output) != "[]" {
		t.Fatalf("64 targets resp=%+v", resp64)
	}

	// 65 targets, workspace mutations, flags, raw inspect, and path escapes must be rejected without invoking runner.
	args65 := append(append([]string(nil), args64...), "container-64")
	deniedRequests := []Request{
		{Args: args65},
		{Args: []string{"container", "inspect-safe"}},
		{Args: []string{"container", "inspect-safe", "--format", "{{json .}}", "0123456789ab"}},
		{Args: []string{"container", "inspect-safe", "../escape"}},
		{Args: []string{"container", "inspect-safe", ".hidden"}},
		{Args: []string{"container", "inspect-safe", "/media-web-1"}},
		{Args: []string{"container", "inspect-safe", "0123456789ab"}, AppID: "media"},
		{Args: []string{"container", "inspect-safe", "0123456789ab"}, Compose: "services: {}"},
		{Args: []string{"container", "inspect-safe", "0123456789ab"}, Env: "A=B"},
		{Args: []string{"container", "inspect", "0123456789ab"}},
		{Args: []string{"inspect", "0123456789ab"}},
	}
	for _, bad := range deniedRequests {
		badRunner := &recordingRunner{}
		badHandler := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: badRunner}
		data, _ := json.Marshal(bad)
		req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(data))
		req.Header.Set(credentialHeader, "secret")
		rec := httptest.NewRecorder()
		badHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("denied request %+v status=%d body=%s", bad, rec.Code, rec.Body.String())
		}
		if badRunner.args != nil {
			t.Fatalf("denied request %+v invoked runner with %q", bad, badRunner.args)
		}
	}
}

func TestInspectSafeStateErrorAndHealthFailingStreak(t *testing.T) {
	t.Parallel()

	longErr := "启动失败\n\t原因: " + strings.Repeat("端口占用错误", 30) + "\x00\x07\x1b[31m\x7f"
	longErrJSON, err := json.Marshal(longErr)
	if err != nil {
		t.Fatal(err)
	}
	rawJSON := fmt.Sprintf(`[
		{
			"Id": "111111111111",
			"Name": "/api-1",
			"State": {
				"Status": "created",
				"ExitCode": 128,
				"Error": "driver failed:\r\n\tBind for 0.0.0.0:8080 failed: port is already allocated\u0000\u0007\u001b",
				"Health": {
					"Status": "unhealthy",
					"FailingStreak": 5,
					"Log": [{"Start": "2026-12-20T00:00:00Z", "End": "2026-12-20T00:00:01Z", "ExitCode": 1, "Output": "connection refused"}]
				}
			},
			"Config": {
				"Image": "example/api:1.0",
				"Env": ["API_SECRET=NEVER_LEAK_ME"]
			}
		},
		{
			"Id": "222222222222",
			"Name": "/utf8-long-err",
			"State": {
				"Status": "exited",
				"ExitCode": 1,
				"Error": %s,
				"Health": {
					"Status": "healthy",
					"FailingStreak": 0
				}
			},
			"Config": {"Image": "alpine:3.21"}
		},
		{
			"Id": "333333333333",
			"Name": "/control-only-err",
			"State": {
				"Status": "running",
				"Error": "\u0000\r\n\t\u0007\u001b",
				"Health": {
					"Status": "healthy",
					"FailingStreak": -2
				}
			},
			"Config": {"Image": "alpine:3.21"}
		}
	]`, longErrJSON)

	runner := &recordingRunner{output: []byte(rawJSON)}
	h := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
	payload, _ := json.Marshal(Request{Args: []string{"container", "inspect-safe", "111111111111", "222222222222", "333333333333"}})
	req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
	req.Header.Set(credentialHeader, "secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "NEVER_LEAK_ME") {
		t.Fatalf("response leaked env secret: %s", rec.Body.String())
	}
	var resp Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	var items []ScrubbedContainer
	if err := json.Unmarshal(resp.Output, &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("len(items)=%d want 3", len(items))
	}

	if want := "driver failed: Bind for 0.0.0.0:8080 failed: port is already allocated"; items[0].StateError != want {
		t.Fatalf("items[0].StateError = %q want %q", items[0].StateError, want)
	}
	if items[0].HealthFailingStreak != 5 {
		t.Fatalf("items[0].HealthFailingStreak = %d want 5", items[0].HealthFailingStreak)
	}
	if !reflect.DeepEqual(items[0].EnvKeys, []string{"API_SECRET"}) {
		t.Fatalf("items[0].EnvKeys = %q want [API_SECRET]", items[0].EnvKeys)
	}

	if len(items[1].StateError) == 0 || len(items[1].StateError) > maxStateErrorBytes || !utf8.ValidString(items[1].StateError) {
		t.Fatalf("items[1].StateError invalid: len=%d valid=%v val=%q", len(items[1].StateError), utf8.ValidString(items[1].StateError), items[1].StateError)
	}
	for _, r := range items[1].StateError {
		if unicode.IsControl(r) {
			t.Fatalf("items[1].StateError contains control rune %U: %q", r, items[1].StateError)
		}
	}
	if items[1].HealthFailingStreak != 0 {
		t.Fatalf("items[1].HealthFailingStreak = %d want 0", items[1].HealthFailingStreak)
	}

	if items[2].StateError != "" || items[2].HealthFailingStreak != 0 {
		t.Fatalf("items[2] should omit control-only error and negative streak: %+v", items[2])
	}
}

func TestVolumeInspectSafeRedactsCIFSPercentAndLongSensitiveKeys(t *testing.T) {
	t.Parallel()

	longLabelKey := strings.Repeat("a", maxInspectKeyBytes+12) + "_password"
	longOptionKey := strings.Repeat("b", maxInspectKeyBytes+12) + "_token"
	longCtrlKey := strings.Repeat("c", maxInspectKeyBytes+12) + "_pass\x00word"
	collideSensitiveKey := strings.Repeat("d", maxInspectKeyBytes+4) + "_secret"
	collideBenignKey := strings.Repeat("d", maxInspectKeyBytes+4) + "_zzz"

	rawObj := []map[string]any{
		{
			"Name":       "nas_media",
			"Driver":     "local",
			"Scope":      "local",
			"Mountpoint": "/var/lib/docker/volumes/nas_media/_data",
			"Labels": map[string]string{
				longLabelKey:        "LONG_LABEL_SECRET_1",
				longCtrlKey:         "LONG_CTRL_SECRET_2",
				collideSensitiveKey: "COLLIDE_SECRET_3",
				collideBenignKey:    "BENIGN_COLLIDE_VALUE",
				"safe_label":        "ok",
			},
			"Options": map[string]string{
				"type":        "cifs",
				longOptionKey: "LONG_OPT_SECRET_4",
				"o":           "addr=10.0.0.8,user=alice%CIFS_PERCENT_PASS_5,username=CORP/bob%CIFS_PERCENT_PASS_6,user=carol:CIFS_COLON_PASS_7,username=dave,vers=3.0",
			},
		},
	}
	rawJSON, err := json.Marshal(rawObj)
	if err != nil {
		t.Fatal(err)
	}

	runner := &recordingRunner{output: rawJSON}
	h := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
	payload, _ := json.Marshal(Request{Args: []string{"volume", "inspect-safe", "nas_media"}})
	req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
	req.Header.Set(credentialHeader, "secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	bodyText := rec.Body.String()
	for _, secret := range []string{
		"LONG_LABEL_SECRET_1",
		"LONG_CTRL_SECRET_2",
		"COLLIDE_SECRET_3",
		"LONG_OPT_SECRET_4",
		"CIFS_PERCENT_PASS_5",
		"CIFS_PERCENT_PASS_6",
		"CIFS_COLON_PASS_7",
	} {
		if strings.Contains(bodyText, secret) {
			t.Fatalf("volume inspect-safe leaked secret %q: %s", secret, bodyText)
		}
	}

	var resp Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	var vols []ScrubbedVolume
	if err := json.Unmarshal(resp.Output, &vols); err != nil {
		t.Fatal(err)
	}
	if len(vols) != 1 {
		t.Fatalf("len(vols)=%d want 1", len(vols))
	}
	v := vols[0]
	if v.Labels[strings.Repeat("a", maxInspectKeyBytes)] != inspectRedactedValue {
		t.Fatalf("long label key not redacted: %+v", v.Labels)
	}
	if v.Labels[strings.Repeat("c", maxInspectKeyBytes)] != inspectRedactedValue {
		t.Fatalf("long control label key not redacted: %+v", v.Labels)
	}
	if v.Labels[strings.Repeat("d", maxInspectKeyBytes)] != inspectRedactedValue {
		t.Fatalf("colliding sensitive label key lost redaction: %+v", v.Labels)
	}
	if v.Labels["safe_label"] != "ok" {
		t.Fatalf("safe_label altered: %+v", v.Labels)
	}
	if v.Options[strings.Repeat("b", maxInspectKeyBytes)] != inspectRedactedValue {
		t.Fatalf("long option key not redacted: %+v", v.Options)
	}
	wantO := "addr=10.0.0.8,user=[REDACTED],username=[REDACTED],user=[REDACTED],username=dave,vers=3.0"
	if v.Options["o"] != wantO {
		t.Fatalf("options[o] = %q want %q", v.Options["o"], wantO)
	}
}

func TestVolumeInspectSafeScrubsSecretsAndEnforcesLimits(t *testing.T) {
	t.Parallel()

	rawJSON := `[
		{
			"CreatedAt": "2026-12-20T01:02:03Z",
			"Driver": "local",
			"Labels": {
				"com.docker.compose.project": "media",
				"org.opencontainers.image.authors": "Maintainer Team",
				"app.db.password": "LABEL_DB_SECRET_1",
				"api_token": "LABEL_TOKEN_2",
				"client_secret": "LABEL_CLIENT_SECRET_3",
				"auth_header": "Bearer LABEL_BEARER_4",
				"ssh_key": "LABEL_SSH_KEY_5",
				"note": "line1\n\tline2\u0000"
			},
			"Mountpoint": "/var/lib/docker/volumes/media_data/_data",
			"Name": "media_data",
			"Options": {
				"type": "cifs",
				"device": "cifs://admin:URL_PASS_SECRET_6@nas.local/media",
				"o": "addr=10.0.0.5,username=alice,password=CIFS_PASS_SECRET_7,credentials=/root/.smbcreds,secret_key=OPT_SEC_8,user=bob:INLINE_USER_PASS_9,=ORPHAN_OPT_SECRET_10,vers=3.0,rw",
				"token": "OPT_TOKEN_11",
				"backup_secret": "OPT_SECRET_12"
			},
			"Scope": "local",
			"Status": {
				"unwhitelisted": "UNWHITELISTED_STATUS_SECRET_13"
			}
		}
	]`

	runner := &recordingRunner{output: []byte(rawJSON)}
	h := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
	payload, _ := json.Marshal(Request{Args: []string{"volume", "inspect-safe", "media_data"}})
	req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
	req.Header.Set(credentialHeader, "secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if runner.dir != "" {
		t.Fatalf("volume inspect-safe dir=%q want empty", runner.dir)
	}
	if wantArgs := []string{"volume", "inspect", "media_data"}; !reflect.DeepEqual(runner.args, wantArgs) {
		t.Fatalf("runner args=%q want %q", runner.args, wantArgs)
	}

	bodyText := rec.Body.String()
	for _, secret := range []string{
		"LABEL_DB_SECRET_1",
		"LABEL_TOKEN_2",
		"LABEL_CLIENT_SECRET_3",
		"LABEL_BEARER_4",
		"LABEL_SSH_KEY_5",
		"URL_PASS_SECRET_6",
		"CIFS_PASS_SECRET_7",
		"/root/.smbcreds",
		"OPT_SEC_8",
		"INLINE_USER_PASS_9",
		"ORPHAN_OPT_SECRET_10",
		"OPT_TOKEN_11",
		"OPT_SECRET_12",
		"UNWHITELISTED_STATUS_SECRET_13",
	} {
		if strings.Contains(bodyText, secret) {
			t.Fatalf("volume inspect-safe response leaked secret %q: %s", secret, bodyText)
		}
	}

	var resp Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ExitCode != 0 || resp.Error != "" {
		t.Fatalf("unexpected error resp: %+v", resp)
	}
	var vols []ScrubbedVolume
	if err := json.Unmarshal(resp.Output, &vols); err != nil {
		t.Fatalf("unmarshal ScrubbedVolume: %v", err)
	}
	if len(vols) != 1 {
		t.Fatalf("len(vols)=%d want 1", len(vols))
	}
	v := vols[0]
	if v.Name != "media_data" || v.Driver != "local" || v.Scope != "local" || v.Mountpoint != "/var/lib/docker/volumes/media_data/_data" || v.CreatedAt != "2026-12-20T01:02:03Z" {
		t.Fatalf("volume metadata = %+v", v)
	}
	if v.Labels["com.docker.compose.project"] != "media" || v.Labels["org.opencontainers.image.authors"] != "Maintainer Team" || v.Labels["note"] != "line1 line2" {
		t.Fatalf("benign labels altered: %+v", v.Labels)
	}
	for _, sensitiveKey := range []string{"app.db.password", "api_token", "client_secret", "auth_header", "ssh_key"} {
		if v.Labels[sensitiveKey] != inspectRedactedValue {
			t.Fatalf("label %q = %q want %q", sensitiveKey, v.Labels[sensitiveKey], inspectRedactedValue)
		}
	}
	if v.Options["type"] != "cifs" || v.Options["device"] != "cifs://[REDACTED]@nas.local/media" {
		t.Fatalf("volume options = %+v", v.Options)
	}
	if v.Options["token"] != inspectRedactedValue || v.Options["backup_secret"] != inspectRedactedValue {
		t.Fatalf("sensitive options not redacted: %+v", v.Options)
	}
	wantO := "addr=10.0.0.5,username=alice,password=[REDACTED],credentials=[REDACTED],secret_key=[REDACTED],user=[REDACTED],[REDACTED],vers=3.0,rw"
	if v.Options["o"] != wantO {
		t.Fatalf("options[o] = %q want %q", v.Options["o"], wantO)
	}

	// Runner error and malformed JSON must never leak raw stdout.
	for _, tc := range []struct {
		name   string
		output []byte
		err    error
	}{
		{name: "runner error", output: []byte(`[{"Name":"v1","Options":{"password":"RAW_LEAK"}}]`), err: errors.New("exit status 1")},
		{name: "malformed json", output: []byte(`[{"Name":"v1","Options":{"password":"RAW_LEAK"}`), err: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			errRunner := &recordingRunner{output: tc.output, err: tc.err}
			eh := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: errRunner}
			p, _ := json.Marshal(Request{Args: []string{"volume", "inspect-safe", "v1"}})
			r := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(p))
			r.Header.Set(credentialHeader, "secret")
			w := httptest.NewRecorder()
			eh.ServeHTTP(w, r)
			if strings.Contains(w.Body.String(), "RAW_LEAK") {
				t.Fatalf("volume inspect-safe leaked raw output: %s", w.Body.String())
			}
			var er Response
			if err := json.Unmarshal(w.Body.Bytes(), &er); err != nil {
				t.Fatal(err)
			}
			if er.ExitCode != 1 || len(er.Output) != 0 || er.Error == "" {
				t.Fatalf("expected error without output, got %+v", er)
			}
		})
	}

	// 1 MiB output limit enforcement.
	var hugeVols strings.Builder
	hugeVols.WriteByte('[')
	val250 := strings.Repeat("a", 250)
	for i := 0; i < 64; i++ {
		if i > 0 {
			hugeVols.WriteByte(',')
		}
		fmt.Fprintf(&hugeVols, `{"Name":"vol-%02d","Labels":{`, i)
		for k := 0; k < 64; k++ {
			if k > 0 {
				hugeVols.WriteByte(',')
			}
			fmt.Fprintf(&hugeVols, `"k%02d":%q`, k, val250)
		}
		hugeVols.WriteString(`}}`)
	}
	hugeVols.WriteByte(']')
	hugeRunner := &recordingRunner{output: []byte(hugeVols.String())}
	hugeH := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: hugeRunner}
	hugePayload, _ := json.Marshal(Request{Args: []string{"volume", "inspect-safe", "vol-00"}})
	hugeReq := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(hugePayload))
	hugeReq.Header.Set(credentialHeader, "secret")
	hugeRec := httptest.NewRecorder()
	hugeH.ServeHTTP(hugeRec, hugeReq)
	var hugeResp Response
	if err := json.Unmarshal(hugeRec.Body.Bytes(), &hugeResp); err != nil {
		t.Fatal(err)
	}
	if hugeResp.ExitCode != 1 || len(hugeResp.Output) != 0 || !strings.Contains(hugeResp.Error, "exceeds the limit") {
		t.Fatalf("expected volume output limit error, got %+v", hugeResp)
	}

	// 64 targets allowed; 0/65/flags/escapes/workspace fields rejected without invoking runner.
	targets64 := make([]string, maxInspectTargets)
	for i := range targets64 {
		targets64[i] = fmt.Sprintf("vol-%02d", i)
	}
	args64 := append([]string{"volume", "inspect-safe"}, targets64...)
	okRunner := &recordingRunner{output: []byte(`[]`)}
	okH := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: okRunner}
	p64, _ := json.Marshal(Request{Args: args64})
	r64 := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(p64))
	r64.Header.Set(credentialHeader, "secret")
	w64 := httptest.NewRecorder()
	okH.ServeHTTP(w64, r64)
	if w64.Code != http.StatusOK {
		t.Fatalf("64 volume targets status=%d body=%s", w64.Code, w64.Body.String())
	}

	args65 := append(append([]string(nil), args64...), "vol-64")
	denied := []Request{
		{Args: args65},
		{Args: []string{"volume", "inspect-safe"}},
		{Args: []string{"volume", "inspect-safe", "--format", "{{json .}}", "media_data"}},
		{Args: []string{"volume", "inspect-safe", "../escape"}},
		{Args: []string{"volume", "inspect-safe", ".hidden"}},
		{Args: []string{"volume", "inspect-safe", "media_data"}, AppID: "media"},
		{Args: []string{"volume", "inspect-safe", "media_data"}, Compose: "services: {}"},
		{Args: []string{"volume", "inspect-safe", "media_data"}, Env: "A=B"},
		{Args: []string{"volume", "inspect", "media_data"}},
	}
	for _, bad := range denied {
		badRunner := &recordingRunner{}
		badH := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: badRunner}
		data, _ := json.Marshal(bad)
		r := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(data))
		r.Header.Set(credentialHeader, "secret")
		w := httptest.NewRecorder()
		badH.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("denied volume request %+v status=%d body=%s", bad, w.Code, w.Body.String())
		}
		if badRunner.args != nil {
			t.Fatalf("denied volume request %+v invoked runner with %q", bad, badRunner.args)
		}
	}
}

func TestNetworkInspectSafeProjectsWhitelistAndEnforcesLimits(t *testing.T) {
	t.Parallel()

	rawJSON := `[
		{
			"Name": "/media_default",
			"Id": "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789",
			"Created": "2026-12-20T02:00:00Z",
			"Scope": "local",
			"Driver": "bridge",
			"EnableIPv6": true,
			"Internal": true,
			"Attachable": true,
			"Ingress": false,
			"IPAM": {
				"Driver": "default",
				"Options": {"secret_ipam": "IPAM_SECRET_1"},
				"Config": [
					{"Subnet": "172.18.0.0/16", "Gateway": "172.18.0.1"},
					{"Subnet": "fd00:1::/64", "Gateway": "fd00:1::1"},
					{"Subnet": "", "Gateway": ""}
				]
			},
			"Containers": {
				"bbbbbbbbbbbb": {
					"Name": "/media-worker-1",
					"EndpointID": "ep2",
					"MacAddress": "02:42:ac:12:00:03",
					"IPv4Address": "172.18.0.3/16",
					"IPv6Address": "fd00:1::3/64"
				},
				"aaaaaaaaaaaa": {
					"Name": "/media-api-1",
					"EndpointID": "ep1",
					"MacAddress": "02:42:ac:12:00:02",
					"IPv4Address": "172.18.0.2/16",
					"IPv6Address": ""
				}
			},
			"Options": {
				"com.docker.network.bridge.name": "br-media",
				"secret_option": "NET_OPT_SECRET_2"
			},
			"Labels": {
				"secret_label": "NET_LABEL_SECRET_3"
			}
		}
	]`

	runner := &recordingRunner{output: []byte(rawJSON)}
	h := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: runner}
	payload, _ := json.Marshal(Request{Args: []string{"network", "inspect-safe", "media_default"}})
	req := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(payload))
	req.Header.Set(credentialHeader, "secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if runner.dir != "" {
		t.Fatalf("network inspect-safe dir=%q want empty", runner.dir)
	}
	if wantArgs := []string{"network", "inspect", "media_default"}; !reflect.DeepEqual(runner.args, wantArgs) {
		t.Fatalf("runner args=%q want %q", runner.args, wantArgs)
	}

	bodyText := rec.Body.String()
	for _, secret := range []string{"IPAM_SECRET_1", "NET_OPT_SECRET_2", "NET_LABEL_SECRET_3"} {
		if strings.Contains(bodyText, secret) {
			t.Fatalf("network inspect-safe leaked unwhitelisted data %q: %s", secret, bodyText)
		}
	}

	var resp Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ExitCode != 0 || resp.Error != "" {
		t.Fatalf("unexpected error resp: %+v", resp)
	}
	var nets []ScrubbedNetwork
	if err := json.Unmarshal(resp.Output, &nets); err != nil {
		t.Fatalf("unmarshal ScrubbedNetwork: %v", err)
	}
	if len(nets) != 1 {
		t.Fatalf("len(nets)=%d want 1", len(nets))
	}
	n := nets[0]
	if n.Name != "media_default" || n.Driver != "bridge" || n.Scope != "local" || n.Created != "2026-12-20T02:00:00Z" || !n.Internal || !n.Attachable || n.Ingress || !n.EnableIPv6 {
		t.Fatalf("network metadata = %+v", n)
	}
	if len(n.Subnets) != 2 || n.Subnets[0].Subnet != "172.18.0.0/16" || n.Subnets[0].Gateway != "172.18.0.1" || n.Subnets[1].Subnet != "fd00:1::/64" {
		t.Fatalf("network subnets = %+v", n.Subnets)
	}
	if len(n.Containers) != 2 || n.Containers[0].Name != "media-api-1" || n.Containers[0].ID != "aaaaaaaaaaaa" || n.Containers[0].IPv4Address != "172.18.0.2/16" || n.Containers[1].Name != "media-worker-1" || n.Containers[1].IPv6Address != "fd00:1::3/64" {
		t.Fatalf("network containers = %+v", n.Containers)
	}

	// Runner error and malformed JSON must never leak raw stdout.
	for _, tc := range []struct {
		name   string
		output []byte
		err    error
	}{
		{name: "runner error", output: []byte(`[{"Name":"n1","Options":{"token":"RAW_NET_LEAK"}}]`), err: errors.New("exit status 1")},
		{name: "malformed json", output: []byte(`[{"Name":"n1","Options":{"token":"RAW_NET_LEAK"}`), err: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			errRunner := &recordingRunner{output: tc.output, err: tc.err}
			eh := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: errRunner}
			p, _ := json.Marshal(Request{Args: []string{"network", "inspect-safe", "n1"}})
			r := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(p))
			r.Header.Set(credentialHeader, "secret")
			w := httptest.NewRecorder()
			eh.ServeHTTP(w, r)
			if strings.Contains(w.Body.String(), "RAW_NET_LEAK") {
				t.Fatalf("network inspect-safe leaked raw output: %s", w.Body.String())
			}
			var er Response
			if err := json.Unmarshal(w.Body.Bytes(), &er); err != nil {
				t.Fatal(err)
			}
			if er.ExitCode != 1 || len(er.Output) != 0 || er.Error == "" {
				t.Fatalf("expected error without output, got %+v", er)
			}
		})
	}

	// 1 MiB output limit enforcement.
	var hugeNet strings.Builder
	hugeNet.WriteString(`[{"Id":"net1","Name":"huge","Containers":{`)
	for i := 0; i < 8000; i++ {
		if i > 0 {
			hugeNet.WriteByte(',')
		}
		fmt.Fprintf(&hugeNet, `"%064x":{"Name":"container-%05d","IPv4Address":"172.18.0.2/16","MacAddress":"02:42:ac:12:00:02"}`, i, i)
	}
	hugeNet.WriteString(`}}]`)
	hugeRunner := &recordingRunner{output: []byte(hugeNet.String())}
	hugeH := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: hugeRunner}
	hugePayload, _ := json.Marshal(Request{Args: []string{"network", "inspect-safe", "huge"}})
	hugeReq := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(hugePayload))
	hugeReq.Header.Set(credentialHeader, "secret")
	hugeRec := httptest.NewRecorder()
	hugeH.ServeHTTP(hugeRec, hugeReq)
	var hugeResp Response
	if err := json.Unmarshal(hugeRec.Body.Bytes(), &hugeResp); err != nil {
		t.Fatal(err)
	}
	if hugeResp.ExitCode != 1 || len(hugeResp.Output) != 0 || !strings.Contains(hugeResp.Error, "exceeds the limit") {
		t.Fatalf("expected network output limit error, got %+v", hugeResp)
	}

	// 64 targets allowed; 0/65/flags/escapes/workspace fields rejected without invoking runner.
	targets64 := make([]string, maxInspectTargets)
	for i := range targets64 {
		targets64[i] = fmt.Sprintf("net-%02d", i)
	}
	args64 := append([]string{"network", "inspect-safe"}, targets64...)
	okRunner := &recordingRunner{output: []byte(`[]`)}
	okH := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: okRunner}
	p64, _ := json.Marshal(Request{Args: args64})
	r64 := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(p64))
	r64.Header.Set(credentialHeader, "secret")
	w64 := httptest.NewRecorder()
	okH.ServeHTTP(w64, r64)
	if w64.Code != http.StatusOK {
		t.Fatalf("64 network targets status=%d body=%s", w64.Code, w64.Body.String())
	}

	args65 := append(append([]string(nil), args64...), "net-64")
	denied := []Request{
		{Args: args65},
		{Args: []string{"network", "inspect-safe"}},
		{Args: []string{"network", "inspect-safe", "--format", "{{json .}}", "bridge"}},
		{Args: []string{"network", "inspect-safe", "../escape"}},
		{Args: []string{"network", "inspect-safe", ".hidden"}},
		{Args: []string{"network", "inspect-safe", "/bridge"}},
		{Args: []string{"network", "inspect-safe", "bridge"}, AppID: "media"},
		{Args: []string{"network", "inspect-safe", "bridge"}, Compose: "services: {}"},
		{Args: []string{"network", "inspect-safe", "bridge"}, Env: "A=B"},
		{Args: []string{"network", "inspect", "bridge"}},
	}
	for _, bad := range denied {
		badRunner := &recordingRunner{}
		badH := &handler{cookie: "secret", workspaceRoot: t.TempDir(), runner: badRunner}
		data, _ := json.Marshal(bad)
		r := httptest.NewRequest(http.MethodPost, proxyPath, bytes.NewReader(data))
		r.Header.Set(credentialHeader, "secret")
		w := httptest.NewRecorder()
		badH.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("denied network request %+v status=%d body=%s", bad, w.Code, w.Body.String())
		}
		if badRunner.args != nil {
			t.Fatalf("denied network request %+v invoked runner with %q", bad, badRunner.args)
		}
	}
}
