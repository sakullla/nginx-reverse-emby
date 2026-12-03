package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"gorm.io/gorm"
)

// Official trust is read again at publication. Within each projection or
// publication pass, reuse one policy and one validated copy of each package.
type officialAgentPackageVerifier struct {
	validator *plugins.Validator
	results   map[PluginPackageRow]error
}

func (v *officialAgentPackageVerifier) verify(ctx context.Context, db *gorm.DB, dataRoot string, pkg PluginPackageRow) error {
	if v == nil || (pkg.SourceID != marketplace.OfficialSourceID && pkg.SourceKind != marketplace.SourceKindOfficial) {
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
	verified, err := v.validator.ValidatePackage(pkg.CachePath, plugins.PackageExpectation{
		ID: pkg.PluginID, Version: pkg.Version, SHA256: pkg.Digest, SignatureKeyID: pkg.SignatureKeyID,
	})
	if err != nil {
		return err
	}
	var manifest plugins.Manifest
	if err := json.Unmarshal([]byte(pkg.ManifestJSON), &manifest); err != nil || !reflect.DeepEqual(manifest, verified.Manifest) {
		return errors.New("official package manifest differs from the verified cache")
	}
	projected, artifacts, err := ProjectPluginPackage(pkg, verified.Manifest)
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
	return nil
}
