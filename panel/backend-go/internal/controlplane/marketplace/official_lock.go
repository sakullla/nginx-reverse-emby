package marketplace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/embeddedassets"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"go.yaml.in/yaml/v4"
)

const (
	OfficialMarketLockFile         = "official-market.lock"
	OfficialMarketLockPathEnv      = "PANEL_OFFICIAL_MARKET_LOCK_FILE"
	packagedOfficialMarketLockPath = "/opt/nginx-reverse-emby/official-market.lock"
	EmbeddedOfficialMarketLockPath = "embedded://official-market.lock"
)

var (
	officialLockExecutableDir = embeddedassets.ExecutableDir
	officialLockPackagedPath  = packagedOfficialMarketLockPath
	officialLockWorkingDir    = os.Getwd
)

type OfficialMarketLock struct {
	SchemaVersion     int                   `yaml:"schema_version" json:"schema_version"`
	Repository        string                `yaml:"repository" json:"repository"`
	RefKind           string                `yaml:"ref_kind" json:"ref_kind"`
	RefName           string                `yaml:"ref_name" json:"ref_name"`
	SDKABIs           []string              `yaml:"sdk_abis" json:"sdk_abis"`
	SignatureKeyID    string                `yaml:"signature_key_id" json:"signature_key_id"`
	PostQuantumSigner *OfficialMarketSigner `yaml:"post_quantum_signer,omitempty" json:"post_quantum_signer,omitempty"`
}

type OfficialMarketSigner struct {
	KeyID     string `yaml:"key_id" json:"key_id"`
	PublicKey string `yaml:"public_key" json:"public_key"`
}

// ResolveOfficialMarketLockPath resolves an explicit absolute path, the
// packaged container location, a lock file placed alongside the running
// executable, a repository root identified by its Go module marker, or the
// built-in embedded official-market.lock fallback. It never treats the process
// working directory itself as the lock owner.
func ResolveOfficialMarketLockPath(configured string) (string, error) {
	configured = strings.TrimSpace(configured)
	if configured != "" {
		if configured == EmbeddedOfficialMarketLockPath {
			if _, err := embeddedassets.ReadOfficialMarketLock(); err != nil {
				return "", fmt.Errorf("embedded official market lock is unavailable: %w", err)
			}
			return EmbeddedOfficialMarketLockPath, nil
		}
		if !filepath.IsAbs(configured) {
			return "", errors.New("configured official market lock path must be absolute")
		}
		return verifiedOfficialMarketLockFile(configured)
	}
	if officialLockPackagedPath != "" {
		if candidate, err := verifiedOfficialMarketLockFile(officialLockPackagedPath); err == nil {
			return candidate, nil
		}
	}
	if exeDir := strings.TrimSpace(officialLockExecutableDir()); exeDir != "" {
		if candidate, err := verifiedOfficialMarketLockFile(filepath.Join(exeDir, OfficialMarketLockFile)); err == nil {
			return candidate, nil
		}
	}
	if workingDirectory, err := officialLockWorkingDir(); err == nil && strings.TrimSpace(workingDirectory) != "" {
		for directory := filepath.Clean(workingDirectory); ; directory = filepath.Dir(directory) {
			moduleMarker := filepath.Join(directory, "panel", "backend-go", "go.mod")
			if info, markerErr := os.Lstat(moduleMarker); markerErr == nil && info.Mode().IsRegular() {
				if candidate, candidateErr := verifiedOfficialMarketLockFile(filepath.Join(directory, OfficialMarketLockFile)); candidateErr == nil {
					return candidate, nil
				}
			}
			parent := filepath.Dir(directory)
			if parent == directory {
				break
			}
		}
	}
	if _, err := embeddedassets.ReadOfficialMarketLock(); err == nil {
		return EmbeddedOfficialMarketLockPath, nil
	}
	return "", errors.New("official market lock was not found at the configured, packaged, executable, repository, or embedded location")
}

func verifiedOfficialMarketLockFile(name string) (string, error) {
	name, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("official market lock path is not a regular file")
	}
	return filepath.Clean(name), nil
}

func ReadOfficialMarketLock(name string) (OfficialMarketLock, error) {
	var (
		data []byte
		err  error
	)
	if strings.TrimSpace(name) == EmbeddedOfficialMarketLockPath {
		data, err = embeddedassets.ReadOfficialMarketLock()
	} else {
		data, err = os.ReadFile(name)
	}
	if err != nil {
		return OfficialMarketLock{}, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var lock OfficialMarketLock
	if err := decoder.Decode(&lock); err != nil {
		return OfficialMarketLock{}, fmt.Errorf("official market lock schema: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err != nil {
			return OfficialMarketLock{}, fmt.Errorf("official market lock trailing document: %w", err)
		}
		return OfficialMarketLock{}, errors.New("official market lock must contain exactly one YAML document")
	}
	if err := ValidateOfficialMarketLock(lock); err != nil {
		return OfficialMarketLock{}, err
	}
	return lock, nil
}

func ValidateOfficialMarketLock(lock OfficialMarketLock) error {
	if lock.SchemaVersion != 1 || lock.Repository != OfficialSourceURL {
		return errors.New("official market lock has an invalid schema or repository identity")
	}
	if lock.RefKind != GitRefKindBranch {
		return errors.New("official market policy must track a movable branch")
	}
	if _, err := OfficialSourceForBranch(lock.RefName, 1); err != nil {
		return fmt.Errorf("official market policy branch: %w", err)
	}
	wantABIs := []string{pluginsdk.PolicyABIV1, pluginsdk.RPCABIV1}
	gotABIs := append([]string(nil), lock.SDKABIs...)
	sort.Strings(gotABIs)
	sort.Strings(wantABIs)
	if len(gotABIs) != len(wantABIs) || gotABIs[0] != wantABIs[0] || gotABIs[1] != wantABIs[1] {
		return errors.New("official market lock SDK ABI set is incomplete or unsupported")
	}
	if lock.SignatureKeyID != plugins.OfficialSignatureKeyID {
		return errors.New("official market lock signature identity is not the built-in official root")
	}
	if signer := lock.PostQuantumSigner; signer != nil {
		if plugins.ValidateSignerKeyID(signer.KeyID) != nil || signer.KeyID == lock.SignatureKeyID {
			return errors.New("official market lock requires a distinct canonical post-quantum signer identity")
		}
		if _, err := plugins.ParseOfficialMLDSAPublicKey(signer.PublicKey); err != nil {
			return fmt.Errorf("official market lock post-quantum signer: %w", err)
		}
	}
	return nil
}

// Validator binds the local trust policy before a checkout or package is
// read. The file can provision a verification key, never a private key.
func (lock OfficialMarketLock) Validator(base *plugins.Validator) (*plugins.Validator, error) {
	if err := ValidateOfficialMarketLock(lock); err != nil {
		return nil, err
	}
	if signer := lock.PostQuantumSigner; signer != nil {
		return base.WithOfficialMarketTrust(signer.KeyID, signer.PublicKey)
	}
	return base.WithOfficialMarketTrust("", "")
}

func (lock OfficialMarketLock) SignatureTrust(keyID string) (SignatureTrust, error) {
	if err := ValidateOfficialMarketLock(lock); err != nil {
		return SignatureTrust{}, err
	}
	if keyID == lock.SignatureKeyID {
		return OfficialSource().SignatureTrust()
	}
	signer := lock.PostQuantumSigner
	if signer == nil || signer.KeyID != keyID {
		return SignatureTrust{}, fmt.Errorf("%w: official market signer is absent from the configured trust policy", plugins.ErrOfficialPackageNotAuthorized)
	}
	// ValidateOfficialMarketLock has already checked the canonical encoding.
	raw, err := base64.StdEncoding.DecodeString(signer.PublicKey)
	if err != nil {
		return SignatureTrust{}, err
	}
	digest := sha256.Sum256(raw)
	return SignatureTrust{SourceID: OfficialSourceID, SourceKind: SourceKindOfficial, KeyID: signer.KeyID,
		PublicKey: signer.PublicKey, Fingerprint: hex.EncodeToString(digest[:])}, nil
}

func (lock OfficialMarketLock) Source(revision uint64) (Source, error) {
	if err := ValidateOfficialMarketLock(lock); err != nil {
		return Source{}, err
	}
	return OfficialSourceForBranch(lock.RefName, revision)
}

// ValidateOfficialLockCheckout validates one isolated, metadata-free refresh
// result. The policy intentionally does not pin checkoutOID, but requires the
// fetcher to return a full immutable OID for snapshot provenance.
func ValidateOfficialLockCheckout(lock OfficialMarketLock, checkoutRoot, checkoutOID string, base *plugins.Validator) (plugins.ValidatedMarket, error) {
	validator, err := lock.Validator(base)
	if err != nil {
		return plugins.ValidatedMarket{}, err
	}
	if !IsFullCommitOID(checkoutOID) {
		return plugins.ValidatedMarket{}, errors.New("official checkout requires a non-zero lowercase full Git OID")
	}
	validated, err := validator.ValidateMarket(checkoutRoot, true)
	if err != nil {
		return plugins.ValidatedMarket{}, fmt.Errorf("official market snapshot is invalid: %w", err)
	}
	if validated.OfficialEvidence.SignerKeyID == lock.SignatureKeyID && checkoutOID != validator.OfficialLegacyMarketCommit() {
		return plugins.ValidatedMarket{}, errors.New("legacy official checkout does not match the frozen market commit")
	}
	return validated, nil
}

// ValidateOfficialMarketAtLock resolves the current built-in official branch,
// validates its isolated tree, and returns the full OID used for this refresh.
// It never reads a sibling development worktree.
func ValidateOfficialMarketAtLock(ctx context.Context, lock OfficialMarketLock, validator *plugins.Validator) (plugins.ValidatedMarket, string, error) {
	if err := ValidateOfficialMarketLock(lock); err != nil {
		return plugins.ValidatedMarket{}, "", err
	}
	temporary, err := os.MkdirTemp("", "nre-official-market-")
	if err != nil {
		return plugins.ValidatedMarket{}, "", err
	}
	defer os.RemoveAll(temporary)
	checkout := filepath.Join(temporary, "checkout")
	source, err := lock.Source(1)
	if err != nil {
		return plugins.ValidatedMarket{}, "", err
	}
	commit, err := (GoGitFetcher{}).Fetch(ctx, source, checkout)
	if err != nil {
		return plugins.ValidatedMarket{}, "", err
	}
	validated, err := ValidateOfficialLockCheckout(lock, checkout, commit, validator)
	return validated, commit, err
}
