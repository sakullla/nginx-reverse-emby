package legacy_test

import (
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/legacy"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/legacy/legacytest"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestConvertToServicesReassignsDuplicateIDs(t *testing.T) {
	data := legacytest.New()
	l4 := data.L4Rules[0]
	l4.ID = legacytest.HTTPMultiBackend
	services, _, report := legacy.ConvertToServices(data.HTTPRules[:1], []storage.L4RuleRow{l4}, nil, data.RelayListeners)
	if len(services) != 2 || services[0].ID == services[1].ID {
		t.Fatalf("services = %+v", services)
	}
	if len(report.Reassigned) != 1 || report.Reassigned[0].SourceKind != "l4_rule" || report.Reassigned[0].ServiceID != services[1].ID {
		t.Fatalf("reassigned = %+v", report.Reassigned)
	}
}
