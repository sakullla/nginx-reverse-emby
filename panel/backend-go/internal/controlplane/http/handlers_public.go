package http

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const maxAgentHeartbeatBodyBytes int64 = 8 << 20

// Only the Agent's unconditional, open-ended resume can discard a prefix.
// ServeContent may need the complete file for other requests (e.g. If-Range).
func artifactResumeOffset(header http.Header) int64 {
	if header.Get("If-Range") != "" || len(header.Values("Range")) != 1 {
		return 0
	}
	start, ok := strings.CutPrefix(header.Get("Range"), "bytes=")
	if !ok || !strings.HasSuffix(start, "-") {
		return 0
	}
	offset, err := strconv.ParseUint(strings.TrimSuffix(start, "-"), 10, 63)
	if err != nil {
		return 0
	}
	return int64(offset)
}

// artifactSuffix keeps ServeContent's offsets relative to the complete file.
type artifactSuffix struct {
	start int64
	data  *bytes.Reader
}

func (s artifactSuffix) ReadAt(p []byte, offset int64) (int, error) {
	if offset < s.start {
		return 0, io.ErrUnexpectedEOF
	}
	return s.data.ReadAt(p, offset-s.start)
}

func (d Dependencies) handleAgentPluginArtifact(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	agent, ok := d.authenticateRevisionAgent(w, r)
	if !ok {
		return
	}
	if d.PluginArtifactService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("plugin artifact service unavailable"))
		return
	}
	revision, parseErr := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("revision")), 10, 64)
	snapshotDigest := strings.TrimSpace(r.URL.Query().Get("snapshot_digest"))
	if parseErr != nil || revision <= 0 || len(snapshotDigest) != sha256.Size*2 {
		writeJSON(w, http.StatusBadRequest, errorPayload("revision-bound artifact identity is required"))
		return
	}
	prefix := storage.ArtifactPrefix{Size: artifactResumeOffset(r.Header), Hash: sha256.New()}
	artifact, err := d.PluginArtifactService.ResolveAgentPluginArtifact(r.Context(), agent.ID, revision, snapshotDigest, r.PathValue("artifactID"), prefix)
	if err != nil {
		if errors.Is(err, service.ErrPluginArtifactUnavailable) {
			writeJSON(w, http.StatusNotFound, errorPayload("plugin artifact not found"))
			return
		}
		writeJSON(w, http.StatusInternalServerError, errorPayload("plugin artifact integrity check failed"))
		return
	}
	// The service hashed the discarded prefix. Finish the independent
	// whole-file check with exactly the bytes we will serve.
	verified := artifact.Payload
	start := min(prefix.Size, artifact.SizeBytes)
	_, _ = prefix.Hash.Write(verified)
	if artifact.SizeBytes <= 0 || int64(len(verified)) != artifact.SizeBytes-start || !strings.EqualFold(hex.EncodeToString(prefix.Hash.Sum(nil)), artifact.SHA256) {
		writeJSON(w, http.StatusInternalServerError, errorPayload("plugin artifact integrity check failed"))
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/wasm")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	addVaryAcceptEncoding(w.Header())
	// Only opt-in Agents buffer before decompression. A generic gzip reader
	// can turn small HTTP/2 window updates into one tunnel POST per 4 KiB.
	// Resumed offsets always refer to the original verified file.
	if r.Header.Get("X-NRE-Artifact-Transfer") == "buffered" && r.Header.Get("Range") == "" &&
		len(verified) >= gzipMinBytes && acceptsStaticGzip(r.Header.Values("Accept-Encoding")) {
		w.Header().Set("Content-Encoding", "gzip")
		writer := gzip.NewWriter(w)
		if _, err := writer.Write(verified); err == nil {
			_ = writer.Close()
		}
		return
	}
	// ServeContent gives slow agents byte-range resume while preserving the
	// revision-bound integrity check above. This prevents a transient transfer
	// failure from forcing a multi-MiB plugin artifact back to byte zero.
	reader := bytes.NewReader(verified)
	if start > 0 {
		http.ServeContent(w, r, artifact.SHA256, time.Time{}, io.NewSectionReader(artifactSuffix{start: start, data: reader}, 0, artifact.SizeBytes))
		return
	}
	http.ServeContent(w, r, artifact.SHA256, time.Time{}, reader)
}

func (d Dependencies) handleAgentPluginSecretRedemption(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	agent, ok := d.authenticateRevisionAgent(w, r)
	if !ok {
		return
	}
	if d.PluginSecretService == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorPayload("plugin secret redemption unavailable"))
		return
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	var request service.PluginSecretRedemptionRequest
	if err := decoder.Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid plugin secret redemption request"))
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid plugin secret redemption request"))
		return
	}
	response, err := d.PluginSecretService.RedeemAgentPluginSecrets(r.Context(), agent.ID, request)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidArgument):
			writeJSON(w, http.StatusBadRequest, errorPayload("invalid plugin secret redemption request"))
		case errors.Is(err, storage.ErrPluginGenerationStale), errors.Is(err, storage.ErrPluginGenerationConflict):
			writeJSON(w, http.StatusConflict, errorPayload("plugin secret generation is no longer authoritative"))
		default:
			writeJSON(w, http.StatusInternalServerError, errorPayload("plugin secret redemption failed"))
		}
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, response)
}

func (d Dependencies) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAgentHeartbeatBodyBytes)
	decoder := json.NewDecoder(r.Body)
	var body map[string]json.RawMessage
	if err := decoder.Decode(&body); err != nil {
		writeHeartbeatDecodeError(w, err)
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeHeartbeatDecodeError(w, err)
		return
	}
	var payload service.HeartbeatRequest
	if err := decodeRawMessageMap(body, &payload); err != nil {
		writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
		return
	}
	_, payload.HasAgentURL = body["agent_url"]
	_, payload.HasTags = body["tags"]
	_, payload.HasCapabilities = body["capabilities"]
	payload.LastSeenIP = remoteIPFromRequest(r, d.Config.TrustForwardedHeaders)

	reply, err := d.AgentService.Heartbeat(r.Context(), payload, r.Header.Get("X-Agent-Token"))
	if err != nil {
		logHeartbeatFailure(payload.AgentID, err)
		status, body := mapServiceError(err)
		writeJSON(w, status, body)
		return
	}

	baseURL := d.requestBaseURL(r)
	tunneled := isAgentControlTunnel(r.Context())
	if tunneled {
		// Use the configured public base if supplied. Otherwise let the
		// Agent resolve the package path using its original panel origin.
		baseURL = strings.TrimRight(strings.TrimSpace(d.Config.PublicURL), "/")
	}
	sync := heartbeatSyncPayload(reply, baseURL)
	if migration := d.AgentControlMigration; migration != nil && migration.Enabled() {
		var report service.AgentControlMigrationReport
		if raw := body["control_migration"]; len(raw) != 0 && json.Unmarshal(raw, &report) != nil {
			report = service.AgentControlMigrationReport{}
		}
		migration.ObserveHeartbeat(reply.AuthenticatedAgentID, payload.CurrentRevision, report, tunneled)
		if tunneled {
			if targets := migration.ProbeTargets(reply.AuthenticatedAgentID); len(targets) != 0 {
				sync["control_migration_relay_listeners"] = targets
			} else {
				sync["control_migration_relay_listeners"] = []storage.RelayListener{}
			}
		}
		var snapshot *storage.PKISecuritySnapshot
		if reply.PKISecurity != nil {
			legacy, modern := reply.PKISecurity.AgentProjections()
			snapshot = modern
			if snapshot == nil {
				snapshot = legacy
			}
		}
		notice, err := migration.Notice(r.Context(), reply.AuthenticatedAgentID, snapshot, report, tunneled, false)
		if err != nil {
			log.Printf("[agent-control] migration notice for %q: %v", reply.AuthenticatedAgentID, err)
		}
		if notice != nil && err == nil {
			sync["control_migration"] = notice
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sync": sync})

}

func writeHeartbeatDecodeError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeJSON(w, http.StatusRequestEntityTooLarge, errorPayload("heartbeat request body too large"))
		return
	}
	writeJSON(w, http.StatusBadRequest, errorPayload("invalid JSON body"))
}

func remoteIPFromRequest(r *http.Request, trustForwardedHeaders bool) string {
	if trustForwardedHeaders {
		forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0])
		if forwarded != "" {
			return forwarded
		}
	}
	remoteAddr := strings.TrimSpace(r.RemoteAddr)
	if remoteAddr == "" {
		return ""
	}
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		return strings.TrimSpace(host)
	}
	return remoteAddr
}

func heartbeatSyncPayload(reply service.HeartbeatReply, baseURL string) map[string]any {
	payload := map[string]any{
		"has_update":       reply.HasUpdate,
		"desired_version":  reply.DesiredVersion,
		"desired_revision": reply.DesiredRevision,
		"snapshot_digest":  reply.SnapshotDigest,
		"current_revision": reply.CurrentRevision,
		"relay_listeners":  reply.RelayListeners,
		"egress_profiles":  reply.EgressProfiles,
		// ddns_config is dispatched unconditionally (like agent_config) so the agent
		// always sees its current extraction configuration. It is a *storage.DDNSConfig
		// carrying only domain + per-family source/interface — never a Cloudflare
		// credential (R7); CF tokens live only in the master process environment.
		"ddns_config": reply.DDNSConfig,
	}
	if reply.HealthAck {
		payload["health_ack"] = true
	}
	if reply.DownloadRelay != nil {
		payload["download_relay"] = reply.DownloadRelay
	}
	if reply.PKISecurity != nil {
		legacy, modern := reply.PKISecurity.AgentProjections()
		if legacy != nil {
			payload["pki_security"] = legacy
		}
		if modern != nil {
			payload["pki_security_v2"] = modern
		}
	}
	if len(reply.PKICredentials) != 0 {
		payload["pki_credentials"] = reply.PKICredentials
	}
	if reply.PKIStatus != nil {
		payload["pki_status"] = reply.PKIStatus
	}
	payload["agent_config"] = service.AgentRuntimeConfig{
		OutboundProxyURL:     reply.OutboundProxyURL,
		TrafficStatsInterval: reply.TrafficStatsInterval,
		TrafficStatsEnabled:  reply.TrafficStatsEnabled,
		TrafficBlocked:       reply.TrafficBlocked,
		TrafficBlockReason:   reply.TrafficBlockReason,
	}
	if reply.VersionPackage != "" {
		payload["version_package"] = absolutePublicURL(baseURL, reply.VersionPackage)
	}
	if reply.VersionPackageMeta != nil {
		meta := *reply.VersionPackageMeta
		meta.URL = absolutePublicURL(baseURL, meta.URL)
		payload["version_package_meta"] = meta
	}
	if reply.VersionSHA256 != "" {
		payload["version_sha256"] = reply.VersionSHA256
	}
	if reply.ConfigBlocked != "" {
		payload["config_blocked"] = reply.ConfigBlocked
	}
	if reply.HasUpdate {
		// Snapshot protocol v2: services[] replaces rules/l4_rules. Only agents
		// reporting the service_snapshot_v2 capability ever receive updates.
		payload["schema_version"] = storage.SnapshotSchemaVersionServices
		payload["services"] = storage.SnapshotServiceEntries(reply.Rules, reply.L4Rules)
		payload["plugin_generations"] = reply.PluginGenerations
		payload["plugin_dependencies"] = reply.PluginDependencies
		payload["plugin_policies"] = remotePluginPolicies(reply.PluginPolicies)
		payload["certificates"] = reply.Certificates
		payload["certificate_policies"] = reply.CertificatePolicies
	} else if len(reply.RelayListeners) > 0 {
		payload["certificates"] = reply.Certificates
		payload["certificate_policies"] = reply.CertificatePolicies
	}
	return payload
}

func remotePluginPolicies(policies []storage.PluginPolicy) []storage.PluginPolicy {
	if policies == nil {
		return nil
	}
	cloned := make([]storage.PluginPolicy, len(policies))
	for policyIndex, policy := range policies {
		cloned[policyIndex] = policy
		cloned[policyIndex].Stages = make([]storage.PolicyStage, len(policy.Stages))
		for stageIndex, stage := range policy.Stages {
			stage.ArtifactPath = ""
			stage.ExtensionPoints = append([]string(nil), stage.ExtensionPoints...)
			stage.GrantedScopes = append([]string(nil), stage.GrantedScopes...)
			stage.Config = append(json.RawMessage(nil), stage.Config...)
			cloned[policyIndex].Stages[stageIndex] = stage
		}
	}
	return cloned
}

func absolutePublicURL(baseURL string, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return trimmed
	}
	if strings.HasPrefix(trimmed, "/") {
		return strings.TrimRight(baseURL, "/") + trimmed
	}
	return trimmed
}

func (d Dependencies) handleJoinAgentScript(w http.ResponseWriter, r *http.Request) {
	script, err := d.buildJoinAgentScript(r)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorPayload("join script not available"))
		return
	}

	writeText(w, http.StatusOK, script, "application/x-sh; charset=utf-8")
}

func (d Dependencies) handlePublicAgentAsset(w http.ResponseWriter, r *http.Request) {
	assetName := publicAssetName(r.URL.Path)
	if assetName == "" {
		writeJSON(w, http.StatusNotFound, errorPayload("asset not found"))
		return
	}

	assetPath, ok := resolvePublicAgentAssetPath(d.Config.PublicAgentAssetsDir, assetName)
	if !ok {
		writeJSON(w, http.StatusNotFound, errorPayload("asset not found"))
		return
	}
	info, err := os.Stat(assetPath)
	if errors.Is(err, os.ErrNotExist) && strings.HasPrefix(assetName, "nre-agent-") {
		serveCompressedAgent(w, r, assetPath+".gz")
		return
	}
	if err != nil || !info.Mode().IsRegular() {
		writeJSON(w, http.StatusNotFound, errorPayload("asset not found"))
		return
	}

	serveFile(w, r, assetPath, staticContentType(assetPath), map[string]string{
		"Cache-Control": "public, max-age=300",
	})
}

func serveCompressedAgent(w http.ResponseWriter, r *http.Request, path string) {
	w.Header().Add("Vary", "Accept-Encoding")
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		writeJSON(w, http.StatusNotFound, errorPayload("asset not found"))
		return
	}
	const cache = "public, max-age=300"
	if acceptsStaticGzip(r.Header.Values("Accept-Encoding")) {
		serveFile(w, r, path, "application/octet-stream", map[string]string{
			"Cache-Control": cache, "Content-Encoding": "gzip",
		})
		return
	}

	// Legacy installers expect raw bytes. Each build produces a single gzip
	// member below 4 GiB, so its ISIZE trailer gives the length even on HEAD.
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	var size [4]byte
	if _, err := f.ReadAt(size[:], info.Size()-4); err != nil {
		http.Error(w, "invalid agent package", http.StatusInternalServerError)
		return
	}
	reader, err := gzip.NewReader(f)
	if err != nil {
		http.Error(w, "invalid agent package", http.StatusInternalServerError)
		return
	}
	defer reader.Close()
	w.Header().Set("Cache-Control", cache)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatUint(uint64(binary.LittleEndian.Uint32(size[:])), 10))
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, reader)
	}
}

func publicAssetName(requestPath string) string {
	switch {
	case strings.HasPrefix(requestPath, "/panel-api/public/agent-assets/"):
		return strings.TrimPrefix(requestPath, "/panel-api/public/agent-assets/")
	case strings.HasPrefix(requestPath, "/api/public/agent-assets/"):
		return strings.TrimPrefix(requestPath, "/api/public/agent-assets/")
	default:
		return ""
	}
}

func resolvePublicAgentAssetPath(root string, assetName string) (string, bool) {
	trimmed := strings.TrimSpace(assetName)
	if trimmed == "" {
		return "", false
	}
	if trimmed != filepath.Base(trimmed) {
		return "", false
	}
	if strings.ContainsAny(trimmed, `/\`) || trimmed == "." || trimmed == ".." {
		return "", false
	}
	return filepath.Join(filepath.Clean(root), trimmed), true
}
