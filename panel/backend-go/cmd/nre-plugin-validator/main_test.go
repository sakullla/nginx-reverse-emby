//go:build !integration

package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/marketplace"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
)

func TestValidatorCLIRejectsConflictingSelectorsAndEncodesJSONFailures(t *testing.T) {
	t.Parallel()
	root := t.TempDir()

	var stdout, stderr bytes.Buffer
	if code := run([]string{"--official-lock", "lock.json", "--market", "market.yaml"}, &stdout, &stderr); code != 2 {
		t.Fatalf("conflict exit=%d stderr=%s", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--trusted-key", plugins.OfficialSignatureKeyID + "=AAAA"}, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), "official signature root cannot be overridden") {
		t.Fatalf("official-root override exit=%d stderr=%s", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--trusted-key", "not-a-key"}, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), "key-id=base64-public-key") {
		t.Fatalf("trusted-key syntax exit=%d stderr=%s", code, stderr.String())
	}

	for _, args := range [][]string{
		{"--root", root},
		{"--market", "not-market.yaml"},
		{"--official-lock", "missing-lock.json"},
	} {
		stdout.Reset()
		stderr.Reset()
		code := run(args, &stdout, &stderr)
		var output validationOutput
		if err := json.Unmarshal(stdout.Bytes(), &output); err != nil {
			t.Fatalf("run(%v) json=%q err=%v", args, stdout.String(), err)
		}
		if code != 1 || output.Valid || output.Error == "" {
			t.Fatalf("run(%v) exit=%d output=%+v stderr=%s", args, code, output, stderr.String())
		}
	}
}

func TestOfficialValidatorAcceptsOnlyFrozenLegacyCheckout(t *testing.T) {
	t.Setenv(marketplace.OfficialMarketLockPathEnv, "")
	root := filepath.Join("..", "..", "internal", "controlplane", "plugins", "testdata", "official-market-frozen")
	var stdout, stderr bytes.Buffer
	exit := run([]string{"--market", filepath.Join(root, "market.yaml")}, &stdout, &stderr)
	var output validationOutput
	if err := json.Unmarshal(stdout.Bytes(), &output); err != nil {
		t.Fatal(err)
	}
	if exit != 0 || !output.Valid || output.Packages != 7 {
		t.Fatalf("frozen market: exit=%d output=%+v stderr=%q", exit, output, stderr.String())
	}

	lock, err := marketplace.ReadOfficialMarketLock(filepath.Join("..", "..", "..", "..", "official-market.lock"))
	if err != nil {
		t.Fatal(err)
	}
	base := plugins.NewValidator(plugins.ValidatorOptions{})
	if _, err := marketplace.ValidateOfficialLockCheckout(lock, root, strings.Repeat("a", 40), base); err == nil {
		t.Fatal("signed legacy market accepted under an unfrozen checkout OID")
	}
	if _, err := marketplace.ValidateOfficialLockCheckout(lock, root, "80e13ff74d1473954120a66196db22e64f204a73", base); err != nil {
		t.Fatal(err)
	}
	lock.PostQuantumSigner = &marketplace.OfficialMarketSigner{KeyID: plugins.OfficialSignatureKeyID, PublicKey: "invalid"}
	if _, err := lock.Validator(base); err == nil {
		t.Fatal("invalid post-quantum trust was ignored")
	}
}
