package plugins

import (
	"crypto/mldsa"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

// Frozen from the verified official-market checkout on 2026-12-03. This is
// host data, never loaded from the marketplace checkout being validated.
//
//go:embed official-history.json
var officialHistoryData []byte

type officialLegacyHistory struct {
	MarketCommit     string                        `json:"market_commit"`
	SourceCommit     string                        `json:"source_commit"`
	ProvenanceSHA256 string                        `json:"provenance_sha256"`
	MarketSHA256     string                        `json:"market_sha256"`
	Packages         []officialPackageProvenanceV2 `json:"packages"`
}

type officialMarketPolicy struct {
	id            string
	modernKeyID   string
	modernKey     *mldsa.PublicKey
	history       officialLegacyHistory
	legacyEntries map[string]officialPackageProvenanceV2
}

type historicalOfficialSigner struct {
	keyID string
	key   *mldsa.PublicKey
}

// ErrOfficialPackageNotAuthorized identifies a package outside the current
// official policy.
var ErrOfficialPackageNotAuthorized = errors.New("official package is not authorized by current policy")

// VerifyHistoricalOfficialPackageIntegrity verifies the exact envelope of an
// already-installed official package. The caller must authenticate the
// expectation and signer using the immutable installation records. The result
// carries no current official policy authorization.
func (v *Validator) VerifyHistoricalOfficialPackageIntegrity(root string, expected PackageExpectation, encodedKey string) (ValidatedPackage, error) {
	if v == nil {
		return ValidatedPackage{}, errors.New("plugin validator is required")
	}
	if !identifierPattern.MatchString(expected.ID) || !IsSemanticVersion(expected.Version) ||
		!hexDigestPattern.MatchString(expected.SHA256) || ValidateSignerKeyID(expected.SignatureKeyID) != nil {
		return ValidatedPackage{}, errors.New("historical official package verification requires an exact package identity")
	}
	options := v.options
	options.TrustedSigners = nil
	options.TrustedSignerPolicy = TrustedSignerPolicyOfficialRoot
	validator := packageIntegrityValidator(options)
	if expected.SignatureKeyID == OfficialSignatureKeyID {
		if encodedKey != base64.StdEncoding.EncodeToString(validator.trustedSigners[OfficialSignatureKeyID]) {
			return ValidatedPackage{}, errors.New("historical official Ed25519 key differs from the built-in key")
		}
	} else {
		key, err := ParseOfficialMLDSAPublicKey(encodedKey)
		if err != nil {
			return ValidatedPackage{}, err
		}
		validator.historicalOfficialSigner = &historicalOfficialSigner{keyID: expected.SignatureKeyID, key: key}
	}
	result, _, err := validator.validatePackage(root, expected, validator.validateOfficialPackageV1Snapshot)
	return result, err
}

// WithOfficialMarketTrust strips custom signers from the base validator, then
// binds the built-in legacy history and an optional ML-DSA-65 key supplied by
// a trusted local policy. A publisher-controlled checkout supplies neither.
func (v *Validator) WithOfficialMarketTrust(modernKeyID, encodedModernKey string) (*Validator, error) {
	if v == nil {
		return nil, errors.New("plugin validator is required")
	}
	trust := &officialMarketPolicy{modernKeyID: modernKeyID, legacyEntries: make(map[string]officialPackageProvenanceV2)}
	if modernKeyID != "" || encodedModernKey != "" {
		if ValidateSignerKeyID(modernKeyID) != nil || modernKeyID == OfficialSignatureKeyID {
			return nil, errors.New("invalid ML-DSA-65 official signer identity")
		}
		key, err := ParseOfficialMLDSAPublicKey(encodedModernKey)
		if err != nil {
			return nil, err
		}
		trust.modernKey = key
	}
	if err := decodeStrictJSONV1(officialHistoryData, &trust.history); err != nil {
		return nil, fmt.Errorf("embedded official legacy history: %w", err)
	}
	if !officialCommitOIDPattern.MatchString(trust.history.MarketCommit) || !officialCommitOIDPattern.MatchString(trust.history.SourceCommit) ||
		!hexDigestPattern.MatchString(trust.history.ProvenanceSHA256) || !hexDigestPattern.MatchString(trust.history.MarketSHA256) ||
		len(trust.history.Packages) == 0 {
		return nil, errors.New("embedded official legacy history is incomplete")
	}
	for _, entry := range trust.history.Packages {
		key := officialVersionKey(entry.ID, entry.Version)
		if _, duplicate := trust.legacyEntries[key]; duplicate || !identifierPattern.MatchString(entry.ID) || !IsSemanticVersion(entry.Version) ||
			!hexDigestPattern.MatchString(entry.PackageSHA256) || !hexDigestPattern.MatchString(entry.BlobSHA256) ||
			entry.BlobSize <= 0 || entry.BlobFormat != officialPackageBlobFormatV1 ||
			entry.PackageURL != officialPackageBlobURL(trust.history.SourceCommit, entry.ID, entry.Version, entry.BlobSHA256) {
			return nil, errors.New("invalid package in embedded official legacy history")
		}
		trust.legacyEntries[key] = entry
	}
	canonicalHistory, err := json.Marshal(trust.history)
	if err != nil {
		return nil, err
	}
	material := strings.Join([]string{"nre-official-market-policy-v1", OfficialSignatureKeyID, officialSignaturePublicKeyHex,
		digestBytes(canonicalHistory), modernKeyID, encodedModernKey}, "\x00")
	trust.id = digestBytes([]byte(material))
	result := v.WithTrustedSigners(nil, TrustedSignerPolicyOfficialRoot)
	result.officialPolicy = trust
	result.snapshotHook = v.snapshotHook
	result.allowRetiredCapabilities = v.allowRetiredCapabilities
	return result, nil
}

func ParseOfficialMLDSAPublicKey(encoded string) (*mldsa.PublicKey, error) {
	if len(encoded) != base64.StdEncoding.EncodedLen(mldsa.MLDSA65().PublicKeySize()) {
		return nil, errors.New("official signer requires a canonical base64 ML-DSA-65 public key")
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || base64.StdEncoding.EncodeToString(raw) != encoded {
		return nil, errors.New("official signer requires a canonical base64 ML-DSA-65 public key")
	}
	return mldsa.NewPublicKey(mldsa.MLDSA65(), raw)
}

func (v *Validator) OfficialPolicyID() string {
	if v == nil || v.officialPolicy == nil {
		return ""
	}
	return v.officialPolicy.id
}

// OfficialSignerFingerprint identifies the public key selected by the
// validator's explicit official policy for a verified package.
func (v *Validator) OfficialSignerFingerprint(keyID string) string {
	if v == nil || v.officialPolicy == nil {
		return ""
	}
	if keyID == OfficialSignatureKeyID {
		return digestBytes(v.trustedSigners[keyID])
	}
	if v.officialPolicy.modernKey != nil && keyID == v.officialPolicy.modernKeyID {
		return digestBytes(v.officialPolicy.modernKey.Bytes())
	}
	return ""
}

// OfficialLegacyMarketCommit identifies the immutable checkout from which
// the built-in Ed25519 history was produced.
func (v *Validator) OfficialLegacyMarketCommit() string {
	if v == nil || v.officialPolicy == nil {
		return ""
	}
	return v.officialPolicy.history.MarketCommit
}

func officialVersionKey(id, version string) string {
	return id + "\x00" + version
}

// AuthorizeOfficialPackage checks package identity against an explicit current
// official policy. Callers must still verify the package's signed bytes.
func (v *Validator) AuthorizeOfficialPackage(id, version, digest, keyID string) error {
	if v == nil || v.officialPolicy == nil {
		return errors.New("current official package policy is required")
	}
	return v.checkOfficialPackageTrust(id, version, digest, keyID)
}

// ValidateOfficialEntry applies the current trust rule to one market entry.
// A caller consuming stored metadata must also verify the signed projection
// that supplied it so an otherwise valid entry cannot be injected locally.
func (v *Validator) ValidateOfficialEntry(entry MarketEntry) error {
	if !entry.Official {
		return errors.New("official market entry is required")
	}
	if v.officialPolicy == nil {
		if entry.SignatureKeyID != OfficialSignatureKeyID {
			return errors.New("official entry signer has no configured trust")
		}
		return nil
	}
	if err := v.checkOfficialPackageTrust(entry.ID, entry.Version, entry.PackageSHA256, entry.SignatureKeyID); err != nil {
		return err
	}
	if entry.SignatureKeyID == OfficialSignatureKeyID {
		frozen := v.officialPolicy.legacyEntries[officialVersionKey(entry.ID, entry.Version)]
		if frozen.PackageURL != entry.PackagePath || frozen.BlobSHA256 != entry.BlobSHA256 ||
			frozen.BlobSize != entry.BlobSize || frozen.BlobFormat != entry.BlobFormat {
			return errors.New("legacy official blob is outside the frozen history")
		}
	}
	return nil
}

func (v *Validator) checkOfficialPackageTrust(id, version, digest, signerID string) error {
	if v.officialPolicy == nil {
		return nil
	}
	history, known := v.officialPolicy.legacyEntries[officialVersionKey(id, version)]
	switch {
	case signerID == OfficialSignatureKeyID:
		if !known || history.PackageSHA256 != digest {
			return fmt.Errorf("%w: legacy official package is outside the frozen history", ErrOfficialPackageNotAuthorized)
		}
	case v.officialPolicy.modernKey != nil && signerID == v.officialPolicy.modernKeyID:
		if known {
			return fmt.Errorf("%w: post-quantum package cannot replace a frozen official version", ErrOfficialPackageNotAuthorized)
		}
	default:
		return fmt.Errorf("%w: official package signer has no configured trust", ErrOfficialPackageNotAuthorized)
	}
	return nil
}

func (v *Validator) officialSignatureAlgorithm(keyID string) string {
	if v.officialMLDSAKey(keyID) != nil {
		return pluginsdk.OfficialSignatureAlgorithmV2
	}
	if _, trusted := v.trustedSigners[keyID]; trusted {
		return "ed25519"
	}
	return ""
}

func (v *Validator) officialMLDSAKey(keyID string) *mldsa.PublicKey {
	if v.officialPolicy != nil && keyID == v.officialPolicy.modernKeyID {
		return v.officialPolicy.modernKey
	}
	if v.historicalOfficialSigner != nil && keyID == v.historicalOfficialSigner.keyID {
		return v.historicalOfficialSigner.key
	}
	return nil
}

func (v *Validator) checkOfficialProvenanceTrust(marketData, provenanceData []byte, signerID string) error {
	if v.officialPolicy == nil {
		return nil
	}
	if signerID == OfficialSignatureKeyID {
		frozen := v.officialPolicy.history
		if digestBytes(marketData) != frozen.MarketSHA256 || digestBytes(provenanceData) != frozen.ProvenanceSHA256 {
			return errors.New("legacy official provenance is outside the frozen history")
		}
		return nil
	}
	if v.officialPolicy.modernKey != nil && signerID == v.officialPolicy.modernKeyID {
		return nil
	}
	return errors.New("official provenance signer has no configured trust")
}
