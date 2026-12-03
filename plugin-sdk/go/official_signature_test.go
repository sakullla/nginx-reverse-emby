package pluginsdk

import (
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"
)

func TestOfficialSignatureV2Interoperability(t *testing.T) {
	data, err := os.ReadFile("testdata/official-signature-v2.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors struct {
		PublicKey  string                      `json:"public_key"`
		Signatures []OfficialSignatureEnvelope `json:"signatures"`
	}
	if err := json.Unmarshal(data, &vectors); err != nil {
		t.Fatal(err)
	}
	encodedKey, err := base64.StdEncoding.Strict().DecodeString(vectors.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	key, err := mldsa.NewPublicKey(mldsa.MLDSA65(), encodedKey)
	if err != nil {
		t.Fatal(err)
	}
	if len(vectors.Signatures) != 2 {
		t.Fatal("the vector must contain package and provenance signatures")
	}
	digest := sha256.Sum256([]byte("nre official signature verification vector"))
	for i, purpose := range []string{OfficialSignaturePurposePackage, OfficialSignaturePurposeProvenance} {
		t.Run(purpose, func(t *testing.T) {
			vector := vectors.Signatures[i]
			if err := VerifyOfficialSignatureV2(vector, "official-test-vector", purpose, digest, key); err != nil {
				t.Fatal(err)
			}
			relabelledPurpose := vector
			relabelledPurpose.Purpose = vectors.Signatures[1-i].Purpose
			if VerifyOfficialSignatureV2(relabelledPurpose, vector.Identity, relabelledPurpose.Purpose, digest, key) == nil {
				t.Fatal("a signature verified after changing its purpose")
			}
			relabelledIdentity := vector
			relabelledIdentity.Identity = "other-official-key"
			if VerifyOfficialSignatureV2(relabelledIdentity, relabelledIdentity.Identity, purpose, digest, key) == nil {
				t.Fatal("a signature verified after changing its key identity")
			}
			nonCanonical := vector
			nonCanonical.Signature += "\n"
			if VerifyOfficialSignatureV2(nonCanonical, vector.Identity, purpose, digest, key) == nil {
				t.Fatal("non-canonical base64 signature accepted")
			}
		})
	}
}
