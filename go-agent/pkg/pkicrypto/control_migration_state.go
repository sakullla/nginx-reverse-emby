package pkicrypto

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	agentControlMigrationFile = ".agent-control-migration.json"
	agentControlMigrationLock = ".agent-control-migration.lock"
	maxAgentMigrationBytes    = 16 << 10
)

// AgentControlMigrationState records the tunnel an Agent authenticated and
// selected. The strict policy itself lives in the common transport floor.
type AgentControlMigrationState struct {
	Version          int    `json:"version"`
	BaseURL          string `json:"base_url"`
	DomainID         string `json:"pki_domain_id"`
	Epoch            int64  `json:"pki_epoch"`
	SecurityRevision int64  `json:"security_revision"`
	SignerGeneration int64  `json:"signer_generation"`
	AgentID          string `json:"agent_id"`
	OperationID      string `json:"operation_id"`
	Carrier          string `json:"carrier"`
}

func LoadAgentControlMigration(dataRoot string) (AgentControlMigrationState, bool, error) {
	return loadAgentControlMigration(dataRoot, nil)
}

// RestoreAgentControlMigration confirms the selected route's publication before
// startup uses it. A prior process may have published the file and lost power
// or exited before directory synchronization completed.
func RestoreAgentControlMigration(dataRoot string) (AgentControlMigrationState, bool, error) {
	return loadAgentControlMigration(dataRoot, syncTransportDirectory)
}

func loadAgentControlMigration(dataRoot string, confirm func(string) error) (AgentControlMigrationState, bool, error) {
	// Reading an uninitialized root does not create local state. Once a
	// selection exists, hold the lock while opening and reading the record.
	if _, err := os.Lstat(filepath.Join(dataRoot, agentControlMigrationFile)); errors.Is(err, fs.ErrNotExist) {
		return AgentControlMigrationState{}, false, nil
	} else if err != nil {
		return AgentControlMigrationState{}, false, fmt.Errorf("read Agent control migration state: %w", err)
	}
	release, err := lockAgentControlMigration(dataRoot)
	if err != nil {
		return AgentControlMigrationState{}, false, err
	}
	defer release()
	state, found, err := readAgentControlMigration(dataRoot)
	if err != nil || !found || confirm == nil {
		return state, found, err
	}
	if err := confirm(dataRoot); err != nil {
		return AgentControlMigrationState{}, false, fmt.Errorf("confirm Agent control migration state: %w", err)
	}
	return state, true, nil
}

func readAgentControlMigration(dataRoot string) (AgentControlMigrationState, bool, error) {
	var state AgentControlMigrationState
	path := filepath.Join(dataRoot, agentControlMigrationFile)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return state, false, nil
	}
	if err != nil {
		return state, false, fmt.Errorf("read Agent control migration state: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > maxAgentMigrationBytes {
		return state, false, errors.New("invalid Agent control migration state file")
	}
	file, err := os.Open(path)
	if err != nil {
		return state, false, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return state, false, err
	}
	if !os.SameFile(info, opened) {
		return state, false, errors.New("Agent control migration state changed while opening")
	}
	decoder := json.NewDecoder(io.LimitReader(file, maxAgentMigrationBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&state); err != nil {
		return AgentControlMigrationState{}, false, fmt.Errorf("decode Agent control migration state: %w", err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return AgentControlMigrationState{}, false, errors.New("trailing data in Agent control migration state")
	}
	normalized, err := normalizeAgentControlBaseURL(state.BaseURL)
	if err != nil || normalized != state.BaseURL || state.Version != ControlMigrationVersion ||
		state.Carrier != ControlMigrationCarrierPOST ||
		!validControlMigrationID(state.AgentID) || !validControlMigrationID(state.DomainID) ||
		!validControlMigrationID(state.OperationID) || state.Epoch <= 0 ||
		state.SecurityRevision < 0 || state.SignerGeneration <= 0 {
		return AgentControlMigrationState{}, false, errors.New("invalid Agent control migration state")
	}
	return state, true, nil
}

// MatchesEndpoint checks that a selected tunnel belongs to the configured
// Agent and its original control address, including any path prefix.
func (s AgentControlMigrationState) MatchesEndpoint(agentID, baseURL string) bool {
	normalized, err := normalizeAgentControlBaseURL(baseURL)
	return err == nil && s.AgentID == agentID && s.BaseURL == normalized
}

// PersistAgentControlMigration selects a tunnel after the caller authenticates
// its inner TLS connection. Further offers can advance the operation for the
// selected endpoint. Within an epoch only the adopted operation can advance.
func PersistAgentControlMigration(dataRoot, baseURL string, verified VerifiedControlMigration) error {
	notice := verified.Notice()
	if notice.Phase != ControlMigrationOffer || !time.Now().Before(notice.ExpiresAt) {
		return errors.New("a current verified control migration offer is required")
	}
	if dataRoot == "" {
		return errors.New("Agent control migration requires a data directory")
	}
	normalized, err := normalizeAgentControlBaseURL(baseURL)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dataRoot, 0700); err != nil {
		return err
	}
	release, err := lockAgentControlMigration(dataRoot)
	if err != nil {
		return err
	}
	defer release()
	if !time.Now().Before(notice.ExpiresAt) {
		return errors.New("control migration offer expired before adoption")
	}
	state := AgentControlMigrationState{
		Version: notice.Version, BaseURL: normalized, DomainID: notice.DomainID, Epoch: notice.Epoch,
		SecurityRevision: notice.SecurityRevision, SignerGeneration: notice.SignerGeneration,
		AgentID: notice.AgentID, OperationID: notice.OperationID, Carrier: notice.Carrier,
	}
	current, found, err := readAgentControlMigration(dataRoot)
	if err != nil {
		return err
	}
	if found {
		if current.AgentID != state.AgentID || current.BaseURL != state.BaseURL || current.DomainID != state.DomainID ||
			current.Carrier != state.Carrier || state.Epoch < current.Epoch ||
			(state.Epoch == current.Epoch && (state.OperationID != current.OperationID ||
				state.SecurityRevision < current.SecurityRevision || state.SignerGeneration < current.SignerGeneration)) {
			return errors.New("Agent control migration conflicts with the persisted tunnel")
		}
		if current == state {
			return syncTransportDirectory(dataRoot)
		}
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return publishTransportFile(dataRoot, agentControlMigrationFile, data, found)
}

func lockAgentControlMigration(dataRoot string) (func(), error) {
	// The lock stays at a stable path while the state file is replaced. The
	// operating system releases the lock if a process exits during an update.
	file, err := os.OpenFile(filepath.Join(dataRoot, agentControlMigrationLock), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf("open Agent control migration lock: %w", err)
	}
	unlock, err := lockTransportFile(file)
	if err != nil {
		return nil, fmt.Errorf("lock Agent control migration: %w", errors.Join(err, file.Close()))
	}
	return func() {
		unlock()
		_ = file.Close()
	}, nil
}

func normalizeAgentControlBaseURL(address string) (string, error) {
	raw := strings.TrimRight(strings.TrimSpace(address), "/")
	endpoint, err := url.Parse(raw)
	if err != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") ||
		endpoint.Hostname() == "" || endpoint.User != nil || endpoint.ForceQuery ||
		endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return "", errors.New("Agent control migration requires an HTTP or HTTPS base URL")
	}
	return endpoint.String(), nil
}
