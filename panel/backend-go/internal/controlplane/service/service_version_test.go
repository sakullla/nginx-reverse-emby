package service

import (
	"context"
	"errors"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestServiceVersionActionPreviewTokens(t *testing.T) {
	t.Parallel()
	h := newServiceCenterHarness(t)
	ctx := context.Background()
	id := h.create(webInput("edge-a", "", "http://action.example", "http://127.0.0.1:9000")).Service.ID
	h.applyAll()
	name := "edited"
	disabled, enabled := false, true
	for _, patch := range []ServicePatch{{Name: &name}, {Enabled: &disabled}, {Enabled: &enabled}} {
		preview, err := h.svc.PreviewAction(ctx, id, "patch", patch)
		if err != nil || preview.PlanToken == "" {
			t.Fatalf("patch preview: %+v %v", preview, err)
		}
		input := serviceInputFromService(h.stored(id))
		if patch.Name != nil {
			input.Name = name
		} else {
			input.Enabled = patch.Enabled
		}
		full, err := h.svc.Preview(ctx, &id, input)
		if err != nil || full.PlanToken != preview.PlanToken {
			t.Fatalf("different full and partial previews: %+v %+v %v", full, preview, err)
		}
		if _, err := h.svc.Patch(WithServicePlanToken(ctx, "incorrect"), id, patch); !errors.Is(err, ErrServicePlanConflict) {
			t.Fatalf("bad patch token: %v", err)
		}
		if _, err := h.svc.Patch(WithServicePlanToken(ctx, full.PlanToken), id, patch); err != nil {
			t.Fatal(err)
		}
		h.applyAll()
	}
	for _, action := range []string{"cutover/cancel", "cutover/complete"} {
		h.moveEntry(id, "edge-b", storage.ServiceCutoverParallel)
		h.applyAll()
		preview, err := h.svc.PreviewAction(ctx, id, action, ServicePatch{})
		if err != nil || preview.PlanToken == "" {
			t.Fatalf("cutover preview: %+v %v", preview, err)
		}
		write := h.svc.CancelCutover
		if action == "cutover/complete" {
			write = h.svc.CompleteCutover
		}
		if _, err := write(WithServicePlanToken(ctx, "wrong"), id); !errors.Is(err, ErrServicePlanConflict) {
			t.Fatalf("bad cutover token: %v", err)
		}
		if _, err := write(WithServicePlanToken(ctx, preview.PlanToken), id); err != nil {
			t.Fatal(err)
		}
		h.applyAll()
	}
}
