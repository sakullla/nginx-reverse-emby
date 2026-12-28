package http

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type artifactAuthAgentService struct{ AgentService }

func (artifactAuthAgentService) GetByToken(context.Context, string) (service.AgentSummary, error) {
	return service.AgentSummary{ID: "edge-a"}, nil
}

func TestAgentPluginArtifactCompression(t *testing.T) {
	payload := bytes.Repeat([]byte("plugin code and data "), 8192)
	artifact := service.AgentPluginArtifact{
		Payload: payload, SHA256: fmt.Sprintf("%x", sha256.Sum256(payload)), SizeBytes: int64(len(payload)),
	}
	for _, tc := range []struct {
		name, accept, byteRange string
		status                  int
		compressed              bool
	}{
		{"full", "gzip", "", 200, true},
		{"transparent", "gzip", "", 200, false},
		{"identity", "gzip;q=0", "", 200, false},
		{"resume", "gzip", "bytes=4096-", 206, false},
		{"invalid range", "gzip", "bytes=9999999-", 416, false},
		{"corrupt", "gzip", "", 500, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := artifact
			if tc.name == "corrupt" {
				a.SHA256 = strings.Repeat("0", 64)
			}
			d := Dependencies{AgentService: artifactAuthAgentService{}, PluginArtifactService: staticAgentPluginArtifactService{artifact: a}}
			req := httptest.NewRequest("GET", "/api/agent-plugin-artifacts/id?revision=7&snapshot_digest="+strings.Repeat("a", 64), nil)
			req.SetPathValue("artifactID", "id")
			req.Header.Set("X-Agent-Token", "agent-token")
			req.Header.Set("Accept-Encoding", tc.accept)
			if tc.name != "transparent" {
				req.Header.Set("X-NRE-Artifact-Transfer", "buffered")
			}
			if tc.byteRange != "" {
				req.Header.Set("Range", tc.byteRange)
			}
			w := httptest.NewRecorder()
			d.handleAgentPluginArtifact(w, req)
			if w.Code != tc.status || (w.Header().Get("Content-Encoding") == "gzip") != tc.compressed {
				t.Fatalf("unexpected response %d %v", w.Code, w.Header())
			}
			if tc.status >= 400 {
				return
			}
			got, want := w.Body.Bytes(), payload
			if tc.status == 206 {
				want = payload[4096:]
			}
			if tc.compressed {
				if len(got) >= len(want) || w.Header().Get("Vary") != "Accept-Encoding" {
					t.Fatalf("compression not effective: %d bytes, %v", len(got), w.Header())
				}
				r, err := gzip.NewReader(bytes.NewReader(got))
				if err != nil {
					t.Fatal(err)
				}
				defer r.Close()
				got, err = io.ReadAll(r)
				if err != nil {
					t.Fatal(err)
				}
			}
			if !bytes.Equal(got, want) {
				t.Fatal("plugin artifact bytes changed")
			}
		})
	}
}

type staticAgentPluginArtifactService struct{ artifact service.AgentPluginArtifact }

func (fake staticAgentPluginArtifactService) ResolveAgentPluginArtifact(_ context.Context, _ string, _ int64, _, _ string, prefix storage.ArtifactPrefix) (service.AgentPluginArtifact, error) {
	a := fake.artifact
	start := min(prefix.Size, int64(len(a.Payload)))
	_, _ = prefix.Hash.Write(a.Payload[:start])
	a.Payload = a.Payload[start:]
	return a, nil
}

func TestAgentPluginArtifactSupportsResumeRange(t *testing.T) {
	payload := []byte("revision-bound-plugin-artifact")
	digest := fmt.Sprintf("%x", sha256.Sum256(payload))
	request := httptest.NewRequest(http.MethodGet, "/api/agent-plugin-artifacts/artifact-1?revision=7&snapshot_digest="+strings.Repeat("c", 64), nil)
	request.SetPathValue("artifactID", "artifact-1")
	request.Header.Set("X-Agent-Token", "agent-token")
	request.Header.Set("Range", "bytes=9-")
	response := httptest.NewRecorder()

	Dependencies{
		AgentService: artifactAuthAgentService{},
		PluginArtifactService: staticAgentPluginArtifactService{artifact: service.AgentPluginArtifact{
			Payload: payload, SHA256: digest, SizeBytes: int64(len(payload)),
		}},
	}.handleAgentPluginArtifact(response, request)

	if response.Code != http.StatusPartialContent {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	if got, want := response.Body.String(), string(payload[9:]); got != want {
		t.Fatalf("range body = %q, want %q", got, want)
	}
	if got, want := response.Header().Get("Content-Range"), "bytes 9-29/30"; got != want {
		t.Fatalf("Content-Range = %q, want %q", got, want)
	}
}

func TestAgentPluginArtifactRangeConditions(t *testing.T) {
	payload := []byte("verified-artifact")
	digest := fmt.Sprintf("%x", sha256.Sum256(payload))
	for _, tc := range []struct {
		name, byteRange, ifRange string
		skip                     int64
		status                   int
		body                     string
	}{
		{"resume", "bytes=9-", "", 9, 206, "artifact"},
		{"one byte", "bytes=16-", "", 16, 206, "t"},
		{"whole file", "bytes=0-", "", 0, 206, string(payload)},
		{"past end", "bytes=17-", "", 17, 416, ""},
		{"too large", "bytes=9223372036854775808-", "", 0, 416, ""},
		{"bounded", "bytes=1-3", "", 0, 206, "eri"},
		{"suffix", "bytes=-3", "", 0, 206, "act"},
		{"multiple", "bytes=0-1,9-", "", 0, 206, ""},
		{"if range mismatch", "bytes=9-", `"stale"`, 0, 200, string(payload)},
		{"invalid", "bytes=nonsense-", "", 0, 416, ""},
		{"changed prefix", "bytes=9-", "", 9, 500, ""},
		{"changed suffix", "bytes=9-", "", 9, 500, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := service.AgentPluginArtifact{Payload: bytes.Clone(payload), SHA256: digest, SizeBytes: int64(len(payload))}
			switch tc.name {
			case "changed prefix":
				a.Payload[0] ^= 1
			case "changed suffix":
				a.Payload[len(payload)-1] ^= 1
			}
			d := Dependencies{AgentService: artifactAuthAgentService{}, PluginArtifactService: staticAgentPluginArtifactService{artifact: a}}
			r := httptest.NewRequest(http.MethodGet, "/api/agent-plugin-artifacts/id?revision=7&snapshot_digest="+strings.Repeat("a", 64), nil)
			r.SetPathValue("artifactID", "id")
			r.Header.Set("X-Agent-Token", "agent-token")
			r.Header.Set("Range", tc.byteRange)
			if tc.ifRange != "" {
				r.Header.Set("If-Range", tc.ifRange)
			}
			if got := artifactResumeOffset(r.Header); got != tc.skip {
				t.Fatalf("skip = %d, want %d", got, tc.skip)
			}
			response := httptest.NewRecorder()
			d.handleAgentPluginArtifact(response, r)
			body := response.Body.String()
			if response.Code != tc.status || (tc.body != "" && body != tc.body) {
				t.Fatalf("status %d, body %q", response.Code, body)
			}
			if tc.name == "multiple" && (!strings.Contains(body, "bytes 0-1/17") || !strings.Contains(body, "bytes 9-16/17")) {
				t.Fatalf("missing multipart ranges: %q", body)
			}
			if tc.status == 500 && (response.Header().Get("Content-Range") != "" || strings.Contains(body, "verified-")) {
				t.Fatal("corrupt attempt returned artifact bytes")
			}
		})
	}
}

func TestAgentPluginArtifactResumesDecodedPrefix(t *testing.T) {
	if testing.Short() {
		t.Skip("uses an HTTP/2 test listener")
	}
	payload := bytes.Repeat([]byte("artifact-content"), 1<<16)
	d := Dependencies{
		AgentService: artifactAuthAgentService{},
		PluginArtifactService: staticAgentPluginArtifactService{artifact: service.AgentPluginArtifact{
			Payload: payload, SHA256: fmt.Sprintf("%x", sha256.Sum256(payload)), SizeBytes: int64(len(payload)),
		}},
	}
	server := httptest.NewUnstartedServer(withResponseCompression(http.HandlerFunc(d.handleAgentPluginArtifact)))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	endpoint := server.URL + "/api/agent-plugin-artifacts/id?revision=7&snapshot_digest=" + strings.Repeat("c", 64)
	fetch := func(offset int) *http.Response {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, endpoint, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Agent-Token", "agent-token")
		req.Header.Set("X-NRE-Artifact-Transfer", "buffered")
		if offset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	first := fetch(0)
	var got bytes.Buffer
	_, err := io.CopyN(&got, first.Body, 123457)
	first.Body.Close()
	if err != nil || !first.Uncompressed {
		t.Fatalf("reading compressed prefix: %v, decoded=%t", err, first.Uncompressed)
	}
	resumed := fetch(got.Len())
	defer resumed.Body.Close()
	if resumed.StatusCode != http.StatusPartialContent || resumed.Uncompressed {
		t.Fatalf("unexpected resume: %s, decoded=%t", resumed.Status, resumed.Uncompressed)
	}
	if _, err := io.Copy(&got, resumed.Body); err != nil || !bytes.Equal(got.Bytes(), payload) {
		t.Fatalf("artifact failed to resume at decoded offset: %v", err)
	}
}
