//go:build !integration

package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/module"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/datasets"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func datasetPolicySnapshot(t *testing.T, revision int64, prefix string) model.Snapshot {
	t.Helper()
	data, _ := json.Marshal(datasets.CIDRDocument{Schema: datasets.CIDRSchema, Classifications: []datasets.CIDRClassification{{Name: "cn-44", Kind: sdk.DatasetClassificationRegion, DisplayName: "广东省", CIDRs: []string{prefix}}}})
	sum := sha256.Sum256(data)
	index, err := datasets.Compile(t.Context(), datasets.Input{Source: sdk.DatasetSource{ID: "regions", Name: "Region fixture", Format: sdk.DatasetFormatCIDR}, Revision: prefix, FetchedAt: "2026-09-05T00:00:00Z", ExpectedDigest: "sha256:" + hex.EncodeToString(sum[:]), Data: data}, datasets.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := index.MarshalBinary()
	digest := sha256.Sum256(encoded)
	sha := hex.EncodeToString(digest[:])
	path := filepath.Join(t.TempDir(), sha+".nredataset")
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	policy := testPolicy("shared", model.PolicyKindIP)
	return model.Snapshot{Revision: revision, PluginPolicies: []model.PluginPolicy{policy}, Datasets: []model.DatasetSnapshot{{Version: index.Version(), Artifact: model.DatasetArtifact{ID: "dataset-" + sha, Kind: model.DatasetArtifactKind, SHA256: sha, SizeBytes: int64(len(encoded)), LocalPath: path}, Bindings: []model.DatasetInstanceBinding{{InstanceID: policy.Stages[0].InstanceID, Classifications: []sdk.DatasetClassification{{Name: "cn-44", Kind: sdk.DatasetClassificationRegion}}}}}}}
}

func datasetPolicyAuthorization(generation string) sdk.PolicyHostCallAuthorization {
	return sdk.PolicyHostCallAuthorization{InstanceID: "shared-instance-ip", Generation: generation, EntryID: "entry-1", DeclaredScopes: []string{string(sdk.CapabilityDatasetQuery)}, GrantedScopes: []string{string(sdk.CapabilityDatasetQuery)}}
}

func datasetPolicyQuery(reference sdk.DatasetReference) sdk.DatasetQueryRequest {
	return sdk.DatasetQueryRequest{Reference: reference, Address: "192.0.2.1", Classifications: []sdk.DatasetClassification{{Name: "cn-44", Kind: sdk.DatasetClassificationRegion}}, Budget: sdk.DatasetQueryBudget{MaxDurationMicros: sdk.DatasetMaxQueryDurationMicros, MaxResponseBytes: 32768}}
}

func TestDatasetGenerationPublishesAtomicallyRetainsOldAndRevokesHandles(t *testing.T) {
	synctest.Test(t, testDatasetGenerationPublishesAtomicallyRetainsOldAndRevokesHandles)
}

func testDatasetGenerationPublishesAtomicallyRetainsOldAndRevokesHandles(t *testing.T) {
	registry := module.NewRegistry()
	owner := NewModule(&testGenerationFactory{}, nil)
	if err := registry.Register(owner); err != nil {
		t.Fatal(err)
	}
	first := datasetPolicySnapshot(t, 1, "192.0.2.0/24")
	firstContext, _ := module.NewGenerationContext(model.Snapshot{}, first)
	candidate, err := registry.PrepareGeneration(t.Context(), firstContext)
	if err != nil {
		t.Fatal(err)
	}
	if err := candidate.Ready(t.Context()); err != nil {
		t.Fatal(err)
	}
	view, _ := candidate.Publish()
	defer view.Destroy(t.Context())
	value, found := view.Resolve(ProviderDatasets)
	if !found {
		t.Fatal("dataset provider not in generation view")
	}
	provider := value.(*DatasetGeneration)
	auth := datasetPolicyAuthorization(view.ID())
	reference, err := provider.Open(auth, sdk.DatasetOpenRequest{SourceID: "regions", VersionDigest: first.Datasets[0].Version.Digest})
	if err != nil {
		t.Fatal(err)
	}
	response, err := provider.Query(t.Context(), auth, datasetPolicyQuery(reference))
	if err != nil || response.Status != sdk.DatasetQueryOK || len(response.Matches) != 1 || !response.Matches[0].Matched {
		t.Fatalf("actual index query: %+v %v", response, err)
	}
	failed := model.CloneDatasetSnapshots(first.Datasets)
	failed[0].Bindings[0].Classifications[0].Name = "missing"
	next := first
	next.Revision = 2
	next.Datasets = failed
	nextContext, _ := module.NewGenerationContext(first, next)
	if _, err := registry.PrepareGeneration(t.Context(), nextContext); err == nil {
		t.Fatal("disappeared bound category published")
	}
	if registry.ActiveGeneration() != view {
		t.Fatal("failed dataset candidate replaced old generation")
	}
	second := datasetPolicySnapshot(t, 2, "198.51.100.0/24")
	secondContext, _ := module.NewGenerationContext(first, second)
	prepared, err := registry.PrepareGeneration(t.Context(), secondContext)
	if err != nil {
		t.Fatal(err)
	}
	if err := prepared.Ready(t.Context()); err != nil {
		t.Fatal(err)
	}
	newView, oldView := prepared.Publish()
	defer newView.Destroy(t.Context())
	if oldView != view {
		t.Fatal("old dataset view lost before drain")
	}
	response, err = provider.Query(t.Context(), auth, datasetPolicyQuery(reference))
	if err != nil || response.Status != sdk.DatasetQueryOK || len(response.Matches) != 1 || !response.Matches[0].Matched {
		t.Fatalf("old session query failed: response=%+v err=%v", response, err)
	}
	value, _ = newView.Resolve(ProviderDatasets)
	nextProvider := value.(*DatasetGeneration)
	nextAuth := datasetPolicyAuthorization(newView.ID())
	nextRef, err := nextProvider.Open(nextAuth, sdk.DatasetOpenRequest{SourceID: "regions", VersionDigest: second.Datasets[0].Version.Digest})
	if err != nil {
		t.Fatal(err)
	}
	response, err = nextProvider.Query(t.Context(), nextAuth, datasetPolicyQuery(nextRef))
	if err != nil || response.Status != sdk.DatasetQueryOK || len(response.Matches) != 1 || response.Matches[0].Matched {
		t.Fatalf("new generation query failed: response=%+v err=%v", response, err)
	}
	if err := oldView.Destroy(t.Context()); err != nil {
		t.Fatal(err)
	}
	response, err = provider.Query(t.Context(), auth, datasetPolicyQuery(reference))
	if err != nil || response.Status != sdk.DatasetQueryStaleReference {
		t.Fatalf("destroyed generation remained usable: %+v %v", response, err)
	}
	if len(owner.datasetPool.values) != 1 {
		t.Fatal("retired index not released")
	}
	_ = newView.Destroy(t.Context())
	if owner.datasetPool.memory != 0 || len(owner.datasetPool.values) != 0 {
		t.Fatal("dataset index memory leaked after close")
	}
}
