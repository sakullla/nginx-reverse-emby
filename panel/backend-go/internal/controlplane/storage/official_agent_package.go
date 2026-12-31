package storage

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"gorm.io/gorm"
)

// Only runtime projections may reuse source evidence. New publications and
// intent checks still validate their own private copies. Keep the metadata
// bounded even when the catalog has many versions or very large trees.
type agentPackageSources struct {
	mu      sync.Mutex
	entries map[agentPackageKey]plugins.PackageSource
}

type agentPackageKey struct {
	policy, id, version, digest, signer string
	manifest                            [sha256.Size]byte
}

func (c *agentPackageSources) matches(key agentPackageKey, root string) bool {
	c.mu.Lock()
	source, ok := c.entries[key]
	c.mu.Unlock()
	// Do not serialize the file reads of independent heartbeats.
	return ok && source.Matches(root)
}

func (c *agentPackageSources) remember(key agentPackageKey, source plugins.PackageSource) {
	if source.PathCount() == 0 || source.PathCount() > 256 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[agentPackageKey]plugins.PackageSource)
	}
	if _, ok := c.entries[key]; !ok && len(c.entries) >= 32 {
		for old := range c.entries {
			delete(c.entries, old)
			break
		}
	}
	c.entries[key] = source
}

// Official trust is read again at publication. Within each projection or
// publication pass, reuse one policy and one validated copy of each package.
type officialAgentPackageVerifier struct {
	validator *plugins.Validator
	results   map[PluginPackageRow]error
	sources   *agentPackageSources
}

func isOfficialPluginPackage(pkg PluginPackageRow) bool {
	return pkg.SourceID == marketplace.OfficialSourceID || pkg.SourceKind == marketplace.SourceKindOfficial
}

func (v *officialAgentPackageVerifier) verify(ctx context.Context, db *gorm.DB, dataRoot string, pkg PluginPackageRow) error {
	if v == nil || !isOfficialPluginPackage(pkg) {
		return nil
	}
	if err, verified := v.results[pkg]; verified {
		return err
	}
	err := v.verifyPackage(db.WithContext(ctx), dataRoot, pkg)
	if v.results == nil {
		v.results = make(map[PluginPackageRow]error)
	}
	v.results[pkg] = err
	return err
}

func (v *officialAgentPackageVerifier) verifyPackage(db *gorm.DB, dataRoot string, pkg PluginPackageRow) error {
	trust := marketplace.SignatureTrust{
		SourceID: pkg.SourceID, SourceKind: pkg.SourceKind, KeyID: pkg.SignatureKeyID,
		PublicKey: pkg.SignaturePublicKey, Fingerprint: pkg.SignatureFingerprint,
	}
	if trust.SourceID != marketplace.OfficialSourceID || trust.SourceKind != marketplace.SourceKindOfficial {
		return errors.New("official package source identity is inconsistent")
	}
	if err := marketplace.ValidateSignatureTrust(trust); err != nil {
		return err
	}
	if v.validator == nil {
		lock, err := marketplace.ReadConfiguredOfficialMarketLock()
		if err != nil {
			return err
		}
		v.validator, err = lock.Validator(plugins.NewValidator(plugins.ValidatorOptions{}))
		if err != nil {
			return err
		}
	}
	if err := v.validator.AuthorizeOfficialPackage(pkg.PluginID, pkg.Version, pkg.Digest, pkg.SignatureKeyID); err != nil {
		return err
	}
	if v.validator.OfficialSignerFingerprint(pkg.SignatureKeyID) != pkg.SignatureFingerprint {
		return fmt.Errorf("%w: official signer fingerprint differs from the configured key", plugins.ErrOfficialPackageNotAuthorized)
	}
	if pkg.SignatureKeyID != plugins.OfficialSignatureKeyID {
		if err := verifyOfficialPackageVersion(db, pkg.PluginID, pkg.Version, pkg.Digest, pkg.SignatureKeyID); err != nil {
			return err
		}
	}
	if err := marketplace.ValidateCachePath(filepath.Join(dataRoot, "plugins", "packages"), pkg.CachePath, pkg.Digest, pkg.SignatureFingerprint); err != nil {
		return err
	}
	var manifest plugins.Manifest
	if err := json.Unmarshal([]byte(pkg.ManifestJSON), &manifest); err != nil {
		return errors.New("official package manifest differs from the verified cache")
	}
	// The exact stored manifest was compared to the signed manifest on the
	// initial pass. Never reuse a verdict for changed bytes, policy or signer.
	var key agentPackageKey
	var source plugins.PackageSource
	if v.sources != nil {
		key = agentPackageKey{
			policy: v.validator.OfficialPolicyID(), id: pkg.PluginID, version: pkg.Version,
			digest: pkg.Digest, signer: pkg.SignatureKeyID, manifest: sha256.Sum256([]byte(pkg.ManifestJSON)),
		}
	}
	if v.sources == nil || !v.sources.matches(key, pkg.CachePath) {
		verified, observed, err := v.validator.ValidatePackageWithSource(pkg.CachePath, plugins.PackageExpectation{
			ID: pkg.PluginID, Version: pkg.Version, SHA256: pkg.Digest, SignatureKeyID: pkg.SignatureKeyID,
		})
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(manifest, verified.Manifest) {
			return errors.New("official package manifest differs from the verified cache")
		}
		source = observed
	}
	projected, artifacts, err := ProjectPluginPackage(pkg, manifest)
	if err != nil {
		return err
	}
	if projected != pkg {
		return errors.New("official package runtime projection differs from the verified cache")
	}
	var storedArtifacts []PluginArtifactRow
	if err := db.Where("package_identity = ? AND package_digest = ?", pkg.Identity, pkg.Digest).Find(&storedArtifacts).Error; err != nil {
		return err
	}
	storedArtifacts = PrimaryPluginPackageArtifacts(manifest, storedArtifacts)
	slices.SortFunc(storedArtifacts, func(a, b PluginArtifactRow) int { return strings.Compare(a.Path, b.Path) })
	slices.SortFunc(artifacts, func(a, b PluginArtifactRow) int { return strings.Compare(a.Path, b.Path) })
	if !samePluginArtifactRows(storedArtifacts, artifacts) {
		return errors.New("official package artifact projection differs from the verified cache")
	}
	if v.sources != nil {
		v.sources.remember(key, source)
	}
	return nil
}
