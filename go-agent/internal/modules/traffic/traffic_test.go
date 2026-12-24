package traffic

import (
	"io"
	"testing"
)

func TestSessionProgressIndependentOfTrafficCollection(t *testing.T) {
	previous := Enabled()
	t.Cleanup(func() { SetEnabled(previous) })
	SetEnabled(false)
	r := NewL4RuleRecorder(1)
	defer r.Close()
	calls := 0
	r.OnTransfer(func() { calls++ })
	r.Add(0, 0)
	w := NewTrafficWriterFlushBelow(io.Discard, DirectionTX, r, 32*1024)
	w.recordCopied(1024 * 1024)
	r.Add(1, 0)
	if calls != 2 {
		t.Fatalf("progress calls=%d", calls)
	}
}
