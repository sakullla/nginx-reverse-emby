package datasets

import (
	"errors"
	"strings"
	"testing"

	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"google.golang.org/protobuf/encoding/protowire"
)

func testInput(format sdk.DatasetFormat, data []byte) Input {
	return Input{Source: sdk.DatasetSource{ID: "test-source", Name: "Test source", Format: format}, Revision: "fixed-revision", FetchedAt: "2026-09-05T00:00:00Z", ExpectedDigest: digest(data), Data: data}
}

func compileTest(t *testing.T, format sdk.DatasetFormat, data []byte) *Index {
	t.Helper()
	index, err := Compile(t.Context(), testInput(format, data), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	assertIndexCatalogRoundtrip(t, index)
	return index
}

func assertIndexCatalogRoundtrip(t *testing.T, index *Index) {
	t.Helper()
	encoded, err := index.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadIndex(t.Context(), encoded, Limits{})
	if err != nil {
		t.Fatalf("reload successful index: %v", err)
	}
	if loaded.Version() != index.Version() {
		t.Fatal("catalog validation changed immutable version")
	}
	for _, candidate := range []*Index{index, loaded} {
		historyRequest := sdk.DatasetCatalogRequest{SourceID: candidate.Version().SourceID, Limit: 1}
		history, err := candidate.Catalog(historyRequest)
		if err != nil {
			t.Fatal(err)
		}
		if err := history.ValidateFor(historyRequest); err != nil {
			t.Fatalf("successful index has invalid version catalog: %v", err)
		}
		request := sdk.DatasetCatalogRequest{SourceID: candidate.Version().SourceID, VersionDigest: candidate.Version().Digest, Limit: 1}
		count := 0
		for {
			page, err := candidate.Catalog(request)
			if err != nil {
				t.Fatalf("successful index has unavailable classification catalog: %v", err)
			}
			if err := page.ValidateFor(request); err != nil {
				t.Fatalf("successful index has invalid classification catalog: %v", err)
			}
			for _, entry := range page.Classifications {
				if err := entry.Validate(); err != nil {
					t.Fatal(err)
				}
			}
			count += len(page.Classifications)
			if count > candidate.Version().ClassificationCount {
				t.Fatal("catalog repeated classifications")
			}
			if page.NextCursor == "" {
				break
			}
			request.Cursor = page.NextCursor
		}
		if count != candidate.Version().ClassificationCount {
			t.Fatal("catalog omitted classifications")
		}
	}
}

func testQuery(index *Index, address, domain string, selectors ...sdk.DatasetClassification) sdk.DatasetQueryRequest {
	return sdk.DatasetQueryRequest{Reference: sdk.DatasetReference{Handle: strings.Repeat("a", 43), InstanceID: "instance-1", Generation: "generation-1", SourceID: index.Version().SourceID, VersionDigest: index.Version().Digest}, Address: address, Domain: domain, Classifications: selectors, Budget: sdk.DatasetQueryBudget{MaxDurationMicros: 2000, MaxResponseBytes: 32768}}
}

func fieldBytes(number protowire.Number, value []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(nil, number, protowire.BytesType), value)
}

func fieldNumber(number protowire.Number, value uint64) []byte {
	return protowire.AppendVarint(protowire.AppendTag(nil, number, protowire.VarintType), value)
}

func TestGeoIPInverseAndMalformedWire(t *testing.T) {
	cidr := append(fieldBytes(1, []byte{192, 0, 2, 0}), fieldNumber(2, 24)...)
	entry := append(fieldBytes(1, []byte("CN")), fieldBytes(2, cidr)...)
	entry = append(entry, fieldNumber(3, 1)...)
	index := compileTest(t, sdk.DatasetFormatGeoIP, fieldBytes(1, entry))
	for _, test := range []struct {
		address string
		matched bool
	}{{"192.0.2.1", false}, {"198.51.100.1", true}, {"2001:db8::1", true}} {
		response, err := index.Query(t.Context(), testQuery(index, test.address, "", sdk.DatasetClassification{Name: "cn", Kind: sdk.DatasetClassificationCountry}))
		if err != nil || response.Matches[0].Matched != test.matched {
			t.Fatalf("inverse %s: %+v %v", test.address, response, err)
		}
	}
	for _, data := range [][]byte{fieldBytes(1, append(entry, fieldNumber(3, 0)...)), fieldBytes(1, append(fieldBytes(1, []byte("cn")), fieldBytes(2, fieldBytes(1, []byte{1, 2, 3}))...)), {0x0a, 0xff}} {
		if _, err := Compile(t.Context(), testInput(sdk.DatasetFormatGeoIP, data), Limits{}); err == nil {
			t.Fatal("malformed GeoIP accepted")
		}
	}
	plain := compileTest(t, sdk.DatasetFormatGeoIP, fieldBytes(1, append(fieldBytes(1, []byte("cn")), fieldBytes(2, cidr)...)))
	response, err := plain.Query(t.Context(), testQuery(plain, "2001:db8::1", "", sdk.DatasetClassification{Name: "cn", Kind: sdk.DatasetClassificationCountry}))
	if err != nil || response.Matches[0].Matched || response.Matches[0].Coverage != sdk.DatasetCovered {
		t.Fatal("GeoIP missing family is not an ordinary empty set")
	}
	emptyInverse := compileTest(t, sdk.DatasetFormatGeoIP, fieldBytes(1, append(fieldBytes(1, []byte("empty-inverse")), fieldNumber(3, 1)...)))
	response, err = emptyInverse.Query(t.Context(), testQuery(emptyInverse, "2001:db8::1", "", sdk.DatasetClassification{Name: "empty-inverse", Kind: sdk.DatasetClassificationCIDR}))
	if err != nil || !response.Matches[0].Matched || response.Matches[0].Coverage != sdk.DatasetCovered {
		t.Fatal("empty-set complement lost match-all semantics")
	}
}

func TestCommunityDependencyFiltersAffiliationsAndBounds(t *testing.T) {
	files := map[string][]byte{"vendor": []byte("domain:cloud.example @cn\nfull:global.example @global &affiliated\nkeyword:global-keyword\n"), "category-ai-!cn": []byte("include:vendor @-cn\ninclude:affiliated\n")}
	rawDigest, _ := FilesDigest(files, Limits{})
	input := Input{Source: sdk.DatasetSource{ID: "test-source", Name: "Community", Format: sdk.DatasetFormatCommunity}, Revision: "fixed", FetchedAt: "2026-09-05T00:00:00Z", Files: files, ExpectedDigest: rawDigest}
	index, err := Compile(t.Context(), input, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	assertIndexCatalogRoundtrip(t, index)
	for domain, want := range map[string]bool{"cloud.example": false, "global.example": true, "global-keyword.example": true} {
		response, err := index.Query(t.Context(), testQuery(index, "", domain, sdk.DatasetClassification{Name: "category-ai-!cn", Kind: sdk.DatasetClassificationDomain}))
		if err != nil || response.Matches[0].Matched != want {
			t.Fatalf("include semantics %s: %+v %v", domain, response, err)
		}
	}
	input.Files = map[string][]byte{"a": []byte("include:b"), "b": []byte("include:a")}
	input.ExpectedDigest, _ = FilesDigest(input.Files, Limits{})
	if _, err := Compile(t.Context(), input, Limits{}); err == nil {
		t.Fatal("include cycle was accepted")
	}
	limits := DefaultLimits()
	limits.MaxEntries = 1
	input.Files = files
	input.ExpectedDigest = rawDigest
	if _, err := Compile(t.Context(), input, limits); err == nil {
		t.Fatal("over-budget includes accepted")
	}
	input.ExpectedDigest = "sha256:" + strings.Repeat("0", 64)
	_, err = Compile(t.Context(), input, Limits{})
	var failure *Error
	if !errors.As(err, &failure) || failure.Code != sdk.DatasetFailureDigest {
		t.Fatalf("digest failure: %v", err)
	}
}
