package egress

import (
	"context"
	"errors"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/module"
)

func TestModuleStateDoesNotAdvanceWhenLaterModuleApplyFails(t *testing.T) {
	mod := NewModule(nil)
	previous := model.Snapshot{EgressProfiles: []model.EgressProfile{{
		ID:      61,
		Name:    "previous",
		Type:    "direct",
		Enabled: true,
	}}}
	if err := mod.Apply(context.Background(), module.ApplyRequest{Next: previous}); err != nil {
		t.Fatalf("initial Apply() error = %v", err)
	}

	registry := module.NewRegistry()
	mustRegister(t, registry, mod)
	mustRegister(t, registry, failingModule{name: "later"})

	next := model.Snapshot{EgressProfiles: []model.EgressProfile{{
		ID:      62,
		Name:    "next",
		Type:    "direct",
		Enabled: true,
	}}}
	if err := registry.Apply(context.Background(), previous, next); err == nil {
		t.Fatal("registry.Apply() error = nil, want later module failure")
	}

	previousID := 61
	profile, found, err := mod.Resolve(&previousID, "tcp")
	if err != nil {
		t.Fatalf("Resolve(previous) error = %v", err)
	}
	if !found || profile.ID != previousID {
		t.Fatalf("Resolve(previous) = %+v, %v; want profile %d", profile, found, previousID)
	}
	nextID := 62
	if _, _, err := mod.Resolve(&nextID, "tcp"); err == nil {
		t.Fatal("Resolve(next) error = nil, want state not advanced")
	}
}

func mustRegister(t *testing.T, registry *module.Registry, mod module.Module) {
	t.Helper()

	if err := registry.Register(mod); err != nil {
		t.Fatalf("Register(%s) error = %v", mod.Name(), err)
	}
}

type failingModule struct {
	name string
}

func (m failingModule) Name() string { return m.name }

func (m failingModule) Descriptor() module.ModuleDescriptor {
	return module.ModuleDescriptor{Name: m.name}
}

func (m failingModule) RegisterProviders(module.ProviderRegistry) error { return nil }

func (m failingModule) Capabilities(module.SnapshotView) []module.Capability { return nil }

func (m failingModule) Apply(context.Context, module.ApplyRequest) error {
	return errors.New("later module failed")
}

func (m failingModule) Stop(context.Context) error { return nil }
