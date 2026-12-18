package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestWritePluginErrorSurfacesImmutableOfficialPackageConflict(t *testing.T) {
	rec := httptest.NewRecorder()
	writePluginError(rec, fmt.Errorf("%w: accelerator-sources 0.1.23", storage.ErrOfficialPackageImmutable))

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
	var payload struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	if !strings.Contains(payload.Message, "accelerator-sources 0.1.23") || !strings.Contains(payload.Message, "immutable publication") {
		t.Fatalf("message = %q, want immutable publication details", payload.Message)
	}
}
