package pluginsdk

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

func managedTestSecretReference() ScopedSecretReference {
	return ScopedSecretReference{InstanceID: "instance-a", ID: "upstream-1", Version: strings.Repeat("v", 32), Scope: "outbound-auth"}
}

func managedTestSecret(t *testing.T) *ManagedSecretMaterial {
	t.Helper()
	material, err := NewManagedSecretMaterial([]byte("sensitive-material"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(material.Close)
	return material
}

func TestManagedSecretRoundTripRotateAndRevoke(t *testing.T) {
	material := managedTestSecret(t)
	current := managedTestSecretReference()
	record := &ScopedSecretRecord{Reference: current, Active: true}
	client := managedTestClient(t, func(_ *http.Request, call HostRuntimeCall) HostRuntimeResponse {
		if call.Operation != HostRuntimeScopedSecret {
			t.Fatal("wrong operation")
		}
		request, err := DecodeScopedSecretRequest(call.Payload)
		if err != nil {
			t.Fatal(err)
		}
		defer request.Material.Close()
		if err := ValidateScopedSecretBinding(request, managedTestBinding(), record, []string{PermissionScopedSecretRead, PermissionScopedSecretWrite}, []string{"outbound-auth"}); err != nil {
			return HostRuntimeResponse{Error: &RuntimeError{Code: ErrorPermissionDenied, Message: "denied"}}
		}
		response := ScopedSecretResponse{Reference: record.Reference}
		switch request.Action {
		case ScopedSecretRead:
			response.Material = material
		case ScopedSecretRotate:
			response.Reference.Version = strings.Repeat("w", 32)
			record.Reference = response.Reference
		case ScopedSecretRevoke:
			record.Active = false
			response.Revoked = true
		}
		payload, err := EncodeScopedSecretResponse(request, response)
		if err != nil {
			t.Fatal(err)
		}
		return HostRuntimeResponse{Payload: payload}
	})
	request := ScopedSecretRequest{Action: ScopedSecretRead, Binding: managedTestBinding(), Reference: current}
	response, err := client.ScopedSecret(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Material.Close()
	if err := response.Material.WithBytes(func(value []byte) error {
		if string(value) != "sensitive-material" {
			t.Fatal("material was not delivered")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	request.Action, request.Material = ScopedSecretRotate, material
	rotated, err := client.ScopedSecret(t.Context(), request)
	if err != nil || rotated.Reference.Version == current.Version {
		t.Fatalf("rotate = %+v %v", rotated, err)
	}
	request.Action, request.Material = ScopedSecretRead, nil
	if _, err := client.ScopedSecret(t.Context(), request); err == nil {
		t.Fatal("old version delivered after rotate")
	}
	request.Reference = rotated.Reference
	request.Action = ScopedSecretRevoke
	if _, err := client.ScopedSecret(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	request.Action = ScopedSecretRead
	if _, err := client.ScopedSecret(t.Context(), request); err == nil {
		t.Fatal("revoked version delivered")
	}
}

func TestManagedSecretMaterialCannotLeakThroughFormattingOrState(t *testing.T) {
	material := managedTestSecret(t)
	request := ScopedSecretRequest{Action: ScopedSecretRotate, Binding: managedTestBinding(), Reference: managedTestSecretReference(), Material: material}
	for _, value := range []any{material, *material, request, map[string]any{"credential": material}} {
		for _, format := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x"} {
			printed := fmt.Sprintf(format, value)
			if strings.Contains(printed, "sensitive-material") || strings.Contains(printed, "115 101 110 115") {
				t.Fatal("secret leaked through formatting")
			}
		}
		if encoded, err := json.Marshal(value); err == nil {
			t.Fatalf("ordinary state serialization succeeded: %s", encoded)
		}
	}
	var logged bytes.Buffer
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("credential", "material", material)
	if strings.Contains(logged.String(), "sensitive-material") || !strings.Contains(logged.String(), "REDACTED") {
		t.Fatal("secret log was not redacted")
	}
	var borrowed []byte
	if err := material.WithBytes(func(value []byte) error { borrowed = value; return nil }); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(borrowed, make([]byte, len(borrowed))) {
		t.Fatal("callback bytes were not wiped")
	}
	copy := *material
	material.Close()
	if copy.WithBytes(func([]byte) error { t.Fatal("closed material accessible"); return nil }) == nil {
		t.Fatal("revoked material read succeeded")
	}
}
