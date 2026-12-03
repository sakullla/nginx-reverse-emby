//go:build !integration

package plugins

import (
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"go.yaml.in/yaml/v4"
)

const postQuantumTestSigner = "official-test-ml-dsa"

func TestFrozenOfficialMarketHistory(t *testing.T) {
	validator, err := NewValidator(ValidatorOptions{}).WithOfficialMarketTrust("", "")
	if err != nil {
		t.Fatal(err)
	}
	market, err := validator.ValidateMarket(filepath.Join("testdata", "official-market-frozen"), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(market.Manifest.Entries) != 7 || market.OfficialEvidence.SignerKeyID != OfficialSignatureKeyID ||
		market.OfficialEvidence.ProvenanceSHA256 != "c3b852f4b4d219d7b0e507b2ec0ced2eb2da3b65aff33f8b57be06ff8fbc1203" {
		t.Fatalf("unexpected frozen projection: %+v", market.OfficialEvidence)
	}
	for _, entry := range market.Manifest.Entries {
		if err := validator.ValidateOfficialEntry(entry); err != nil {
			t.Fatalf("%s: %v", entry.ID, err)
		}
		entry.BlobSHA256 = strings.Repeat("f", 64)
		if err := validator.ValidateOfficialEntry(entry); err == nil {
			t.Fatalf("changed blob for %s accepted", entry.ID)
		}
	}
	root, _, _ := newOfficialProvenanceFixture(t)
	if _, err := validator.ValidateMarket(root, true); err == nil {
		t.Fatal("non-frozen legacy market accepted")
	}
}

func TestOfficialMarketMLDSAProvenance(t *testing.T) {
	key, validator := postQuantumTestValidator(t)
	root, _, provenance := newOfficialProvenanceFixture(t)
	marketData, err := os.ReadFile(filepath.Join(root, MarketManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	var market officialMarketManifestV2
	if err := yaml.Unmarshal(marketData, &market); err != nil {
		t.Fatal(err)
	}
	market.Packages[0].SignerIdentity = postQuantumTestSigner
	provenance.SignerIdentity = postQuantumTestSigner
	data, err := os.ReadFile(filepath.Join("testdata", "official-market-frozen", MarketManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	var frozen officialMarketManifestV2
	if err := yaml.Unmarshal(data, &frozen); err != nil {
		t.Fatal(err)
	}
	// A modern market may still reference an exact frozen historical blob.
	legacy := frozen.Packages[0]
	market.Packages = append([]officialMarketPackageV2{legacy}, market.Packages...)
	provenance.Packages = append([]officialPackageProvenanceV2{{
		ID: legacy.ID, Version: legacy.Version, PackageURL: legacy.PackageURL, PackageSHA256: legacy.PackageSHA256,
		BlobSHA256: legacy.BlobSHA256, BlobSize: legacy.BlobSize, BlobFormat: legacy.BlobFormat,
	}}, provenance.Packages...)
	marketData, err = yaml.Marshal(market)
	if err != nil {
		t.Fatal(err)
	}
	provenance.MarketSHA256 = digestBytes(marketData)
	provenanceData, err := json.Marshal(provenance)
	if err != nil {
		t.Fatal(err)
	}
	writeOwnerBytes(t, root, MarketManifestFile, marketData)
	writeOwnerBytes(t, root, OfficialMarketProvenanceFile, provenanceData)
	digest := sha256.Sum256(provenanceData)
	signature := postQuantumTestSignature(t, key, pluginsdk.OfficialSignaturePurposeProvenance, digest)
	otherKey, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	writeOwnerBytes(t, root, OfficialMarketSignatureFile, signature)
	validated, err := validator.ValidateMarket(root, true)
	if err != nil || len(validated.Manifest.Entries) != 2 || validated.OfficialEvidence.SignerKeyID != postQuantumTestSigner {
		t.Fatalf("valid mixed market rejected: %+v, %v", validated.OfficialEvidence, err)
	}
	for _, test := range []struct {
		name      string
		data      []byte
		signature []byte
	}{
		{name: "wrong purpose", data: provenanceData, signature: postQuantumTestSignature(t, key, pluginsdk.OfficialSignaturePurposePackage, digest)},
		{name: "untrusted key", data: provenanceData, signature: postQuantumTestSignature(t, otherKey, pluginsdk.OfficialSignaturePurposeProvenance, digest)},
		{name: "changed source provenance", data: []byte(strings.Replace(string(provenanceData), strings.Repeat("a", 64), strings.Repeat("b", 64), 1)), signature: signature},
		{name: "duplicate envelope identity", data: provenanceData, signature: []byte(strings.Replace(string(signature), "{", `{"identity":"other-key",`, 1))},
		{name: "missing signature", data: provenanceData},
	} {
		t.Run(test.name, func(t *testing.T) {
			writeOwnerBytes(t, root, OfficialMarketProvenanceFile, test.data)
			if test.signature == nil {
				if err := os.Remove(filepath.Join(root, OfficialMarketSignatureFile)); err != nil {
					t.Fatal(err)
				}
			} else {
				writeOwnerBytes(t, root, OfficialMarketSignatureFile, test.signature)
			}
			if _, err := validator.ValidateMarket(root, true); err == nil {
				t.Fatal("invalid official provenance accepted")
			}
		})
	}
}

func TestOfficialMLDSAPackage(t *testing.T) {
	key, validator := postQuantumTestValidator(t)
	for _, test := range []struct {
		name     string
		id       string
		version  string
		wantCode string
	}{
		{name: "current", id: "official.waf", version: "1.0.0"},
		{name: "reused historical version", id: "webdav", version: "0.1.12", wantCode: "package_trust"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			manifest := strings.NewReplacer(
				"id: official.waf", "id: "+test.id, "version: 1.0.0", "version: "+test.version,
				"algorithm: ed25519", "algorithm: ml-dsa-65", "key_id: test-fixture", "key_id: "+postQuantumTestSigner,
				"file: package.sig", "file: signature.json",
			).Replace(validOwnerManifestYAML())
			writeOwnerFile(t, root, PackageManifestFile, manifest)
			writeOwnerFile(t, root, ConfigSchemaFile, `{"type":"object"}`)
			writeOwnerBytes(t, root, "artifacts/policy.wasm", ownerWASMArtifact())
			writeOwnerFile(t, root, "NOTICE", "isolated test fixture")
			writeOwnerFile(t, root, "sbom.spdx.json", "{}")
			records, _, err := collectOfficialPackageFilesV1(root, validator.options)
			if err != nil {
				t.Fatal(err)
			}
			for i := range records {
				records[i].Mode = "0644"
			}
			payloadSHA256 := digestOfficialFileRecordsV1(records)
			digest, err := parseOfficialSignatureDigest(payloadSHA256)
			if err != nil {
				t.Fatal(err)
			}
			fileManifest, err := json.Marshal(officialPackageFileManifestV1{SchemaVersion: 1, PayloadSHA256: payloadSHA256, Files: records})
			if err != nil {
				t.Fatal(err)
			}
			writeOwnerBytes(t, root, OfficialPackageFilesFile, fileManifest)
			writeOwnerBytes(t, root, OfficialPackageSignatureFile, postQuantumTestSignature(t, key, pluginsdk.OfficialSignaturePurposePackage, digest))
			complete, _, err := collectOfficialPackageFilesV1(root, validator.options)
			if err != nil {
				t.Fatal(err)
			}
			for i := range complete {
				complete[i].Mode = "0644"
			}
			expected := PackageExpectation{ID: test.id, Version: test.version, SHA256: digestOfficialFileRecordsV1(complete), SignatureKeyID: postQuantumTestSigner}
			_, err = validator.ValidatePackage(root, expected)
			if test.wantCode != "" {
				var validation *ValidationError
				if !errors.As(err, &validation) || validation.Code != test.wantCode {
					t.Fatalf("want %s, got %v", test.wantCode, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			writeOwnerFile(t, root, "NOTICE", "modified payload")
			if _, err := validator.ValidatePackage(root, expected); err == nil {
				t.Fatal("invalid package bytes accepted")
			}
			writeOwnerFile(t, root, "NOTICE", "isolated test fixture")
			if err := os.Remove(filepath.Join(root, OfficialPackageSignatureFile)); err != nil {
				t.Fatal(err)
			}
			if _, err := validator.ValidatePackage(root, expected); err == nil {
				t.Fatal("package accepted without the required signature")
			}
		})
	}
}

func postQuantumTestValidator(t *testing.T) (*mldsa.PrivateKey, *Validator) {
	t.Helper()
	key, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(key.Public().(*mldsa.PublicKey).Bytes())
	validator, err := NewValidator(ValidatorOptions{}).WithOfficialMarketTrust(postQuantumTestSigner, encoded)
	if err != nil {
		t.Fatal(err)
	}
	return key, validator
}

func postQuantumTestSignature(t *testing.T, key *mldsa.PrivateKey, purpose string, digest [32]byte) []byte {
	t.Helper()
	message, options, err := pluginsdk.OfficialSignatureV2Input(postQuantumTestSigner, purpose, digest)
	if err != nil {
		t.Fatal(err)
	}
	signature, err := key.Sign(nil, message, options)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := pluginsdk.NewOfficialSignatureV2(postQuantumTestSigner, purpose, digest, signature)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
