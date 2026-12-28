package service

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// The join-time version label can survive an arbitrary number of hot
// restarts. Only use the full digest for a lock or an alignment decision.
func agentPackageDigestHex(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) != sha256.Size*2 {
		return ""
	}
	var decoded [sha256.Size]byte
	if _, err := hex.Decode(decoded[:], []byte(raw)); err != nil {
		return ""
	}
	return strings.ToLower(raw)
}

func validateAgentVersionChange(row storage.AgentRow, input UpdateAgentRequest) error {
	current := strings.TrimSpace(row.DesiredVersion)
	if expected := input.ExpectedDesiredVersion; expected != nil && strings.TrimSpace(*expected) != current {
		return fmt.Errorf("%w: node version policy changed, refresh before saving", ErrInvalidArgument)
	}
	desired := strings.TrimSpace(*input.DesiredVersion)
	if raw, hold := strings.CutPrefix(desired, "sha256:"); hold && desired != current {
		digest := agentPackageDigestHex(raw)
		if row.IsLocal || digest == "" || raw != digest || digest != agentPackageDigestHex(row.RuntimePackageSHA256) {
			return fmt.Errorf("%w: version lock must match the running remote agent package", ErrInvalidArgument)
		}
	}
	return nil
}

// Keep list, detail and streaming monitor projections in agreement. A digest
// lock suspends delivery even if an operator replaces the executable manually.
func agentPackageTarget(row storage.AgentRow, pkg *storage.VersionPackage) (string, string) {
	desired := strings.TrimSpace(row.DesiredVersion)
	var target string
	if raw, hold := strings.CutPrefix(desired, "sha256:"); hold {
		target = agentPackageDigestHex(raw)
	} else if pkg != nil {
		target = strings.TrimSpace(pkg.SHA256)
	}
	if target != "" && strings.EqualFold(strings.TrimSpace(row.RuntimePackageSHA256), target) {
		return target, "aligned"
	}
	if desired != "" && (target == "" || strings.HasPrefix(desired, "sha256:")) {
		return target, "unavailable"
	}
	if target != "" {
		return target, "pending"
	}
	return "", ""
}
