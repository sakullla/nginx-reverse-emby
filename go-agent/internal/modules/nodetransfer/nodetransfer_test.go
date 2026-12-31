package nodetransfer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// instanceWorkspace models the real layout the sandbox is bound to:
// <root>/<instanceID>/<appID>/... under the plugin resource root.
func instanceWorkspace(t *testing.T, root, appID string) string {
	t.Helper()
	dir := filepath.Join(root, "inst-1", appID, "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func waitForState(t *testing.T, service *Service, transferID, wantState string) (string, int64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, state, bytes, lastError, err := service.Status(transferID)
		if err != nil {
			t.Fatalf("status %s: %v", transferID, err)
		}
		if state == wantState {
			return lastError, bytes
		}
		if state == StateFailed {
			t.Fatalf("transfer %s failed: %s", transferID, lastError)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("transfer %s never reached %s", transferID, wantState)
	return "", 0
}

func TestServiceSendReceiveRoundTripStoresVerifiedArtifact(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(instanceWorkspace(t, root, "srcapp"), "app-20261022.tar.zst")
	content := []byte("backup artifact bytes")
	if err := os.WriteFile(source, content, 0o600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(content)
	service, err := NewService(Config{WorkspaceRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	address, err := service.OpenSend(context.Background(), "nt-send-1", "inst-1", "srcapp", "app-20261022.tar.zst")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.StartReceive("nt-recv-1", "inst-1", "dstapp", "app-20261022.tar.zst", address, int64(len(content)), hex.EncodeToString(digest[:])); err != nil {
		t.Fatal(err)
	}
	waitForState(t, service, "nt-recv-1", StateCompleted)
	waitForState(t, service, "nt-send-1", StateCompleted)
	stored, err := os.ReadFile(filepath.Join(root, "inst-1", "dstapp", "backups", "app-20261022.tar.zst"))
	if err != nil {
		t.Fatalf("stored artifact missing: %v", err)
	}
	if string(stored) != string(content) {
		t.Fatal("stored artifact content differs")
	}
	remaining, err := filepath.Glob(filepath.Join(root, "inst-1", "dstapp", "backups", "*.incoming-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 0 {
		t.Fatalf("part files left behind after rename: %q", remaining)
	}
}
