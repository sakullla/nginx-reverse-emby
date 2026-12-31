package pluginsdk

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func datasetTestReference() DatasetReference {
	return DatasetReference{Handle: strings.Repeat("a", 43), InstanceID: "instance-a", Generation: "generation-1", SourceID: "community", VersionDigest: "sha256:" + strings.Repeat("1", 64)}
}

func datasetTestQuery() DatasetQueryRequest {
	yes := true
	return DatasetQueryRequest{
		Reference: datasetTestReference(), Domain: "api.example.com",
		Classifications: []DatasetClassification{{Name: "category-ai-!cn", Kind: DatasetClassificationDomain, Attributes: []DatasetAttribute{{Name: "cn", Boolean: &yes, Negate: true}}}},
		Budget:          DatasetQueryBudget{MaxDurationMicros: 1000, MaxResponseBytes: DatasetMaxQueryResponseBytes},
	}
}

func datasetTestVersion() DatasetVersion {
	digest := datasetTestReference().VersionDigest
	return DatasetVersion{
		SourceID: "community", Digest: digest, SourceURL: "https://datasets.example/revision/data",
		Revision: "commit-0123456789", FetchedAt: "2026-09-05T12:00:00Z", RawDigest: digest, IndexDigest: digest,
		Format: DatasetFormatCommunity, SemanticVersion: "v1", ClassificationCount: 4000, EntryCount: 500000, IndexBytes: 1 << 24,
		Coverage: DatasetAddressCoverage{IPv4: DatasetFamilyNone, IPv6: DatasetFamilyNone},
	}
}

func TestDatasetControlCatalogAndStatusValidation(t *testing.T) {
	version := datasetTestVersion()
	source := DatasetSource{ID: version.SourceID, Name: "Community categories", URL: version.SourceURL, Format: version.Format, RefreshIntervalSeconds: 86400}
	candidate := DatasetImportCandidate{Revision: version.Revision, ExpectedDigest: version.RawDigest, ArtifactDigest: version.RawDigest}
	requests := []DatasetControlRequest{
		{Action: DatasetControlPutSource, SourceID: source.ID, Source: &source},
		{Action: DatasetControlImport, SourceID: source.ID, Candidate: &candidate},
		{Action: DatasetControlRefresh, SourceID: source.ID},
		{Action: DatasetControlActivate, SourceID: source.ID, VersionDigest: version.Digest},
		{Action: DatasetControlRollback, SourceID: source.ID, VersionDigest: version.Digest},
		{Action: DatasetControlDeleteVersion, SourceID: source.ID, VersionDigest: version.Digest},
		{Action: DatasetControlDeleteSource, SourceID: source.ID},
	}
	for _, request := range requests {
		if err := request.Validate(); err != nil {
			t.Fatalf("control action %s: %v", request.Action, err)
		}
		wire, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		var decoded DatasetControlRequest
		if err := json.Unmarshal(wire, &decoded); err != nil || decoded.Validate() != nil || !reflect.DeepEqual(request, decoded) {
			t.Fatalf("control action did not roundtrip: %s", request.Action)
		}
	}
	for _, request := range []DatasetControlRequest{
		{Action: DatasetControlPutSource, SourceID: source.ID},
		{Action: DatasetControlImport, SourceID: source.ID},
		{Action: DatasetControlActivate, SourceID: source.ID},
		{Action: DatasetControlRefresh, SourceID: source.ID, Candidate: &candidate},
		{Action: DatasetControlDeleteSource, SourceID: source.ID, VersionDigest: version.Digest},
		{Action: DatasetControlDeleteVersion, SourceID: source.ID, Source: &source, VersionDigest: version.Digest},
		{Action: DatasetControlPutSource, SourceID: "other", Source: &source},
		{Action: "download-inline", SourceID: source.ID},
	} {
		if err := request.Validate(); err == nil {
			t.Fatalf("invalid control action accepted: %+v", request)
		}
	}
	for _, raw := range []string{"file:///etc/passwd", "https://user:password@example.com/data", "https:///missing-host", "https://example.com/data#fragment"} {
		bad := source
		bad.URL = raw
		if err := bad.Validate(); err == nil {
			t.Errorf("invalid source URL accepted: %q", raw)
		}
	}
	badCandidate := candidate
	badCandidate.URL = source.URL
	if err := badCandidate.Validate(); err == nil {
		t.Fatal("ambiguous artifact and remote import accepted")
	}
	badCandidate = candidate
	badCandidate.ExpectedDigest = "sha256:" + strings.Repeat("2", 64)
	if err := badCandidate.Validate(); err == nil {
		t.Fatal("import digest mismatch accepted")
	}
	if err := version.Validate(); err != nil {
		t.Fatal(err)
	}
	pageRequest := DatasetCatalogRequest{SourceID: source.ID, Limit: 1}
	page := DatasetCatalogResponse{SourceID: source.ID, Versions: []DatasetVersion{version}}
	if err := page.ValidateFor(pageRequest); err != nil {
		t.Fatal(err)
	}
	page.Versions = append(page.Versions, version)
	if err := page.ValidateFor(pageRequest); err == nil {
		t.Fatal("duplicate or oversized history accepted")
	}
	pageRequest.VersionDigest = version.Digest
	page = DatasetCatalogResponse{SourceID: source.ID, VersionDigest: version.Digest, Classifications: []DatasetCatalogEntry{{Classification: DatasetClassification{Name: "cn-44", Kind: DatasetClassificationRegion}, DisplayName: "广东省", EntryCount: 100, Coverage: DatasetAddressCoverage{IPv4: DatasetFamilyPartial, IPv6: DatasetFamilyNone}}}}
	if err := page.ValidateFor(pageRequest); err != nil {
		t.Fatal(err)
	}
	page.VersionDigest = "sha256:" + strings.Repeat("2", 64)
	if err := page.ValidateFor(pageRequest); err == nil {
		t.Fatal("catalog from another version accepted")
	}
	for _, phase := range []DatasetNodePhase{DatasetNodeApplied, DatasetNodeOffline, DatasetNodePreparing, DatasetNodeFailed} {
		status := DatasetStatusResponse{SourceID: source.ID, NodeID: "node-a", Desired: version.Digest, Applied: version.Digest, LastGood: version.Digest, Generation: "generation-1", Phase: phase}
		if phase != DatasetNodeApplied {
			status.Desired = "sha256:" + strings.Repeat("2", 64)
		}
		if phase == DatasetNodeFailed {
			status.Failure = DatasetFailureDigest
		}
		if err := status.Validate(); err != nil {
			t.Fatalf("node phase %s cannot retain last good: %v", phase, err)
		}
	}
	for _, status := range []DatasetStatusResponse{
		{SourceID: source.ID, NodeID: "node-a", Phase: DatasetNodeApplied, Desired: version.Digest},
		{SourceID: source.ID, NodeID: "node-a", Phase: DatasetNodeFailed},
		{SourceID: source.ID, NodeID: "node-a", Phase: DatasetNodeOffline, Applied: version.Digest},
		{SourceID: source.ID, NodeID: "node-a", Phase: DatasetNodeOffline, Failure: DatasetFailureDigest},
	} {
		if err := status.Validate(); err == nil {
			t.Fatalf("misleading dataset status accepted: %+v", status)
		}
	}
}
