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
