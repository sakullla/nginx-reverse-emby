package control

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

// ErrPluginArtifactStaging indicates that a plugin artifact is still being
// downloaded in the background so the control loop should return promptly and
// keep periodic heartbeats running until the artifact is verified in cache.
var ErrPluginArtifactStaging = errors.New("plugin artifact staging is pending")

const maxPluginArtifactIdentityBytes = 256

const (
	minimumPluginArtifactDownloadTimeout = 2 * time.Minute
	maximumPluginArtifactDownloadTimeout = 30 * time.Minute
	minimumPluginArtifactBytesPerSecond  = 16 << 10
	pluginArtifactResponseAllowance      = 30 * time.Second
	defaultPluginArtifactInlineWait      = 5 * time.Second
	pluginArtifactLeaseMargin            = 10 * time.Second
	pluginArtifactReadBuffer             = 512 << 10
)

type stagedRevisionArtifacts struct {
	pull     model.RevisionPull
	snapshot model.Snapshot
	digest   string
	cancel   context.CancelFunc
	done     chan struct{}
	err      error
}

var pluginArtifactMaterializeLocks [64]sync.Mutex

func (c *SyncClient) preparePluginArtifacts(ctx context.Context, snapshot *model.Snapshot, revision int64, snapshotDigest string) error {
	if snapshot == nil {
		return nil
	}
	if err := model.ValidatePluginDependencies(*snapshot); err != nil {
		return err
	}
	if len(snapshot.PluginGenerations) == 0 && len(snapshot.PluginPolicies) == 0 {
		return nil
	}
	snapshotDigest = strings.ToLower(strings.TrimSpace(snapshotDigest))
	if revision <= 0 || snapshot.Revision != revision || !validSHA256Hex(snapshotDigest) {
		return errors.New("plugin policy snapshot has an invalid immutable revision identity")
	}
	required := make(map[string]struct{})
	for _, id := range policy.RequiredPolicyIDs(*snapshot) {
		required[id] = struct{}{}
	}
	cacheDir := strings.TrimSpace(c.cfg.PluginCacheDir)
	if len(snapshot.PluginGenerations) > 0 {
		if err := model.ValidatePluginGenerations(*snapshot, false); err != nil {
			return fmt.Errorf("validate plugin generations: %w", err)
		}
		generations := make([]model.PluginGeneration, 0, len(snapshot.PluginGenerations))
		for index := range snapshot.PluginGenerations {
			generation := clonePluginGeneration(snapshot.PluginGenerations[index])
			if cacheDir == "" {
				return errors.New("plugin generation snapshot requires an Agent artifact cache")
			}
			localPath, err := c.materializePluginGenerationArtifact(ctx, cacheDir, revision, snapshotDigest, generation)
			if err != nil {
				return fmt.Errorf("prepare required plugin generation %q: %w", generation.InstanceID, err)
			}
			generation.Artifact.LocalPath = localPath
			if err := generation.Validate(revision, true); err != nil {
				return fmt.Errorf("validate materialized plugin generation %q: %w", generation.InstanceID, err)
			}
			generations = append(generations, generation)
		}
		snapshot.PluginGenerations = generations
		if len(snapshot.PluginPolicies) == 0 {
			return nil
		}
	}
	materialized := make([]model.PluginPolicy, 0, len(snapshot.PluginPolicies))
	for policyIndex := range snapshot.PluginPolicies {
		definition := snapshot.PluginPolicies[policyIndex]
		definition.Stages = append([]model.PolicyStage(nil), definition.Stages...)
		var policyErr error
		for stageIndex := range definition.Stages {
			stage := &definition.Stages[stageIndex]
			*stage = model.ClonePolicyStage(*stage)
			if cacheDir == "" {
				policyErr = errors.New("plugin policy snapshot requires an Agent artifact cache")
				break
			}
			localPath, err := c.materializePluginArtifact(ctx, cacheDir, revision, snapshotDigest, *stage)
			if err != nil {
				policyErr = fmt.Errorf("stage %q: %w", stage.InstanceID, err)
				break
			}
			stage.ArtifactPath = localPath
		}
		if policyErr != nil {
			if _, directlyRequired := required[strings.TrimSpace(definition.ID)]; directlyRequired {
				return fmt.Errorf("prepare required plugin policy %q: %w", definition.ID, policyErr)
			}
			continue
		}
		materialized = append(materialized, definition)
	}
	snapshot.PluginPolicies = materialized
	return nil
}

func (c *SyncClient) materializePluginGenerationArtifact(ctx context.Context, cacheDir string, revision int64, snapshotDigest string, generation model.PluginGeneration) (string, error) {
	artifact := generation.Artifact
	extension := ".wasm"
	if generation.Runtime.Kind == model.PluginRuntimeRPCService {
		extension = ".bin"
	}
	return c.materializePluginArtifactSource(ctx, cacheDir, revision, snapshotDigest, artifact.ArtifactID, generation.PackageDigest,
		artifact.PackageIdentity, artifact.RelativePath, artifact.SHA256, artifact.SizeBytes, extension)
}

func (c *SyncClient) materializePluginArtifact(ctx context.Context, cacheDir string, revision int64, snapshotDigest string, stage model.PolicyStage) (string, error) {
	source := stage.ArtifactSource
	return c.materializePluginArtifactSource(ctx, cacheDir, revision, snapshotDigest, source.ArtifactID, stage.PackageDigest,
		source.PackageIdentity, source.RelativePath, source.SHA256, source.SizeBytes, ".wasm")
}

func (c *SyncClient) materializePluginArtifactSource(ctx context.Context, cacheDir string, revision int64, snapshotDigest, artifactID, packageDigest, packageIdentity, relativePath, artifactDigest string, sizeBytes int64, extension string) (string, error) {
	artifactID = strings.TrimSpace(artifactID)
	digest := strings.ToLower(strings.TrimSpace(artifactDigest))
	if artifactID == "" || len(artifactID) > maxPluginArtifactIdentityBytes || strings.ContainsAny(artifactID, "/\\\r\n\x00") {
		return "", errors.New("artifact identity is invalid")
	}
	if !validSHA256Hex(digest) {
		return "", errors.New("artifact digest identity is invalid")
	}
	if sizeBytes <= 0 {
		return "", errors.New("artifact size identity is invalid")
	}
	if !validPluginArtifactPackageIdentity(packageIdentity) ||
		!validSHA256Hex(strings.ToLower(strings.TrimSpace(packageDigest))) || strings.TrimSpace(relativePath) == "" {
		return "", errors.New("artifact package identity is incomplete")
	}
	if extension != ".wasm" && extension != ".bin" {
		return "", errors.New("artifact cache mode is invalid")
	}
	accept := "application/wasm"
	if extension == ".bin" {
		accept = "application/octet-stream"
	}

	targetDir := filepath.Join(cacheDir, "sha256", digest[:2])
	lockIndex := int(digest[0]) % len(pluginArtifactMaterializeLocks)
	pluginArtifactMaterializeLocks[lockIndex].Lock()
	defer pluginArtifactMaterializeLocks[lockIndex].Unlock()
	if err := os.MkdirAll(targetDir, 0o700); err != nil {
		return "", fmt.Errorf("create artifact cache: %w", err)
	}
	target := filepath.Join(targetDir, digest+extension)
	if matches, err := pluginArtifactFileMatches(target, digest, sizeBytes); err != nil {
		return "", err
	} else if matches {
		return target, nil
	}

	query := url.Values{}
	query.Set("revision", strconv.FormatInt(revision, 10))
	query.Set("snapshot_digest", snapshotDigest)
	endpoint := c.cfg.MasterURL + "/api/agent-plugin-artifacts/" + url.PathEscape(artifactID) + "?" + query.Encode()
	temporaryPath := target + ".partial"
	temporary, err := os.OpenFile(temporaryPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return "", fmt.Errorf("create artifact temporary file: %w", err)
	}
	defer temporary.Close()
	if err := temporary.Chmod(0o600); err != nil {
		return "", err
	}
	info, err := temporary.Stat()
	if err != nil {
		return "", fmt.Errorf("inspect artifact partial file: %w", err)
	}
	if info.Size() < 0 || info.Size() > sizeBytes {
		if err := temporary.Truncate(0); err != nil {
			return "", fmt.Errorf("reset invalid artifact partial file: %w", err)
		}
		info, err = temporary.Stat()
		if err != nil {
			return "", fmt.Errorf("inspect reset artifact partial file: %w", err)
		}
	}
	hash := sha256.New()
	if info.Size() > 0 {
		if _, err := temporary.Seek(0, io.SeekStart); err != nil {
			return "", fmt.Errorf("seek artifact partial prefix: %w", err)
		}
		if _, err := io.Copy(hash, io.LimitReader(temporary, info.Size())); err != nil {
			return "", fmt.Errorf("hash artifact partial prefix: %w", err)
		}
	}
	if _, err := temporary.Seek(info.Size(), io.SeekStart); err != nil {
		return "", fmt.Errorf("seek artifact partial append: %w", err)
	}
	if err := c.downloadPluginArtifactRange(ctx, endpoint, io.MultiWriter(temporary, hash), info.Size(), sizeBytes, accept, pluginArtifactDownloadTimeout(sizeBytes-info.Size())); err != nil {
		return "", err
	}
	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), digest) {
		_ = temporary.Close()
		_ = os.Remove(temporaryPath)
		return "", errors.New("downloaded artifact digest differs from snapshot identity")
	}
	if err := temporary.Sync(); err != nil {
		return "", fmt.Errorf("sync artifact temporary file: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return "", fmt.Errorf("close artifact temporary file: %w", err)
	}
	if err := publishPluginArtifact(temporaryPath, target); err != nil {
		return "", err
	}
	return target, nil
}

func validPluginArtifactPackageIdentity(value string) bool {
	if value == "" || len(value) > maxPluginArtifactIdentityBytes || value != strings.TrimSpace(value) {
		return false
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || strings.ContainsRune("._:@+-/", char) {
			continue
		}
		return false
	}
	return true
}

func clonePluginGeneration(generation model.PluginGeneration) model.PluginGeneration {
	generation.ManagedNetworkPolicies = model.CloneManagedNetworkPolicies(generation.ManagedNetworkPolicies)
	if generation.ManagedNetworkPolicy != nil {
		generation.ManagedNetworkPolicy = model.ClonePolicyRef(generation.ManagedNetworkPolicy)
	}
	generation.Config = append([]byte(nil), generation.Config...)
	generation.ExtensionPoints = append([]string(nil), generation.ExtensionPoints...)
	generation.RequiredFeatures = append([]string(nil), generation.RequiredFeatures...)
	generation.HTTPBackendProviders = append([]pluginsdk.HTTPBackendProviderDescriptor(nil), generation.HTTPBackendProviders...)
	generation.Grants = append([]model.PluginGrantProjection(nil), generation.Grants...)
	generation.SecretHandles = append([]model.PluginSecretHandle(nil), generation.SecretHandles...)
	return generation
}

func (c *SyncClient) downloadPluginArtifact(ctx context.Context, endpoint string, target io.Writer, digest string, size int64, accept string) error {
	hash := sha256.New()
	if err := c.downloadPluginArtifactRange(ctx, endpoint, io.MultiWriter(target, hash), 0, size, accept, pluginArtifactDownloadTimeout(size)); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), digest) {
		return errors.New("downloaded artifact digest differs from snapshot identity")
	}
	return nil
}

func (c *SyncClient) downloadPluginArtifactRange(ctx context.Context, endpoint string, target io.Writer, offset, size int64, accept string, timeout time.Duration) error {
	if offset < 0 || offset > size {
		return errors.New("artifact resume offset is invalid")
	}
	if offset == size {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("build artifact request: %w", err)
	}
	req.Header.Set("X-Agent-Token", c.cfg.AgentToken)
	req.Header.Set("Accept", accept)
	// Go's transparent gzip reader issues small reads against the HTTP/2
	// stream. Each flow-control write can cost a POST round trip in the
	// control tunnel. Buffer the encoded stream before decompression instead.
	buffered := size-offset >= pluginArtifactReadBuffer
	compressed := buffered && offset == 0 && (accept == "application/wasm" || accept == "application/octet-stream")
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	if compressed {
		req.Header.Set("Accept-Encoding", "gzip")
		req.Header.Set("X-NRE-Artifact-Transfer", "buffered")
	}
	client := *c.client
	client.Transport = panelDownloadTransport{client: c, direct: client.Transport}
	// Heartbeats are small and retain the shared client's short total timeout.
	// Plugin artifacts can be tens of MiB and cross slow Agent links, so bound
	// this transfer independently while the transport still enforces its
	// response-header timeout.
	client.Timeout = timeout
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download artifact: %w", err)
	}
	defer resp.Body.Close()
	if offset == 0 && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download artifact failed: %s", resp.Status)
	}
	if offset > 0 {
		if resp.StatusCode != http.StatusPartialContent || !validPluginArtifactContentRange(resp.Header.Get("Content-Range"), offset, size) {
			return errors.New("artifact server rejected resume range")
		}
	}
	remaining := size - offset
	var body io.Reader = resp.Body
	if buffered {
		body = bufio.NewReaderSize(body, pluginArtifactReadBuffer)
	}
	encoding := strings.TrimSpace(resp.Header.Get("Content-Encoding"))
	switch {
	case compressed && strings.EqualFold(encoding, "gzip"):
		decoded, err := gzip.NewReader(body)
		if err != nil {
			return fmt.Errorf("open compressed artifact: %w", err)
		}
		defer decoded.Close()
		body = decoded
	case encoding != "" && !strings.EqualFold(encoding, "identity"):
		return errors.New("unexpected artifact content encoding")
	case resp.ContentLength >= 0 && resp.ContentLength != remaining:
		return errors.New("downloaded artifact size differs from snapshot identity")
	}
	written, err := io.Copy(target, io.LimitReader(body, remaining+1))
	if err != nil {
		return fmt.Errorf("download artifact body: %w", err)
	}
	if written != remaining {
		return errors.New("downloaded artifact size differs from snapshot identity")
	}
	return nil
}

func validPluginArtifactContentRange(value string, offset, size int64) bool {
	if offset < 0 || offset >= size {
		return false
	}
	want := fmt.Sprintf("bytes %d-%d/%d", offset, size-1, size)
	return strings.TrimSpace(value) == want
}

func pluginArtifactDownloadTimeout(size int64) time.Duration {
	seconds := size / minimumPluginArtifactBytesPerSecond
	if size%minimumPluginArtifactBytesPerSecond != 0 {
		seconds++
	}
	maximumSeconds := int64((maximumPluginArtifactDownloadTimeout - pluginArtifactResponseAllowance) / time.Second)
	if seconds > maximumSeconds {
		return maximumPluginArtifactDownloadTimeout
	}
	timeout := pluginArtifactResponseAllowance + time.Duration(seconds)*time.Second
	if timeout < minimumPluginArtifactDownloadTimeout {
		return minimumPluginArtifactDownloadTimeout
	}
	return timeout
}

func pluginArtifactFileMatches(path, digest string, size int64) (bool, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("open cached artifact: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Size() != size {
		return false, nil
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return false, err
	}
	return strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), digest), nil
}

func publishPluginArtifact(temporaryPath, target string) error {
	if err := os.Rename(temporaryPath, target); err == nil {
		return nil
	}
	// Windows cannot atomically replace an existing destination. Move the bad
	// destination aside first and restore it if publishing the verified file
	// fails; artifacts for previous digests are never touched.
	stale := target + ".stale"
	_ = os.Remove(stale)
	if err := os.Rename(target, stale); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("quarantine stale artifact: %w", err)
	}
	if err := os.Rename(temporaryPath, target); err != nil {
		_ = os.Rename(stale, target)
		return fmt.Errorf("publish verified artifact: %w", err)
	}
	_ = os.Remove(stale)
	return nil
}

func validSHA256Hex(value string) bool {
	if len(value) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func (c *SyncClient) artifactInlineWait() time.Duration {
	if c != nil && c.cfg.ArtifactInlineWait > 0 {
		return c.cfg.ArtifactInlineWait
	}
	return defaultPluginArtifactInlineWait
}

// CancelArtifactStage stops any in-flight background plugin artifact download.
func (c *SyncClient) CancelArtifactStage() {
	if c == nil {
		return
	}
	c.artifactStageMu.Lock()
	stage := c.artifactStage
	c.artifactStage = nil
	c.artifactStageMu.Unlock()
	if stage != nil {
		stage.cancel()
	}
}

func (c *SyncClient) cancelStaleArtifactStage(desiredRevision int64) {
	if c == nil || desiredRevision <= 0 {
		return
	}
	c.artifactStageMu.Lock()
	stage := c.artifactStage
	if stage != nil && stage.pull.Lease != nil && desiredRevision > stage.pull.Lease.Revision {
		c.artifactStage = nil
	} else {
		stage = nil
	}
	c.artifactStageMu.Unlock()
	if stage != nil {
		stage.cancel()
	}
}

func (c *SyncClient) pollStagedRevisionArtifacts(ctx context.Context) (model.RevisionPull, bool, error) {
	c.artifactStageMu.Lock()
	stage := c.artifactStage
	c.artifactStageMu.Unlock()
	if stage == nil {
		return model.RevisionPull{}, false, nil
	}
	if err := ctx.Err(); err != nil {
		c.CancelArtifactStage()
		return model.RevisionPull{}, true, err
	}
	select {
	case <-stage.done:
	default:
		return model.RevisionPull{}, true, ErrPluginArtifactStaging
	}
	c.artifactStageMu.Lock()
	if c.artifactStage == stage {
		c.artifactStage = nil
	}
	c.artifactStageMu.Unlock()
	stage.cancel()
	if stage.err != nil {
		return model.RevisionPull{}, true, stage.err
	}
	if stage.pull.Lease == nil || !time.Now().UTC().Add(pluginArtifactLeaseMargin).Before(stage.pull.Lease.DeadlineAt) {
		// Artifacts are now verified in the immutable local cache; pull a fresh
		// lease so apply starts with a full apply budget.
		return model.RevisionPull{}, false, nil
	}
	if err := c.prepareDatasetArtifacts(ctx, &stage.snapshot, stage.pull.Lease.Revision, stage.pull.Lease.SnapshotDigest); err != nil {
		return model.RevisionPull{}, true, errors.Join(err, c.reportDatasetPreparationFailure(ctx, *stage.pull.Lease))
	}
	pull := stage.pull
	snapshot := stage.snapshot
	pull.Snapshot = &snapshot
	pull.VerifiedSnapshotDigest = stage.digest
	return pull, true, nil
}

func (c *SyncClient) stageRevisionArtifacts(ctx context.Context, pull model.RevisionPull, snapshot model.Snapshot, digest string) (model.RevisionPull, error) {
	if len(snapshot.PluginGenerations) == 0 && len(snapshot.PluginPolicies) == 0 {
		if err := c.prepareDatasetArtifacts(ctx, &snapshot, pull.Lease.Revision, pull.Lease.SnapshotDigest); err != nil {
			return model.RevisionPull{}, errors.Join(err, c.reportDatasetPreparationFailure(ctx, *pull.Lease))
		}
		pull.Snapshot = &snapshot
		pull.VerifiedSnapshotDigest = digest
		return pull, nil
	}
	stageCtx, cancel := context.WithCancel(ctx)
	staged := &stagedRevisionArtifacts{
		pull:     pull,
		snapshot: snapshot,
		digest:   digest,
		cancel:   cancel,
		done:     make(chan struct{}),
	}
	go func() {
		defer close(staged.done)
		staged.err = c.preparePluginArtifacts(stageCtx, &staged.snapshot, pull.Lease.Revision, pull.Lease.SnapshotDigest)
	}()

	timer := time.NewTimer(c.artifactInlineWait())
	defer timer.Stop()
	select {
	case <-staged.done:
		cancel()
		if staged.err != nil {
			return model.RevisionPull{}, staged.err
		}
		if err := c.prepareDatasetArtifacts(ctx, &staged.snapshot, pull.Lease.Revision, pull.Lease.SnapshotDigest); err != nil {
			return model.RevisionPull{}, errors.Join(err, c.reportDatasetPreparationFailure(ctx, *pull.Lease))
		}
		pull.Snapshot = &staged.snapshot
		pull.VerifiedSnapshotDigest = digest
		return pull, nil
	case <-ctx.Done():
		cancel()
		<-staged.done
		return model.RevisionPull{}, ctx.Err()
	case <-timer.C:
		c.artifactStageMu.Lock()
		prev := c.artifactStage
		c.artifactStage = staged
		c.artifactStageMu.Unlock()
		if prev != nil {
			prev.cancel()
		}
		return model.RevisionPull{}, ErrPluginArtifactStaging
	}
}
