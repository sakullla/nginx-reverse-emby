//go:build !integration

package plugins

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"go.yaml.in/yaml/v4"
)

func newOfficialProvenanceFixture(t *testing.T) (string, *Validator, officialMarketProvenanceV2) {
	t.Helper()
	root := t.TempDir()
	commit := strings.Repeat("1", 40)
	entry := officialMarketPackageV2{
		ID: "rate-limit", Version: "1.0.0", Description: "Rate limiting", Capabilities: []string{"http.request"},
		Compatibility: Compatibility{Host: "*", Agent: "*"}, Runtime: pluginsdk.RuntimeWASMPolicy,
		ABI: pluginsdk.PolicyABIV1, HostScope: pluginsdk.HostScopeAgent, PolicyKind: "rate",
		Artifacts:     []ArtifactIndex{{SHA256: strings.Repeat("b", 64), Size: 8}},
		PackageSHA256: strings.Repeat("d", 64), BlobSHA256: strings.Repeat("e", 64),
		BlobSize: 100, BlobFormat: officialPackageBlobFormatV1, SignerIdentity: OfficialSignatureKeyID,
	}
	entry.PackageURL = officialPackageBlobURL(commit, entry.ID, entry.Version, entry.BlobSHA256)
	market := officialMarketManifestV2{SchemaVersion: 2, Commit: commit, SDKABI: pluginsdk.PolicyABIV1 + "," + pluginsdk.RPCABIV1, Packages: []officialMarketPackageV2{entry}}
	data, err := yaml.Marshal(market)
	if err != nil {
		t.Fatal(err)
	}
	writeOwnerBytes(t, root, MarketManifestFile, data)
	provenance := officialMarketProvenanceV2{
		SchemaVersion: 2, RepositoryCommit: commit, MarketSHA256: digestBytes(data),
		SDKRepositoryCommit: strings.Repeat("2", 40), SDKDescriptorSHA256: strings.Repeat("a", 64),
		SDKABIs: []string{pluginsdk.PolicyABIV1, pluginsdk.RPCABIV1}, SignerIdentity: OfficialSignatureKeyID,
		Packages: []officialPackageProvenanceV2{{ID: entry.ID, Version: entry.Version, PackageSHA256: entry.PackageSHA256,
			PackageURL: entry.PackageURL, BlobSHA256: entry.BlobSHA256, BlobSize: entry.BlobSize, BlobFormat: entry.BlobFormat}},
	}
	writeOfficialProvenanceFixture(t, root, provenance, true)
	validator := NewValidator(ValidatorOptions{})
	validator.trustedSigners[OfficialSignatureKeyID] = ownerSigningKey().Public().(ed25519.PublicKey)
	return root, validator, provenance
}

func writeOfficialProvenanceFixture(t *testing.T, root string, provenance officialMarketProvenanceV2, sign bool) {
	t.Helper()
	data, err := json.Marshal(provenance)
	if err != nil {
		t.Fatal(err)
	}
	writeOwnerBytes(t, root, OfficialMarketProvenanceFile, data)
	if sign {
		digest := sha256.Sum256(data)
		signature, err := json.Marshal(pluginsdk.OfficialSignatureEnvelope{
			SchemaVersion: 1, Algorithm: "ed25519", Identity: OfficialSignatureKeyID, PayloadSHA256: digestBytes(data),
			Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(ownerSigningKey(), digest[:])),
		})
		if err != nil {
			t.Fatal(err)
		}
		writeOwnerBytes(t, root, OfficialMarketSignatureFile, signature)
	}
}
