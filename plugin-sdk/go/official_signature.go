package pluginsdk

import (
	"crypto/mldsa"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"regexp"
)

const (
	OfficialSignatureAlgorithmV2       = "ml-dsa-65"
	OfficialSignaturePurposePackage    = "package"
	OfficialSignaturePurposeProvenance = "provenance"
)

var officialSignerIdentity = regexp.MustCompile(`^[a-z][a-z0-9]*(?:[.-][a-z0-9]+)*$`)

// OfficialSignatureEnvelope describes the detached signature next to the
// package file records or the market provenance. Purpose is required in v2.
type OfficialSignatureEnvelope struct {
	SchemaVersion int    `json:"schema_version"`
	Algorithm     string `json:"algorithm"`
	Identity      string `json:"identity"`
	Purpose       string `json:"purpose,omitempty"`
	PayloadSHA256 string `json:"payload_sha256"`
	Signature     string `json:"signature"`
}

// OfficialSignatureV2Input returns the message and options to pass to the
// ML-DSA-65 signer. The message is the canonical ASCII identity, a zero byte,
// and the binary SHA-256. The context identifies the version and purpose.
func OfficialSignatureV2Input(identity, purpose string, digest [32]byte) ([]byte, *mldsa.Options, error) {
	if len(identity) > 190 || !officialSignerIdentity.MatchString(identity) {
		return nil, nil, errors.New("invalid official signature identity")
	}
	if purpose != OfficialSignaturePurposePackage && purpose != OfficialSignaturePurposeProvenance {
		return nil, nil, errors.New("invalid official signature purpose")
	}
	message := append([]byte(identity), 0)
	message = append(message, digest[:]...)
	return message, &mldsa.Options{Context: "nre-official-" + purpose + "-v2"}, nil
}

func NewOfficialSignatureV2(identity, purpose string, digest [32]byte, signature []byte) (OfficialSignatureEnvelope, error) {
	if _, _, err := OfficialSignatureV2Input(identity, purpose, digest); err != nil {
		return OfficialSignatureEnvelope{}, err
	}
	if len(signature) != mldsa.MLDSA65().SignatureSize() {
		return OfficialSignatureEnvelope{}, errors.New("invalid ML-DSA-65 signature size")
	}
	return OfficialSignatureEnvelope{
		SchemaVersion: 2,
		Algorithm:     OfficialSignatureAlgorithmV2,
		Identity:      identity,
		Purpose:       purpose,
		PayloadSHA256: hex.EncodeToString(digest[:]),
		Signature:     base64.StdEncoding.EncodeToString(signature),
	}, nil
}

func VerifyOfficialSignatureV2(envelope OfficialSignatureEnvelope, identity, purpose string, digest [32]byte, key *mldsa.PublicKey) error {
	if envelope.SchemaVersion != 2 || envelope.Algorithm != OfficialSignatureAlgorithmV2 ||
		envelope.Identity != identity || envelope.Purpose != purpose || envelope.PayloadSHA256 != hex.EncodeToString(digest[:]) {
		return errors.New("official signature version, algorithm, identity, purpose, or digest differs")
	}
	if key == nil || key.Parameters() != mldsa.MLDSA65() {
		return errors.New("official signature requires an ML-DSA-65 public key")
	}
	signature, err := base64.StdEncoding.Strict().DecodeString(envelope.Signature)
	if err != nil || len(signature) != mldsa.MLDSA65().SignatureSize() ||
		base64.StdEncoding.EncodeToString(signature) != envelope.Signature {
		return errors.New("invalid canonical ML-DSA-65 signature encoding")
	}
	message, options, err := OfficialSignatureV2Input(identity, purpose, digest)
	if err != nil {
		return err
	}
	return mldsa.Verify(key, message, signature, options)
}
