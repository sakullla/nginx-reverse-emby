package pkicrypto

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

const strictControlTransportFile = ".strict-control-transport"

// ReadTransportFloor returns the persisted lower bound for control transport.
// No startup setting or remote message may decrease this local bound.
func ReadTransportFloor(dataRoot string) (TransportMode, error) {
	info, err := os.Lstat(filepath.Join(dataRoot, strictControlTransportFile))
	if errors.Is(err, fs.ErrNotExist) {
		return TransportCompat, nil
	}
	if err != nil {
		return "", fmt.Errorf("read control transport policy: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("invalid persisted strict control transport policy")
	}
	return TransportStrict, nil
}

// EnforceTransportFloor records the first strict startup in the local data
// root. A subsequent startup with a missing or weaker setting fails closed.
func EnforceTransportFloor(dataRoot string, mode TransportMode) error {
	floor, err := ReadTransportFloor(dataRoot)
	if err != nil {
		return err
	}
	if floor == TransportStrict {
		if mode != TransportStrict {
			return errors.New("persisted control transport policy requires strict mode")
		}
		return syncTransportDirectory(dataRoot)
	}
	if mode != TransportStrict {
		return nil
	}
	if err := publishTransportFile(dataRoot, strictControlTransportFile, nil, false); errors.Is(err, fs.ErrExist) {
		return EnforceTransportFloor(dataRoot, mode)
	} else if err != nil {
		return fmt.Errorf("persist strict control transport policy: %w", err)
	}
	return nil
}

// TransportPolicy is the process-local view of the durable strict floor.
// Construct it before serving requests and share it with the transport
// consumers that must react to a live promotion.
type TransportPolicy struct {
	dataRoot string
	mu       sync.Mutex
	strict   atomic.Bool
}

// NewTransportPolicy may resume strict mode from disk for an automatic
// deployment. Manual configurations retain the explicit startup mode check.
func NewTransportPolicy(dataRoot string, configured TransportMode, resumePersisted bool) (*TransportPolicy, error) {
	if dataRoot == "" {
		return nil, errors.New("control transport policy requires a data directory")
	}
	mode, err := ParseTransportMode(string(configured))
	if err != nil {
		return nil, err
	}
	if resumePersisted {
		floor, err := ReadTransportFloor(dataRoot)
		if err != nil {
			return nil, err
		}
		if floor == TransportStrict {
			mode = TransportStrict
		}
	}
	if err := EnforceTransportFloor(dataRoot, mode); err != nil {
		return nil, err
	}
	policy := &TransportPolicy{dataRoot: dataRoot}
	policy.strict.Store(mode == TransportStrict)
	return policy, nil
}

// NewCommittedStrictTransportPolicy restores a control-plane floor from
// its authoritative database commit. The local marker is retried separately.
func NewCommittedStrictTransportPolicy(dataRoot string) (*TransportPolicy, error) {
	if dataRoot == "" {
		return nil, errors.New("control transport policy requires a data directory")
	}
	policy := &TransportPolicy{dataRoot: dataRoot}
	policy.strict.Store(true)
	return policy, nil
}

func (p *TransportPolicy) Mode() TransportMode {
	if p.strict.Load() {
		return TransportStrict
	}
	return TransportCompat
}

// PromoteStrict applies a locally authorized commit. A control plane calls
// this after its own durable rollout gate; an Agent uses ApplyAgentStrict.
func (p *TransportPolicy) PromoteStrict() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	err := EnforceTransportFloor(p.dataRoot, TransportStrict)
	if err == nil {
		p.strict.Store(true)
	} else if floor, readErr := ReadTransportFloor(p.dataRoot); readErr == nil && floor == TransportStrict {
		// Directory sync can fail after publishing the file. Respect the
		// visible floor and report the error so the owner can retry durability.
		p.strict.Store(true)
	}
	return err
}

// PromoteCommittedStrict enforces an already durable control-plane decision
// even when writing its supplementary local restart marker needs retrying.
func (p *TransportPolicy) PromoteCommittedStrict() error {
	p.strict.Store(true)
	return p.PromoteStrict()
}

// ApplyAgentStrict must be called for notices received over the authenticated
// control tunnel. It checks the locally adopted carrier before publishing the
// common strict marker used by both manual and automatic startup.
func (p *TransportPolicy) ApplyAgentStrict(verified VerifiedControlMigration) error {
	notice := verified.Notice()
	if notice.Phase != ControlMigrationStrict || !time.Now().Before(notice.ExpiresAt) {
		return errors.New("a current verified strict control migration notice is required")
	}
	release, err := lockAgentControlMigration(p.dataRoot)
	if err != nil {
		return err
	}
	defer release()
	if !time.Now().Before(notice.ExpiresAt) {
		return errors.New("strict control migration notice expired before activation")
	}
	state, found, err := readAgentControlMigration(p.dataRoot)
	if err != nil {
		return err
	}
	if !found || state.AgentID != notice.AgentID || state.DomainID != notice.DomainID ||
		state.Carrier != notice.Carrier || notice.Epoch != state.Epoch || notice.OperationID != state.OperationID ||
		notice.SecurityRevision < state.SecurityRevision || notice.SignerGeneration < state.SignerGeneration {
		return errors.New("strict control migration does not match the adopted Agent tunnel")
	}
	return p.PromoteStrict()
}

func publishTransportFile(dataRoot, name string, data []byte, replace bool) error {
	if err := os.MkdirAll(dataRoot, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dataRoot, ".control-transport-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		return errors.Join(err, file.Close())
	}
	if err := errors.Join(file.Sync(), file.Close()); err != nil {
		return err
	}
	if err := commitTransportFile(file.Name(), filepath.Join(dataRoot, name), replace); err != nil {
		return err
	}
	return syncTransportDirectory(dataRoot)
}
