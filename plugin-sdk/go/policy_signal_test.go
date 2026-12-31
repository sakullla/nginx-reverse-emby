package pluginsdk

import (
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

func TestPolicyStructuredSecurityEventsRoundtripAndCatalogBinding(t *testing.T) {
	events := []PolicySecurityEvent{
		{Code: PolicySecurityEventCodeWAFRuleMatch, Action: PolicySecurityEventActionDeny},
		{Code: PolicySecurityEventCodeIPRuleMatch, Action: PolicySecurityEventActionObserve, RuleIndex: 2, DatasetIndex: 1, ClassificationIndex: 31},
		{Code: PolicySecurityEventCodeIPCheckFailure, Action: PolicySecurityEventActionObserve, Reason: PolicySecurityEventReasonDatasetUnavailable},
		{Code: PolicySecurityEventCodeRoutingRuleMatch, Action: PolicySecurityEventActionUpstream, RuleIndex: 1, OutboundIndex: 2, DomainSource: PolicyDomainSourceTLSSNI},
		{Code: PolicySecurityEventCodeRoutingFailure, Action: PolicySecurityEventActionDeny, OutboundIndex: 2, Reason: PolicySecurityEventReasonUpstreamAuthentication},
	}
	for _, event := range events {
		if err := event.ValidateForCatalog(2, 1, 31, 2); err != nil {
			t.Fatal(err)
		}
		frame, err := MarshalPolicySecurityEvent(event, 4096)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := UnmarshalPolicySecurityEvent(frame, 4096)
		if err != nil || decoded != event {
			t.Fatalf("event roundtrip: %+v %v", decoded, err)
		}
		if _, err := UnmarshalPolicySecurityEvent(appendVarintField(frame, 1, uint64(event.Code)), 4096); err == nil {
			t.Fatal("duplicate event code accepted")
		}
	}
	if events[1].ValidateForCatalog(1, 1, 31, 2) == nil {
		t.Fatal("event resolved nonexistent rule")
	}
	for _, event := range []PolicySecurityEvent{
		{Code: PolicySecurityEventCodeIPCheckFailure, Action: PolicySecurityEventActionAllow, Reason: PolicySecurityEventReasonBudgetExceeded},
		{Code: PolicySecurityEventCodeIPCheckFailure, Action: PolicySecurityEventActionObserve},
		{Code: PolicySecurityEventCodeRoutingFailure, Action: PolicySecurityEventActionDirect, Reason: PolicySecurityEventReasonUpstreamUnavailable},
		{Code: PolicySecurityEventCodeRoutingRuleMatch, Action: PolicySecurityEventActionUpstream},
		{Code: PolicySecurityEventCodeIPRuleMatch, Action: PolicySecurityEventActionDeny, ClassificationIndex: 1},
		{Code: PolicySecurityEventCodeWAFRuleMatch, Action: PolicySecurityEventActionDeny, Reason: PolicySecurityEventReasonDataInvalid},
	} {
		if event.Validate() == nil {
			t.Fatalf("ambiguous security event accepted: %+v", event)
		}
	}
}

func appendVarintField(target []byte, number protowire.Number, value uint64) []byte {
	target = protowire.AppendTag(target, number, protowire.VarintType)
	return protowire.AppendVarint(target, value)
}
