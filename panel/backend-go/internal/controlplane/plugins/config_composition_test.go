//go:build !integration

package plugins

import (
	"encoding/json"
	"testing"
)

func TestConfigLocalDefinitionsAndExclusiveAlternatives(t *testing.T) {
	t.Parallel()
	const raw = `{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://example.test/config","type":"object","additionalProperties":false,"required":["selector"],"properties":{"selector":{"$ref":"#/$defs/selector"}},"$defs":{"selector":{"oneOf":[{"type":"object","additionalProperties":false,"required":["kind","value"],"properties":{"kind":{"const":"ip"},"value":{"type":"string","maxLength":64}}},{"type":"object","additionalProperties":false,"required":["kind","id"],"properties":{"kind":{"const":"classification"},"id":{"$ref":"#/$defs/id"}}}]},"id":{"type":"string","pattern":"^[a-z]+$"}}}`
	root := newSignedWASMPackage(t, "")
	writeOwnerFile(t, root, ConfigSchemaFile, raw)
	refreshOwnerPackage(t, root)
	validated, err := newOwnerValidator().ValidatePackage(root, PackageExpectation{})
	if err != nil {
		t.Fatal(err)
	}
	for _, valid := range []string{`{"selector":{"kind":"ip","value":"192.0.2.1"}}`, `{"selector":{"kind":"classification","id":"cn"}}`} {
		if err := ValidateConfig(validated.ConfigSchema, json.RawMessage(valid)); err != nil {
			t.Fatalf("valid config %s: %v", valid, err)
		}
	}
	for _, invalid := range []string{`{}`, `{"selector":{"kind":"other","value":"x"}}`, `{"selector":{"kind":"classification","id":"!"}}`, `{"selector":{"kind":"ip","value":"x","id":"cn"}}`} {
		if err := ValidateConfig(validated.ConfigSchema, json.RawMessage(invalid)); err == nil {
			t.Fatalf("accepted invalid config %s", invalid)
		}
	}
}
