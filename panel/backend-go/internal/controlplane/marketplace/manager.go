package marketplace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"golang.org/x/sync/singleflight"
)

type Manager struct {
	root             string
	fetcher          Fetcher
	packageFetcher   PackageFetcher
	validator        *plugins.Validator
	validators       SourceValidatorFactory
	officialLockPath string
	cache            *VerifiedCache
	repository       Repository
	now              func() time.Time
	leaseTTL         time.Duration
	packageDownloads singleflight.Group
}

func NewManager(root string, fetcher Fetcher, validator *plugins.Validator, cache *VerifiedCache, repository Repository) (*Manager, error) {
	return newManager(root, fetcher, validator, cache, repository, func(Source) (*plugins.Validator, error) { return validator, nil })
}

func NewManagerWithSourceValidators(root string, fetcher Fetcher, validator *plugins.Validator, cache *VerifiedCache, repository Repository, validators SourceValidatorFactory) (*Manager, error) {
	return newManager(root, fetcher, validator, cache, repository, validators)
}

// NewManagerWithOfficialLock is the production constructor. The packaged lock
// owns official repository and signer identity, while every refresh resolves
// the current official branch to a new immutable OID.
func NewManagerWithOfficialLock(root string, fetcher Fetcher, validator *plugins.Validator, cache *VerifiedCache, repository Repository, validators SourceValidatorFactory, lockPath string) (*Manager, error) {
	manager, err := newManager(root, fetcher, validator, cache, repository, validators)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(lockPath) == "" {
		return nil, errors.New("official market lock path is required")
	}
	manager.officialLockPath = lockPath
	return manager, nil
}

func newManager(root string, fetcher Fetcher, validator *plugins.Validator, cache *VerifiedCache, repository Repository, validators SourceValidatorFactory) (*Manager, error) {
	if fetcher == nil || validator == nil || cache == nil || repository == nil {
		return nil, errors.New("fetcher, validator, cache, and repository are required")
	}
	if validators == nil {
		return nil, errors.New("source validator factory is required")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(root, "staging"), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(root, "snapshots"), 0o755); err != nil {
		return nil, err
	}
	return &Manager{root: root, fetcher: fetcher, packageFetcher: HTTPPackageFetcher{}, validator: validator, validators: validators, cache: cache, repository: repository, now: func() time.Time { return time.Now().UTC() }, leaseTTL: 10 * time.Minute}, nil
}

// AcquirePackage downloads and verifies one v2 official package only when a
// caller resolves that catalog entry for use. Refresh remains metadata-only.
func (m *Manager) AcquirePackage(ctx context.Context, source Source, entry plugins.MarketEntry) (string, error) {
	if source.Kind != SourceKindOfficial || !entry.Official || entry.BlobFormat == "" {
		return "", errors.New("on-demand acquisition requires an official v2 market entry")
	}
	snapshot, found, err := m.repository.CurrentSnapshot(ctx, source.ID)
	if err != nil {
		return "", err
	}
	if !found {
		return "", errors.New("current official snapshot is unavailable")
	}
	validator, trust, err := m.VerifyOfficialEntry(source, snapshot, entry)
	if err != nil {
		return "", err
	}
	key := snapshot.ID + ":" + entry.PackageSHA256 + ":" + entry.BlobSHA256 + ":" + trust.Fingerprint + ":" + validator.OfficialPolicyID()
	return m.coalescePackageAcquisition(ctx, key, func(acquireCtx context.Context) (string, error) {
		return m.acquirePackage(acquireCtx, source, entry, trust, validator)
	})
}

func (m *Manager) officialLock() (OfficialMarketLock, error) {
	if m.officialLockPath == "" {
		return ReadConfiguredOfficialMarketLock()
	}
	path, err := ResolveOfficialMarketLockPath(m.officialLockPath)
	if err != nil {
		return OfficialMarketLock{}, err
	}
	return ReadOfficialMarketLock(path)
}

// VerifyOfficialEntry binds a catalog projection to the current official lock
// and its signed source files before the projection can authorize cached bytes
// or a download. It also supports existing snapshots without stored evidence.
func (m *Manager) VerifyOfficialEntry(source Source, snapshot Snapshot, entry plugins.MarketEntry) (*plugins.Validator, SignatureTrust, error) {
	if err := ValidateSource(source); err != nil {
		return nil, SignatureTrust{}, err
	}
	if source.Kind != SourceKindOfficial || source.CurrentSnapshot == "" || snapshot.ID != source.CurrentSnapshot ||
		snapshot.SourceID != source.ID || snapshot.SourceRevision != source.ConfigRevision ||
		snapshot.Commit != source.CurrentResolvedOID || snapshot.RefKind != source.RefKind || snapshot.RefName != source.RefName {
		return nil, SignatureTrust{}, errors.New("official catalog changed before package verification")
	}
	expectedPath := filepath.Join(m.root, "snapshots", source.ID, snapshot.ID)
	if snapshot.Path != expectedPath || !strings.HasPrefix(snapshot.ID, "snapshot_") || filepath.Base(snapshot.ID) != snapshot.ID {
		return nil, SignatureTrust{}, errors.New("official snapshot path differs from its managed location")
	}
	lock, err := m.officialLock()
	if err != nil {
		return nil, SignatureTrust{}, err
	}
	desired, err := lock.Source(source.ConfigRevision)
	if err != nil || source.RefKind != desired.RefKind || source.RefName != desired.RefName {
		return nil, SignatureTrust{}, errors.New("official catalog does not match the configured repository reference")
	}
	validator, err := lock.Validator(m.validator)
	if err != nil {
		return nil, SignatureTrust{}, err
	}
	signed, err := ValidateOfficialLockCheckout(lock, snapshot.Path, snapshot.Commit, m.validator)
	if err != nil {
		return nil, SignatureTrust{}, err
	}
	if snapshot.Official != nil && (snapshot.Official.SignerKeyID != signed.OfficialEvidence.SignerKeyID ||
		snapshot.Official.ProvenanceSHA256 != signed.OfficialEvidence.ProvenanceSHA256 ||
		snapshot.Official.SignerFingerprint != validator.OfficialSignerFingerprint(signed.OfficialEvidence.SignerKeyID)) {
		return nil, SignatureTrust{}, errors.New("official catalog provenance differs from the signed snapshot")
	}
	for _, candidate := range signed.Manifest.Entries {
		// Name is an optional local presentation projection.
		candidate.Name = entry.Name
		if sameMarketEntry(candidate, entry) {
			if err := validator.ValidateOfficialEntry(entry); err != nil {
				return nil, SignatureTrust{}, err
			}
			trust, err := lock.SignatureTrust(entry.SignatureKeyID)
			return validator, trust, err
		}
	}
	return nil, SignatureTrust{}, errors.New("official package projection differs from the signed snapshot")
}

func sameMarketEntry(left, right plugins.MarketEntry) bool {
	leftJSON, leftErr := json.Marshal(left)
	rightJSON, rightErr := json.Marshal(right)
	return leftErr == nil && rightErr == nil && string(leftJSON) == string(rightJSON)
}

func (m *Manager) coalescePackageAcquisition(ctx context.Context, key string, acquire func(context.Context) (string, error)) (string, error) {
	if ctx == nil || strings.TrimSpace(key) == "" || acquire == nil {
		return "", errors.New("package acquisition context, key, and function are required")
	}
	timeout := m.leaseTTL
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	result := m.packageDownloads.DoChan(key, func() (any, error) {
		acquireCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
		defer cancel()
		return acquire(acquireCtx)
	})
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case completed := <-result:
		if completed.Err != nil {
			return "", completed.Err
		}
		path, ok := completed.Val.(string)
		if !ok || strings.TrimSpace(path) == "" {
			return "", errors.New("package acquisition returned an invalid cache path")
		}
		return path, nil
	}
}

func (m *Manager) acquirePackage(ctx context.Context, source Source, entry plugins.MarketEntry, trust SignatureTrust, validator *plugins.Validator) (string, error) {
	staging := filepath.Join(m.root, "package-staging", source.ID, randomID("package"))
	if err := os.MkdirAll(filepath.Dir(staging), 0o755); err != nil {
		return "", err
	}
	defer os.RemoveAll(staging)
	if err := m.packageFetcher.FetchPackage(ctx, entry, staging); err != nil {
		return "", err
	}
	validated, err := validator.ValidatePackage(staging, plugins.PackageExpectation{
		ID: entry.ID, Version: entry.Version, SHA256: entry.PackageSHA256, Capabilities: entry.Capabilities, Compatibility: entry.Compatibility,
		Runtime: entry.Runtime, Artifacts: entry.Artifacts, SignatureKeyID: entry.SignatureKeyID,
	})
	if err != nil {
		return "", err
	}
	return m.cache.StoreWithTrust(validated, validator, trust)
}

func (m *Manager) Refresh(ctx context.Context, source Source, actor OperationActor) (Snapshot, error) {
	var lock OfficialMarketLock
	officialPolicy := source.Kind == SourceKindOfficial
	if officialPolicy {
		var err error
		lock, err = m.officialLock()
		if err != nil {
			return Snapshot{}, err
		}
		desired, err := lock.Source(source.ConfigRevision)
		if err != nil {
			return Snapshot{}, err
		}
		if source.RefKind != desired.RefKind || source.RefName != desired.RefName {
			repository, ok := m.repository.(OfficialSourcePolicyRepository)
			if !ok {
				return Snapshot{}, errors.New("marketplace repository cannot reconcile the configured official branch")
			}
			source, err = repository.ReconcileOfficialMarketplaceSource(ctx, desired)
			if err != nil {
				return Snapshot{}, err
			}
		}
	}
	if err := ValidateSource(source); err != nil {
		return Snapshot{}, err
	}
	id := randomID("refresh")
	started := m.now()
	if actor.ActorID == "" {
		actor.ActorID = "system.marketplace"
	}
	if actor.CorrelationID == "" {
		actor.CorrelationID = id
	}
	trust, err := source.SignatureTrust()
	if err != nil {
		return Snapshot{}, err
	}
	operation := RefreshOperation{
		ID: id, SourceID: source.ID, SourceRevision: source.ConfigRevision, RefKind: source.RefKind, RefName: source.RefName,
		SignerSourceKind: trust.SourceKind, SignerKeyID: trust.KeyID, SignerPublicKey: trust.PublicKey, SignerFingerprint: trust.Fingerprint,
		Status: "running", StartedAt: started, LeaseToken: randomID("lease"), LeaseExpiresAt: started.Add(m.leaseTTL),
	}
	operation.Actor = actor
	if err := m.repository.AcquireRefreshLease(ctx, operation); err != nil {
		if errors.Is(err, ErrSourceGenerationChanged) {
			return Snapshot{}, err
		}
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		errorClass := "lease_acquire"
		if errors.Is(err, ErrRefreshLeaseHeld) {
			errorClass = "lease_contention"
		}
		if auditErr := m.repository.RecordRefreshRejection(cleanupCtx, operation, errorClass); auditErr != nil {
			return Snapshot{}, errors.Join(err, auditErr)
		}
		return Snapshot{}, err
	}
	storeRefreshIdentity(ctx, operation)
	refreshCtx, cancelRefresh := context.WithCancelCause(ctx)
	stopRenewal := m.startLeaseRenewal(refreshCtx, cancelRefresh, operation)
	defer stopRenewal()
	checkRefresh := func() error {
		if err := context.Cause(refreshCtx); err != nil {
			return err
		}
		return nil
	}
	staging := filepath.Join(m.root, "staging", source.ID, id)
	snapshotID := randomID("snapshot")
	snapshotPath := filepath.Join(m.root, "snapshots", source.ID, snapshotID)
	if cleanupRepository, ok := m.repository.(DirectoryCleanupRepository); ok {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		err := cleanupRepository.RegisterMarketplaceDirectoryCleanup(cleanupCtx, source.ID, operation.ID, []string{staging, snapshotPath})
		cleanupCancel()
		if err != nil {
			return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "staging_cleanup", err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(staging), 0o755); err != nil {
		return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "staging", err)
	}
	defer os.RemoveAll(staging)
	commit, err := m.fetcher.Fetch(refreshCtx, source, staging)
	if err != nil {
		return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "fetch", err)
	}
	if err := checkRefresh(); err != nil {
		return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "lease", err)
	}
	operation.Commit = commit
	var validator *plugins.Validator
	if officialPolicy {
		validator, err = lock.Validator(m.validator)
	} else {
		validator, err = m.validators(source)
	}
	if err != nil {
		return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "signer", err)
	}
	var validated plugins.ValidatedMarket
	var direct *plugins.DirectPluginSnapshot
	var packages []plugins.ValidatedPackage
	if officialPolicy {
		validated, err = ValidateOfficialLockCheckout(lock, staging, commit, m.validator)
	} else if source.Purpose == SourcePurposePlugin {
		var directResult plugins.ValidatedDirectPlugin
		directResult, err = validator.ValidateDirectPlugin(staging, source.Kind == SourceKindOfficial)
		if err == nil {
			direct = &directResult.Projection
			direct.Name = strings.TrimSpace(directResult.Package.Manifest.Name)
			packages = []plugins.ValidatedPackage{directResult.Package}
		}
	} else {
		validated, err = validator.ValidateMarket(staging, source.Kind == SourceKindOfficial)
	}
	if err != nil {
		return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "validation", err)
	}
	var official *OfficialSnapshotEvidence
	if officialPolicy {
		provenanceTrust, err := lock.SignatureTrust(validated.OfficialEvidence.SignerKeyID)
		if err != nil {
			return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "signer", err)
		}
		official = &OfficialSnapshotEvidence{
			PolicyID: validator.OfficialPolicyID(), SignerKeyID: validated.OfficialEvidence.SignerKeyID,
			SignerFingerprint: provenanceTrust.Fingerprint,
			ProvenanceSHA256:  validated.OfficialEvidence.ProvenanceSHA256, PackageSigners: make(map[string]SignatureTrust),
		}
		// The authenticated official format is a metadata-only catalog. Every
		// package is independently signature-checked when acquired.
		if len(validated.Packages) != 0 || official.PolicyID == "" || official.SignerKeyID == "" || !IsDigest(official.ProvenanceSHA256) {
			return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "validation", errors.New("official catalog verification evidence is incomplete"))
		}
	}
	for _, entry := range validated.Manifest.Entries {
		if official != nil {
			entryTrust, err := lock.SignatureTrust(entry.SignatureKeyID)
			if err != nil || entry.BlobFormat == "" {
				return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "signer", errors.New("official catalog entry has no bound package signer or blob"))
			}
			official.PackageSigners[entryTrust.KeyID] = entryTrust
		} else if entry.SignatureKeyID != trust.KeyID {
			return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "signer", errors.New("marketplace entry signer differs from its source-bound signer"))
		}
	}
	if direct != nil && direct.SignatureKeyID != trust.KeyID {
		return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "signer", errors.New("direct plugin signer differs from its source-bound signer"))
	}
	if packages == nil {
		packages = validated.Packages
	}
	applyPackageDisplayNames(validated.Manifest.Entries, packages)
	for _, candidate := range packages {
		if err := checkRefresh(); err != nil {
			return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "lease", err)
		}
		if err := m.repository.StagePackageAcquisition(refreshCtx, source.ID, candidate.Digest, operation.ID, trust); err != nil {
			return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "cache_reservation", err)
		}
		if err := m.repository.PublishPackageAcquisition(refreshCtx, source.ID, candidate.Digest, operation.ID, trust, func() error {
			_, err := m.cache.StoreWithTrust(candidate, validator, trust)
			return err
		}); err != nil {
			return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "cache", err)
		}
	}
	if err := checkRefresh(); err != nil {
		return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "lease", err)
	}
	previous, hadPrevious, previousErr := m.repository.CurrentSnapshot(ctx, source.ID)
	if previousErr != nil {
		return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "snapshot_read", previousErr)
	}
	if err := os.MkdirAll(filepath.Dir(snapshotPath), 0o755); err != nil {
		return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "snapshot", err)
	}
	if err := os.Rename(staging, snapshotPath); err != nil {
		return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "snapshot", err)
	}
	snapshot := Snapshot{ID: snapshotID, SourceID: source.ID, Commit: commit, SourceRevision: source.ConfigRevision, RefKind: source.RefKind, RefName: source.RefName, Path: snapshotPath, ValidatedAt: m.now(), Entries: validated.Manifest.Entries, DirectPlugin: direct, Official: official}
	finished := m.now()
	operation.Status = "succeeded"
	operation.FinishedAt = &finished
	operation.DiffJSON = snapshotDiff(previous, hadPrevious, snapshot)
	if err := checkRefresh(); err != nil {
		_ = os.RemoveAll(snapshotPath)
		return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "lease", err)
	}
	if official != nil {
		currentLock, lockErr := m.officialLock()
		if lockErr == nil {
			currentValidator, validatorErr := currentLock.Validator(m.validator)
			lockErr = validatorErr
			if validatorErr == nil && (currentValidator.OfficialPolicyID() != official.PolicyID || currentLock.RefName != snapshot.RefName) {
				lockErr = errors.New("official market policy changed during refresh")
			}
		}
		if lockErr != nil {
			_ = os.RemoveAll(snapshotPath)
			return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "policy", lockErr)
		}
	}
	if err := m.repository.PromoteSnapshotAndCompleteRefresh(refreshCtx, source, snapshot, operation); err != nil {
		_ = os.RemoveAll(snapshotPath)
		return Snapshot{}, m.failRefreshAndAbandon(ctx, operation, "promotion", err)
	}
	return snapshot, nil
}

func (m *Manager) failRefreshAndAbandon(ctx context.Context, operation RefreshOperation, class string, cause error) error {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	cleanupErr := m.repository.CompletePackageAcquisitions(cleanupCtx, operation.SourceID, operation.ID, false)
	cancel()
	return errors.Join(m.failRefresh(ctx, operation, class, cause), cleanupErr)
}

func (m *Manager) startLeaseRenewal(ctx context.Context, cancel context.CancelCauseFunc, operation RefreshOperation) func() {
	interval := m.leaseTTL / 3
	if interval <= 0 {
		interval = time.Second
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stop:
				return
			case now := <-ticker.C:
				renewal := operation
				renewal.LeaseExpiresAt = now.UTC().Add(m.leaseTTL)
				renewCtx, renewCancel := context.WithTimeout(context.WithoutCancel(ctx), interval)
				err := m.repository.RenewRefreshLease(renewCtx, renewal)
				renewCancel()
				if err != nil {
					cancel(fmt.Errorf("refresh lease renewal failed: %w", err))
					return
				}
			}
		}
	}()
	return func() {
		close(stop)
		<-done
	}
}

func (m *Manager) failRefresh(ctx context.Context, operation RefreshOperation, class string, cause error) error {
	finished := m.now()
	operation.Status = "failed"
	operation.ErrorClass = class
	operation.Error = cause.Error()
	operation.FinishedAt = &finished
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := m.repository.SaveRefreshOperation(cleanupCtx, operation); err != nil {
		return fmt.Errorf("%v (record refresh failure: %w)", cause, err)
	}
	return cause
}

// applyPackageDisplayNames projects the signed package manifests' display
// names onto the matching market entries so panel listings can show the
// publisher's localized names instead of falling back to plugin ids.
func applyPackageDisplayNames(entries []plugins.MarketEntry, packages []plugins.ValidatedPackage) {
	if len(entries) == 0 || len(packages) == 0 {
		return
	}
	names := make(map[string]string, len(packages))
	digests := make(map[string]string, len(packages))
	for _, candidate := range packages {
		name := strings.TrimSpace(candidate.Manifest.Name)
		if name == "" {
			continue
		}
		names[candidate.Manifest.ID+"\x00"+candidate.Manifest.Version] = name
		digests[strings.ToLower(candidate.Digest)] = name
	}
	for index := range entries {
		if name, ok := names[entries[index].ID+"\x00"+entries[index].Version]; ok {
			entries[index].Name = name
			continue
		}
		if name, ok := digests[strings.ToLower(entries[index].PackageSHA256)]; ok && name != "" {
			entries[index].Name = name
		}
	}
}

func snapshotDiff(current Snapshot, exists bool, next Snapshot) string {
	if !exists || current.ID == next.ID {
		return "{}"
	}
	oldEntries := make(map[string][]string, len(current.Entries))
	oldVersions := make(map[string][]string, len(current.Entries))
	for _, entry := range current.Entries {
		oldEntries[entry.ID] = append(oldEntries[entry.ID], entry.Version+"@"+strings.ToLower(entry.PackageSHA256))
		oldVersions[entry.ID] = append(oldVersions[entry.ID], entry.Version)
	}
	newEntries := make(map[string][]string, len(next.Entries))
	newVersions := make(map[string][]string, len(next.Entries))
	for _, entry := range next.Entries {
		newEntries[entry.ID] = append(newEntries[entry.ID], entry.Version+"@"+strings.ToLower(entry.PackageSHA256))
		newVersions[entry.ID] = append(newVersions[entry.ID], entry.Version)
	}
	diff := map[string]string{}
	for id, versions := range newEntries {
		sort.Strings(versions)
		previous := oldEntries[id]
		sort.Strings(previous)
		currentVersions, nextVersions := strings.Join(previous, ","), strings.Join(versions, ",")
		oldLabels, nextLabels := oldVersions[id], newVersions[id]
		sort.Strings(oldLabels)
		sort.Strings(nextLabels)
		if currentVersions == "" {
			diff[id] = "added:" + strings.Join(nextLabels, ",")
		} else if currentVersions != nextVersions {
			if strings.Join(oldLabels, ",") == strings.Join(nextLabels, ",") {
				diff[id] = "digest_changed:" + nextVersions
			} else {
				diff[id] = strings.Join(oldLabels, ",") + "->" + strings.Join(nextLabels, ",")
			}
		}
		delete(oldEntries, id)
	}
	for id, versions := range oldEntries {
		sort.Strings(versions)
		labels := oldVersions[id]
		sort.Strings(labels)
		diff[id] = "removed:" + strings.Join(labels, ",")
	}
	encoded, _ := json.Marshal(diff)
	return string(encoded)
}

func randomID(prefix string) string {
	value := make([]byte, 12)
	if _, err := rand.Read(value); err != nil {
		panic(err)
	}
	return prefix + "_" + hex.EncodeToString(value)
}
