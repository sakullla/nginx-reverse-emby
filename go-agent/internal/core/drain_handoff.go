package core

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

// A retiring process no longer owns generation-journal.json. Its only output
// is a per-predecessor receipt, keyed by both the protocol and runtime identity.
// The current owner may have advanced several times before reading it.
func drainReceiptName(agent string, old model.GenerationRecord) string {
	key, _ := json.Marshal([]any{agent, old.GenerationID, old.Revision, old.Lease.LeaseID,
		old.RuntimeGenerationID, old.RuntimeSnapshotHash, old.SnapshotDigest})
	return fmt.Sprintf("generation-drain-%x.json", sha256.Sum256(key))
}

// PublishDrainHandoff must exclude the transferred runtime even when the new
// worker has already retired its own copy of that same generation.
func (f *Filesystem) PublishDrainHandoff(snapshot model.GenerationDrainSnapshot, transferred string) error {
	journal, err := f.LoadGenerationJournal()
	if err != nil || journal.Active == nil {
		return err
	}
	if err := validateGenerationJournal(journal); err != nil {
		return err
	}
	var errs []error
	for _, old := range journal.Draining {
		if old.DrainResult != nil || old.GenerationID == "" || old.RuntimeGenerationID == "" ||
			old.RuntimeGenerationID == transferred || old.GenerationID == journal.Active.GenerationID {
			continue
		}
		status, terminal := completedRuntimeDrain(snapshot, true, old, *journal.Active)
		if !terminal || status.Revision != old.Revision || status.SessionCount != 0 || status.CleanupError != "" {
			continue
		}
		name := drainReceiptName(journal.AgentID, old)
		errs = append(errs, f.save(name, status))
	}
	return errors.Join(errs...)
}

func (f *Filesystem) readDrainHandoff(agent string, old model.GenerationRecord) (*model.GenerationDrainStatus, error) {
	var status model.GenerationDrainStatus
	if err := f.load(drainReceiptName(agent, old), &status); err != nil {
		return nil, err
	}
	if old.RuntimeGenerationID == "" || status.GenerationID != old.RuntimeGenerationID ||
		status.Revision != old.Revision || status.CompletedAt.IsZero() || status.SessionCount != 0 ||
		status.CleanupError != "" || (status.State != model.GenerationDrainStateDrained && status.State != model.GenerationDrainStateForced) {
		return nil, nil
	}
	status.GenerationID = old.GenerationID
	return &status, nil
}

func (f *Filesystem) forgetDrainHandoff(agent string, old model.GenerationRecord) error {
	err := os.Remove(filepath.Join(f.root, drainReceiptName(agent, old)))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
