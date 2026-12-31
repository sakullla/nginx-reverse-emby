package plugins

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

const (
	OfficialMarketProvenanceFile = "provenance.json"
	OfficialMarketSignatureFile  = "provenance.signature.json"
	OfficialMarketAgentsFile     = "AGENTS.md"
	OfficialPackageFilesFile     = "package.files.json"
	OfficialPackageSignatureFile = "signature.json"
	maxOfficialSignatureBytes    = 8192
)

var officialCommitOIDPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
var errOfficialSignatureEnvelope = errors.New("invalid official signature envelope")

type officialMarketManifestV1 struct {
	SchemaVersion int                       `yaml:"schema_version"`
	Commit        string                    `yaml:"commit"`
	SDKABI        string                    `yaml:"sdk_abi"`
	Packages      []officialMarketPackageV1 `yaml:"packages"`
}

type officialMarketPackageV1 struct {
	ID             string `yaml:"id"`
	Version        string `yaml:"version"`
	Runtime        string `yaml:"runtime"`
	ABI            string `yaml:"abi"`
	PackageSHA256  string `yaml:"package_sha256"`
	PackageURL     string `yaml:"package_url"`
	SignerIdentity string `yaml:"signer_identity"`
}

type officialPackageFileManifestV1 struct {
	SchemaVersion int                    `json:"schema_version"`
	PayloadSHA256 string                 `json:"payload_sha256"`
	Files         []officialFileRecordV1 `json:"files"`
}

type officialFileRecordV1 struct {
	Path   string `json:"path"`
	Mode   string `json:"mode"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type officialMarketProvenanceV1 struct {
	SchemaVersion       int                           `json:"schema_version"`
	RepositoryCommit    string                        `json:"repository_commit"`
	MarketSHA256        string                        `json:"market_sha256"`
	SDKRepositoryCommit string                        `json:"sdk_repository_commit"`
	SDKDescriptorSHA256 string                        `json:"sdk_descriptor_sha256"`
	SDKABIs             []string                      `json:"sdk_abis"`
	SignerIdentity      string                        `json:"signer_identity"`
	Packages            []officialPackageProvenanceV1 `json:"packages"`
}

type officialPackageProvenanceV1 struct {
	ID            string `json:"id"`
	Version       string `json:"version"`
	Path          string `json:"path"`
	PackageSHA256 string `json:"package_sha256"`
}

type officialPackageEnvelopeV1 struct {
	digest  string
	stats   packageStats
	records []officialFileRecordV1
}

func hasOfficialPackageEnvelopeV1(root string) (bool, error) {
	for _, name := range []string{OfficialPackageFilesFile, OfficialPackageSignatureFile} {
		if _, err := os.Lstat(filepath.Join(root, name)); err == nil {
			return true, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return false, validationError("package_envelope", name, err)
		}
	}
	return false, nil
}

func (v *Validator) validateOfficialPackageV1Snapshot(root, sourceRoot string, expected PackageExpectation, precomputed *PackageSource) (ValidatedPackage, error) {
	manifestData, err := readBoundedFile(filepath.Join(root, PackageManifestFile), v.options.MaxFileBytes)
	if err != nil {
		return ValidatedPackage{}, validationError("manifest", PackageManifestFile, err)
	}
	var manifest Manifest
	if err := decodeStrictYAML(manifestData, &manifest); err != nil {
		return ValidatedPackage{}, validationError("manifest_schema", PackageManifestFile, err)
	}
	if !hexDigestPattern.MatchString(strings.ToLower(strings.TrimSpace(expected.SHA256))) {
		return ValidatedPackage{}, validationError("index_checksum_missing", OfficialPackageFilesFile, errors.New("official package validation requires its complete package digest"))
	}
	signerIdentity := expected.SignatureKeyID
	if signerIdentity == "" {
		signerIdentity = manifest.Signature.KeyID
	}
	envelope, err := v.verifyOfficialPackageEnvelopeV1WithSource(root, officialMarketPackageV1{
		ID:             manifest.ID,
		Version:        manifest.Version,
		Runtime:        manifest.Runtime.Kind,
		ABI:            manifest.Runtime.ABI,
		PackageSHA256:  strings.ToLower(strings.TrimSpace(expected.SHA256)),
		SignerIdentity: signerIdentity,
	}, precomputed)
	if err != nil {
		return ValidatedPackage{}, err
	}
	verifiedDigests := make(map[string]string, len(envelope.records))
	for _, record := range envelope.records {
		verifiedDigests[record.Path] = record.SHA256
	}
	validated, err := v.validatePackageContent(root, sourceRoot, expected, envelope.stats, verifiedDigests, func(string, PackageExpectation) (string, error) {
		return envelope.digest, nil
	}, v.verifyOfficialManifestSignatureV1)
	if err != nil {
		return ValidatedPackage{}, err
	}
	if err := validateOfficialManifestPayloadV1(validated.Manifest, envelope.records); err != nil {
		return ValidatedPackage{}, err
	}
	validated.officialPolicyID = v.OfficialPolicyID()
	return validated, nil
}

func (v *Validator) validateOfficialMarketV1Snapshot(root, sourceRoot string, marketData []byte) (ValidatedMarket, error) {
	var header struct {
		SchemaVersion int              `yaml:"schema_version"`
		Commit        string           `yaml:"commit"`
		SDKABI        string           `yaml:"sdk_abi"`
		Packages      []map[string]any `yaml:"packages"`
	}
	if err := decodeStrictYAML(marketData, &header); err != nil {
		return ValidatedMarket{}, validationError("market_schema", MarketManifestFile, err)
	}
	if header.SchemaVersion == 2 {
		return v.validateOfficialMarketV2Snapshot(root, sourceRoot, marketData)
	}
	if v.officialPolicy != nil {
		return ValidatedMarket{}, validationError("market_provenance", MarketManifestFile, errors.New("official policy requires a signed, content-addressed market index"))
	}
	return v.validateOfficialMarketV1EagerSnapshot(root, sourceRoot, marketData)
}

func (v *Validator) validateOfficialMarketV1EagerSnapshot(root, sourceRoot string, marketData []byte) (ValidatedMarket, error) {
	var market officialMarketManifestV1
	if err := decodeStrictYAML(marketData, &market); err != nil {
		return ValidatedMarket{}, validationError("market_schema", MarketManifestFile, err)
	}
	if err := v.validateOfficialMarketManifestV1(market); err != nil {
		return ValidatedMarket{}, validationError("market_schema", MarketManifestFile, err)
	}
	provenance, provenanceData, err := readOfficialMarketProvenanceV1(root)
	if err != nil {
		return ValidatedMarket{}, err
	}
	if err := v.verifyOfficialMarketProvenanceSignature(root, provenanceData, OfficialSignatureKeyID); err != nil {
		return ValidatedMarket{}, err
	}
	if err := validateOfficialMarketProvenanceV1(marketData, market, provenance); err != nil {
		return ValidatedMarket{}, validationError("market_provenance", OfficialMarketProvenanceFile, err)
	}
	if err := inspectOfficialMarketTreeV1(root, market, v.options); err != nil {
		return ValidatedMarket{}, err
	}

	projection := MarketManifest{SchemaVersion: 1, Name: "Sakullla Official", Entries: make([]MarketEntry, 0, len(market.Packages))}
	result := ValidatedMarket{Manifest: projection, Packages: make([]ValidatedPackage, 0, len(market.Packages))}
	for _, entry := range market.Packages {
		packageRoot, err := securePackagePath(root, entry.PackageURL)
		if err != nil {
			return ValidatedMarket{}, validationError("package_path", entry.PackageURL, err)
		}
		envelope, err := v.verifyOfficialPackageEnvelopeV1(packageRoot, entry)
		if err != nil {
			return ValidatedMarket{}, err
		}
		sourcePackageRoot := filepath.Clean(filepath.Join(sourceRoot, filepath.FromSlash(entry.PackageURL)))
		expected := PackageExpectation{ID: entry.ID, Version: entry.Version, SignatureKeyID: entry.SignerIdentity}
		verifiedDigests := make(map[string]string, len(envelope.records))
		for _, record := range envelope.records {
			verifiedDigests[record.Path] = record.SHA256
		}
		validated, err := v.validatePackageContent(packageRoot, sourcePackageRoot, expected, envelope.stats, verifiedDigests, func(string, PackageExpectation) (string, error) {
			return envelope.digest, nil
		}, v.verifyOfficialManifestSignatureV1)
		if err != nil {
			return ValidatedMarket{}, err
		}
		if validated.Manifest.Runtime.Kind != entry.Runtime || validated.Manifest.Runtime.ABI != entry.ABI {
			return ValidatedMarket{}, validationError("runtime_mismatch", PackageManifestFile, fmt.Errorf("market runtime for %s@%s differs from signed manifest", entry.ID, entry.Version))
		}
		if err := validateOfficialManifestPayloadV1(validated.Manifest, envelope.records); err != nil {
			return ValidatedMarket{}, err
		}
		artifacts := make([]ArtifactIndex, 0, len(validated.Manifest.Artifacts))
		for _, artifact := range validated.Manifest.Artifacts {
			artifacts = append(artifacts, ArtifactIndex{SHA256: strings.ToLower(artifact.SHA256), Size: artifact.Size, GOOS: artifact.GOOS, GOARCH: artifact.GOARCH})
		}
		result.Manifest.Entries = append(result.Manifest.Entries, MarketEntry{
			ID: entry.ID, Version: entry.Version, Name: strings.TrimSpace(validated.Manifest.Name), Description: validated.Manifest.Description,
			Capabilities: append([]string(nil), validated.Manifest.ExtensionPoints...), Compatibility: validated.Manifest.Compatibility,
			Runtime:   RuntimeIndex{Kind: validated.Manifest.Runtime.Kind, ABI: validated.Manifest.Runtime.ABI, HostScope: validated.Manifest.Runtime.HostScope, PolicyKind: validated.Manifest.Runtime.PolicyKind},
			Artifacts: artifacts, PackagePath: entry.PackageURL, PackageSHA256: envelope.digest,
			SignatureKeyID: entry.SignerIdentity, Provenance: "sakullla-plugins", Official: true,
		})
		result.Packages = append(result.Packages, validated)
	}
	return result, nil
}

func (v *Validator) validateOfficialMarketManifestV1(market officialMarketManifestV1) error {
	if market.SchemaVersion != 1 || !officialCommitOIDPattern.MatchString(market.Commit) || market.Commit == strings.Repeat("0", 40) {
		return errors.New("schema_version 1 and a non-zero lowercase full source commit are required")
	}
	if market.SDKABI != pluginsdk.PolicyABIV1+","+pluginsdk.RPCABIV1 {
		return errors.New("sdk_abi must be the canonical supported ABI list")
	}
	if len(market.Packages) == 0 || len(market.Packages) > v.options.MaxMarketPackages {
		return errors.New("market package count is empty or exceeds limit")
	}
	previous := ""
	for index, entry := range market.Packages {
		key := entry.ID + "\x00" + entry.Version
		expectedPath := "packages/" + entry.ID + "/" + entry.Version
		if !identifierPattern.MatchString(entry.ID) || !IsSemanticVersion(entry.Version) || !hexDigestPattern.MatchString(entry.PackageSHA256) {
			return fmt.Errorf("package %d has invalid identity, version, or digest", index)
		}
		if entry.PackageURL != expectedPath || entry.SignerIdentity != OfficialSignatureKeyID {
			return fmt.Errorf("package %s@%s has non-canonical path or signer", entry.ID, entry.Version)
		}
		if entry.Runtime != pluginsdk.RuntimeWASMPolicy && entry.Runtime != pluginsdk.RuntimeRPCService {
			return fmt.Errorf("package %s@%s has unsupported runtime", entry.ID, entry.Version)
		}
		if (entry.Runtime == pluginsdk.RuntimeWASMPolicy && entry.ABI != pluginsdk.PolicyABIV1) || (entry.Runtime == pluginsdk.RuntimeRPCService && entry.ABI != pluginsdk.RPCABIV1) {
			return fmt.Errorf("package %s@%s runtime and ABI differ", entry.ID, entry.Version)
		}
		if previous != "" && key <= previous {
			return errors.New("market packages must be unique and sorted by id and version")
		}
		previous = key
	}
	return nil
}

func readOfficialMarketProvenanceV1(root string) (officialMarketProvenanceV1, []byte, error) {
	data, err := readBoundedFile(filepath.Join(root, OfficialMarketProvenanceFile), 1<<20)
	if err != nil {
		return officialMarketProvenanceV1{}, nil, validationError("market_provenance", OfficialMarketProvenanceFile, err)
	}
	var provenance officialMarketProvenanceV1
	if err := decodeStrictJSONV1(data, &provenance); err != nil {
		return officialMarketProvenanceV1{}, nil, validationError("market_provenance", OfficialMarketProvenanceFile, err)
	}
	return provenance, data, nil
}

func (v *Validator) verifyOfficialMarketProvenanceSignature(root string, provenanceData []byte, signerID string) error {
	signatureData, err := readBoundedFile(filepath.Join(root, OfficialMarketSignatureFile), maxOfficialSignatureBytes)
	if err != nil {
		return validationError("market_signature_missing", OfficialMarketSignatureFile, err)
	}
	digest := sha256.Sum256(provenanceData)
	if err := v.verifyOfficialSignature(signatureData, signerID, pluginsdk.OfficialSignaturePurposeProvenance, digest); err != nil {
		if errors.Is(err, errOfficialSignatureEnvelope) {
			return validationError("market_signature", OfficialMarketSignatureFile, err)
		}
		return validationError("market_signature_mismatch", OfficialMarketSignatureFile, err)
	}
	return nil
}

func (v *Validator) verifyOfficialSignature(data []byte, signerID, purpose string, digest [sha256.Size]byte) error {
	// Reject duplicate members as well as unknown fields. In particular a
	// producer and the host must not resolve different envelope identities.
	var signature pluginsdk.OfficialSignatureEnvelope
	if err := jsonv2.Unmarshal(data, &signature, jsonv2.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("%w: %w", errOfficialSignatureEnvelope, err)
	}
	if key := v.officialMLDSAKey(signerID); key != nil {
		return pluginsdk.VerifyOfficialSignatureV2(signature, signerID, purpose, digest, key)
	}
	publicKey, trusted := v.trustedSigners[signerID]
	if !trusted || signature.SchemaVersion != 1 || signature.Algorithm != "ed25519" || signature.Purpose != "" ||
		signature.Identity != signerID || signature.PayloadSHA256 != hex.EncodeToString(digest[:]) {
		return fmt.Errorf("%w: legacy signature identity, algorithm, or digest differs", errOfficialSignatureEnvelope)
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(signature.Signature)
	if err != nil || len(raw) != ed25519.SignatureSize || base64.StdEncoding.EncodeToString(raw) != signature.Signature ||
		!ed25519.Verify(publicKey, digest[:], raw) {
		return errors.New("raw legacy SHA-256 signature is invalid")
	}
	return nil
}

func validateOfficialMarketProvenanceV1(marketData []byte, market officialMarketManifestV1, provenance officialMarketProvenanceV1) error {
	marketDigest := sha256.Sum256(marketData)
	if provenance.SchemaVersion != 1 || provenance.RepositoryCommit != market.Commit || provenance.MarketSHA256 != hex.EncodeToString(marketDigest[:]) {
		return errors.New("market source commit or SHA-256 differs from provenance")
	}
	if err := validateOfficialSDKProvenance(provenance.SDKRepositoryCommit, provenance.SDKDescriptorSHA256); err != nil {
		return err
	}
	if len(provenance.SDKABIs) != 2 || provenance.SDKABIs[0] != pluginsdk.PolicyABIV1 || provenance.SDKABIs[1] != pluginsdk.RPCABIV1 || provenance.SignerIdentity != OfficialSignatureKeyID {
		return errors.New("SDK ABI or signer provenance is invalid")
	}
	if len(provenance.Packages) != len(market.Packages) {
		return errors.New("package provenance count differs from market")
	}
	for index, entry := range market.Packages {
		evidence := provenance.Packages[index]
		if evidence.ID != entry.ID || evidence.Version != entry.Version || evidence.Path != entry.PackageURL || evidence.PackageSHA256 != entry.PackageSHA256 {
			return fmt.Errorf("package provenance %d differs from market", index)
		}
	}
	return nil
}

func validateOfficialSDKProvenance(commit, descriptorDigest string) error {
	if !officialCommitOIDPattern.MatchString(commit) || commit == strings.Repeat("0", 40) {
		return errors.New("SDK provenance requires a non-zero lowercase full commit")
	}
	// The signed digest identifies the SDK used to build the release, not
	// the SDK embedded in this host. Compatible SDK revisions can have
	// different descriptors; package compatibility and runtime handshakes
	// enforce the actual ABI, version and capability requirements.
	if !hexDigestPattern.MatchString(descriptorDigest) || descriptorDigest == strings.Repeat("0", 64) {
		return errors.New("SDK provenance requires a non-zero lowercase descriptor SHA-256")
	}
	return nil
}

func (v *Validator) verifyOfficialPackageEnvelopeV1(root string, entry officialMarketPackageV1) (officialPackageEnvelopeV1, error) {
	return v.verifyOfficialPackageEnvelopeV1WithSource(root, entry, nil)
}

func (v *Validator) verifyOfficialPackageEnvelopeV1WithSource(root string, entry officialMarketPackageV1, precomputed *PackageSource) (officialPackageEnvelopeV1, error) {
	if err := v.checkOfficialPackageTrust(entry.ID, entry.Version, entry.PackageSHA256, entry.SignerIdentity); err != nil {
		return officialPackageEnvelopeV1{}, validationError("package_trust", OfficialPackageSignatureFile, err)
	}
	manifestData, err := readBoundedFile(filepath.Join(root, OfficialPackageFilesFile), v.options.MaxFileBytes)
	if err != nil {
		return officialPackageEnvelopeV1{}, validationError("package_files", OfficialPackageFilesFile, err)
	}
	var manifest officialPackageFileManifestV1
	if err := decodeStrictJSONV1(manifestData, &manifest); err != nil {
		return officialPackageEnvelopeV1{}, validationError("package_files", OfficialPackageFilesFile, err)
	}
	if manifest.SchemaVersion != 1 || !hexDigestPattern.MatchString(manifest.PayloadSHA256) || len(manifest.Files) == 0 {
		return officialPackageEnvelopeV1{}, validationError("package_files", OfficialPackageFilesFile, errors.New("schema_version 1, payload digest, and files are required"))
	}
	var actual []officialFileRecordV1
	var stats packageStats
	if precomputed != nil {
		actual, stats, err = officialPackageFilesFromSource(*precomputed, v.options)
	} else {
		actual, stats, err = collectOfficialPackageFilesV1(root, v.options)
	}
	if err != nil {
		return officialPackageEnvelopeV1{}, err
	}
	if len(actual) != len(manifest.Files)+2 {
		return officialPackageEnvelopeV1{}, validationError("package_files", OfficialPackageFilesFile, errors.New("file manifest does not cover the package tree"))
	}
	actualByPath := make(map[string]officialFileRecordV1, len(actual))
	for _, record := range actual {
		actualByPath[record.Path] = record
	}
	previous := ""
	for index, record := range manifest.Files {
		if !fs.ValidPath(record.Path) || record.Path == OfficialPackageFilesFile || record.Path == OfficialPackageSignatureFile || record.Path <= previous {
			return officialPackageEnvelopeV1{}, validationError("package_files", OfficialPackageFilesFile, fmt.Errorf("record %d path is non-canonical, duplicate, or unsorted", index))
		}
		if (record.Mode != "0644" && record.Mode != "0755") || !hexDigestPattern.MatchString(record.SHA256) || record.Size < 0 {
			return officialPackageEnvelopeV1{}, validationError("package_files", OfficialPackageFilesFile, fmt.Errorf("record %d mode, digest, or size is invalid", index))
		}
		got, ok := actualByPath[record.Path]
		if !ok || got.SHA256 != record.SHA256 || got.Size != record.Size {
			return officialPackageEnvelopeV1{}, validationError("package_payload", record.Path, errors.New("file bytes or size differ from signed record"))
		}
		previous = record.Path
	}
	if digestOfficialFileRecordsV1(manifest.Files) != manifest.PayloadSHA256 {
		return officialPackageEnvelopeV1{}, validationError("package_digest", OfficialPackageFilesFile, errors.New("payload digest differs from file records"))
	}

	signatureData, err := readBoundedFile(filepath.Join(root, OfficialPackageSignatureFile), maxOfficialSignatureBytes)
	if err != nil {
		return officialPackageEnvelopeV1{}, validationError("signature_missing", OfficialPackageSignatureFile, err)
	}
	payload, err := parseOfficialSignatureDigest(manifest.PayloadSHA256)
	if err != nil {
		return officialPackageEnvelopeV1{}, validationError("signature", OfficialPackageSignatureFile, err)
	}
	if err := v.verifyOfficialSignature(signatureData, entry.SignerIdentity, pluginsdk.OfficialSignaturePurposePackage, payload); err != nil {
		if errors.Is(err, errOfficialSignatureEnvelope) {
			return officialPackageEnvelopeV1{}, validationError("signature", OfficialPackageSignatureFile, err)
		}
		return officialPackageEnvelopeV1{}, validationError("signature_mismatch", OfficialPackageSignatureFile, err)
	}

	all := append([]officialFileRecordV1(nil), manifest.Files...)
	filesRecord := actualByPath[OfficialPackageFilesFile]
	filesRecord.Mode = "0644"
	signatureRecord := actualByPath[OfficialPackageSignatureFile]
	signatureRecord.Mode = "0644"
	all = append(all, filesRecord, signatureRecord)
	sort.Slice(all, func(i, j int) bool { return all[i].Path < all[j].Path })
	packageDigest := digestOfficialFileRecordsV1(all)
	if packageDigest != entry.PackageSHA256 {
		return officialPackageEnvelopeV1{}, validationError("index_checksum_mismatch", OfficialPackageFilesFile, errors.New("market package_sha256 differs from complete package tree"))
	}
	return officialPackageEnvelopeV1{digest: packageDigest, stats: stats, records: manifest.Files}, nil
}

func officialPackageFilesFromSource(source PackageSource, options ValidatorOptions) ([]officialFileRecordV1, packageStats, error) {
	records := make([]officialFileRecordV1, 0, len(source.entries))
	var stats packageStats
	for canonical, entry := range source.entries {
		if entry.isDir {
			continue
		}
		records = append(records, officialFileRecordV1{
			Path:   canonical,
			SHA256: hex.EncodeToString(entry.digest[:]),
			Size:   entry.size,
		})
		stats.files++
		stats.bytes += entry.size
		if stats.files > options.MaxFiles || stats.bytes > options.MaxPackageBytes {
			return nil, packageStats{}, validationError("size_limit", canonical, errors.New("package size or file count limit exceeded"))
		}
	}
	return records, stats, nil
}

func collectOfficialPackageFilesV1(root string, options ValidatorOptions) ([]officialFileRecordV1, packageStats, error) {
	var records []officialFileRecordV1
	var stats packageStats
	buffer := make([]byte, 256<<10)
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if name == root || entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || entry.Type()&fs.ModeSymlink != 0 {
			return validationError("file_type", relative, errors.New("only regular non-symlink package files are allowed"))
		}
		digest, err := hashStableRegularFile(name, info, options.MaxFileBytes, buffer)
		if err != nil {
			return validationError("package_payload", relative, err)
		}
		records = append(records, officialFileRecordV1{Path: relative, SHA256: hex.EncodeToString(digest[:]), Size: info.Size()})
		stats.files++
		stats.bytes += info.Size()
		if stats.files > options.MaxFiles || stats.bytes > options.MaxPackageBytes {
			return validationError("size_limit", relative, errors.New("package size or file count limit exceeded"))
		}
		return nil
	})
	return records, stats, err
}

func digestOfficialFileRecordsV1(records []officialFileRecordV1) string {
	hash := sha256.New()
	for _, record := range records {
		fmt.Fprintf(hash, "%s\x00%s\x00%d\x00%s\n", record.Path, record.Mode, record.Size, record.SHA256)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func parseOfficialSignatureDigest(value string) ([sha256.Size]byte, error) {
	var digest [sha256.Size]byte
	if !hexDigestPattern.MatchString(value) {
		return digest, errors.New("expected a canonical SHA-256 digest")
	}
	_, err := hex.Decode(digest[:], []byte(value))
	return digest, err
}

func (v *Validator) verifyOfficialManifestSignatureV1(_ string, manifest Manifest, _ string, expectedKeyID string) error {
	algorithm := v.officialSignatureAlgorithm(manifest.Signature.KeyID)
	if algorithm == "" {
		return validationError("signature_identity", OfficialPackageSignatureFile, fmt.Errorf("signer %q is not trusted", manifest.Signature.KeyID))
	}
	if manifest.Signature.Algorithm != algorithm || manifest.Signature.File != OfficialPackageSignatureFile || (expectedKeyID != "" && manifest.Signature.KeyID != expectedKeyID) {
		return validationError("signature", PackageManifestFile, errors.New("official manifest must bind the verified signature.json signer and algorithm"))
	}
	return nil
}

func validateOfficialManifestPayloadV1(manifest Manifest, records []officialFileRecordV1) error {
	declared := map[string]string{
		PackageManifestFile: "0644", manifest.ConfigSchema: "0644", "NOTICE": "0644", "sbom.spdx.json": "0644",
	}
	if manifest.UISchema != "" {
		declared[manifest.UISchema] = "0644"
	}
	for _, asset := range manifest.Assets {
		declared[filepath.ToSlash(asset)] = "0644"
	}
	for _, migration := range manifest.Migrations {
		declared[filepath.ToSlash(migration.File)] = "0644"
	}
	for _, artifact := range manifest.Artifacts {
		mode := "0644"
		if artifact.Mode == "executable" {
			mode = "0755"
		}
		declared[filepath.ToSlash(artifact.Path)] = mode
	}
	if len(declared) != len(records) {
		return validationError("undeclared_payload", OfficialPackageFilesFile, errors.New("signed payload and manifest declarations differ"))
	}
	for _, record := range records {
		mode, ok := declared[record.Path]
		if !ok || mode != record.Mode {
			return validationError("undeclared_payload", record.Path, errors.New("signed file path or mode is not declared by plugin.yaml"))
		}
	}
	return nil
}

func inspectOfficialMarketTreeV1(root string, market officialMarketManifestV1, options ValidatorOptions) error {
	allowedRoot := map[string]struct{}{
		MarketManifestFile: {}, OfficialMarketProvenanceFile: {}, OfficialMarketSignatureFile: {}, OfficialMarketAgentsFile: {},
		"NOTICE": {}, "SBOM.spdx.json": {}, "THIRD_PARTY_LICENSES.json": {},
	}
	packageRoots := make([]string, 0, len(market.Packages))
	for _, entry := range market.Packages {
		packageRoots = append(packageRoots, entry.PackageURL)
	}
	files, bytesTotal := 0, int64(0)
	return filepath.WalkDir(root, func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if name == root || entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || entry.Type()&fs.ModeSymlink != 0 {
			return validationError("market_tree", relative, errors.New("market tree contains a non-regular file"))
		}
		_, allowed := allowedRoot[relative]
		if !allowed {
			for _, packageRoot := range packageRoots {
				if strings.HasPrefix(relative, packageRoot+"/") {
					allowed = true
					break
				}
			}
		}
		if !allowed {
			return validationError("market_tree", relative, errors.New("market tree contains unreferenced content"))
		}
		files++
		bytesTotal += info.Size()
		if files > options.MaxMarketFiles || bytesTotal > options.MaxMarketBytes {
			return validationError("market_budget", relative, errors.New("market tree exceeds file or byte budget"))
		}
		return nil
	})
}

func decodeStrictJSONV1(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return errors.New("multiple JSON values are forbidden")
		}
		return err
	}
	return nil
}
