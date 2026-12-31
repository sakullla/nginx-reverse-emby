package protoschema

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/plugin-sdk/go/internal/protogen"
)

func TestCanonicalDescriptorsMatchCheckedInIDL(t *testing.T) {
	sdkRoot := filepath.Join("..", "..")
	compiled, err := protogen.CompileDescriptorSet(context.Background(), sdkRoot)
	if err != nil {
		t.Fatal(err)
	}
	checkedIn, err := DescriptorSetBytes()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(compiled, checkedIn) {
		t.Fatal("checked-in descriptor set differs from canonical policy.proto/plugin.proto compilation")
	}
	digest := sha256.Sum256(checkedIn)
	if got := hex.EncodeToString(digest[:]); got != CanonicalDescriptorSetSHA256 {
		t.Fatalf("descriptor checksum = %s, want %s", got, CanonicalDescriptorSetSHA256)
	}
	generated, err := protogen.RenderGo(compiled)
	if err != nil {
		t.Fatal(err)
	}
	checkedSource, err := os.ReadFile("descriptors_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	normalizeNewlines := func(value []byte) []byte {
		return bytes.ReplaceAll(value, []byte("\r\n"), []byte("\n"))
	}
	if !bytes.Equal(normalizeNewlines(generated), normalizeNewlines(checkedSource)) {
		t.Fatal("descriptor generator output is not reproducible")
	}
}
