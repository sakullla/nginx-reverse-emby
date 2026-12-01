package core

import (
	"context"
	"errors"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/module"
)

type cutoverTestModule struct {
	name                          string
	failRevision                  int64
	started, finalized, destroyed []int64
}

var errCutoverTest = errors.New("injected activation failure")

func (m *cutoverTestModule) Name() string { return m.name }
func (m *cutoverTestModule) Descriptor() module.ModuleDescriptor {
	return module.ModuleDescriptor{Name: m.name}
}
func (*cutoverTestModule) RegisterProviders(module.ProviderRegistry) error      { return nil }
func (*cutoverTestModule) Capabilities(module.SnapshotView) []module.Capability { return nil }
func (*cutoverTestModule) Apply(context.Context, module.ApplyRequest) error     { return nil }
func (*cutoverTestModule) Stop(context.Context) error                           { return nil }
func (m *cutoverTestModule) Prepare(_ context.Context, req module.ApplyRequest) (module.ModuleTransaction, error) {
	return &cutoverTestTransaction{owner: m, rev: req.Next.Revision}, nil
}

type cutoverTestTransaction struct {
	owner *cutoverTestModule
	rev   int64
}

func (*cutoverTestTransaction) Ready(context.Context) error { return nil }
func (*cutoverTestTransaction) Commit() error               { return nil }
func (*cutoverTestTransaction) Rollback() error             { return nil }
func (t *cutoverTestTransaction) Destroy(context.Context) error {
	t.owner.destroyed = append(t.owner.destroyed, t.rev)
	return nil
}
func (t *cutoverTestTransaction) ActivateGenerationPublication() error {
	t.owner.started = append(t.owner.started, t.rev)
	if t.owner.failRevision == t.rev {
		return errCutoverTest
	}
	return nil
}
func (t *cutoverTestTransaction) FinalizeGenerationPublication() {
	t.owner.finalized = append(t.owner.finalized, t.rev)
}

func TestGenerationManagerFailedCutoverPreservesAllActiveModules(t *testing.T) {
	r := module.NewRegistry()
	first := &cutoverTestModule{name: "a"}
	second := &cutoverTestModule{name: "b", failRevision: 2}
	if err := r.Register(first); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(second); err != nil {
		t.Fatal(err)
	}
	m := NewGenerationManager(r)
	defer m.Close(t.Context())
	before := model.Snapshot{Revision: 1}
	next := model.Snapshot{Revision: 2}
	initial, err := m.apply(t.Context(), model.Snapshot{}, before, 0, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.apply(t.Context(), before, next, 0, nil, "")
	if !errors.Is(err, errCutoverTest) {
		t.Fatalf("cutover failure: %v", err)
	}
	if m.ActiveGeneration() != initial.Active || len(m.RetiredGenerations()) != 0 {
		t.Fatal("failed generation became visible")
	}
	for _, owner := range []*cutoverTestModule{first, second} {
		if len(owner.started) != 2 || len(owner.finalized) != 1 || owner.finalized[0] != 1 || len(owner.destroyed) != 1 || owner.destroyed[0] != 2 {
			t.Fatalf("%s started=%v finalized=%v destroyed=%v", owner.name, owner.started, owner.finalized, owner.destroyed)
		}
	}
	second.failRevision = 0
	recovered, err := m.apply(t.Context(), before, next, 0, nil, "")
	if err != nil || recovered.Previous != initial.Active || recovered.Active == nil || recovered.Active.Revision() != 2 {
		t.Fatalf("retry %+v, %v", recovered, err)
	}
}
