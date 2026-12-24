package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/core"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/hotrestart"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

const hotRestartDrainTimeout = 10 * time.Minute

var errLegacyGenerationJournal = errors.New("durable generation is not ready for hot restart: legacy generation journal is empty")

func (a *App) hotRestartReplacement(activationCtx context.Context, binary string, argv, env []string) error {
	if a == nil || a.store == nil {
		return errors.New("hot restart app store is required")
	}
	if a.hotRestartStart == nil {
		return errors.New("hot restart supervisor is required")
	}
	identity, drainTimeout, err := a.hotRestartLaunchState()
	if err != nil {
		if errors.Is(err, errLegacyGenerationJournal) && a.coldRestart != nil {
			if restartErr := a.coldRestart(binary, argv, env); restartErr != nil {
				return errors.Join(err, fmt.Errorf("replace legacy agent process: %w", restartErr))
			}
			return core.ErrRestartRequested
		}
		return err
	}
	if drainTimeout > 0 {
		a.hotRestartDrainTimeout = drainTimeout
	}
	if activationCtx == nil {
		activationCtx = context.Background()
	}
	process, err := a.hotRestartStart(activationCtx, hotrestart.Launch{
		Binary: binary, Argv: argv, Env: env, Identity: identity,
		AuthorityJournal: filepath.Join(a.cfg.DataDir, "hot-restart", "authority.json"),
		Stdout:           os.Stdout, Stderr: os.Stderr,
	})
	if err != nil {
		return fmt.Errorf("start hot restart child: %w", err)
	}
	abort := func(stageErr error) error {
		return errors.Join(stageErr, process.Abort())
	}
	if err := process.Activate(activationCtx); err != nil {
		return abort(fmt.Errorf("activate hot restart child: %w", err))
	}
	if err := process.TransferAuthority(activationCtx); err != nil {
		return abort(fmt.Errorf("transfer hot restart authority: %w", err))
	}
	// Authority transfer makes the child the only control-plane owner. Stop
	// this process's TaskClient before waiting for data-plane drain; otherwise
	// old and new workers replace each other's authenticated task session for
	// the entire drain window.
	a.stopTaskClient()
	// Plugin-managed listeners are process-local, unlike inherited HTTP/L4
	// listeners. Release them before waiting for established sessions to drain
	// so the authoritative child can bind its own listeners.
	if a.rpcHost != nil {
		a.rpcHost.RetireForReplacement()
	}
	ctx := a.hotRestartContext()
	if a.hotRestartDrain != nil {
		if err := a.hotRestartDrain(ctx, identity); err != nil && !errors.Is(err, context.Canceled) {
			// Authority is already durable and the child is serving new traffic.
			// A retired-parent cleanup error must not terminate that replacement.
			log.Printf("[agent] hot restart retired parent drain ended with error: %v", err)
		}
	}
	if a.hotRestartChild {
		return core.ErrRestartRequested
	}

	// The service manager tracks this original process. Keep it as the sole
	// stable supervisor while every authoritative hot-restart child remains a
	// replaceable worker. Intermediate children exit after their own handoff,
	// preventing parent/child/grandchild chains from accumulating.
	journalPath := filepath.Join(a.cfg.DataDir, "hot-restart", "authority.json")
	supervise := a.hotRestartSupervise
	if supervise == nil {
		supervise = a.superviseHotRestartLineage
	}
	wait := func() {
		if superviseErr := supervise(ctx, process, journalPath, identity); superviseErr != nil && !errors.Is(superviseErr, context.Canceled) {
			log.Printf("[agent] hot restart authority lineage ended: %v", superviseErr)
		}
	}
	if handoff, ok := activationCtx.Value(supervisorHandoffKey{}).(*supervisorHandoff); ok {
		handoff.wait = wait
	} else {
		// Standalone activation has no outer Run frame. Closing the package
		// coordinator inside its own callback would deadlock.
		if err := a.closeDataPlaneRuntimes(); err != nil {
			log.Printf("[agent] hot restart retired parent cleanup ended with error: %v", err)
		}
		wait()
	}
	return core.ErrRestartRequested
}

type supervisorHandoffKey struct{}
type supervisorHandoff struct{ wait func() }

// The task client is stopped and Close joined package activation and shut down
// all modules. Drop their remaining roots before the one-time heap scavenging.
func (a *App) releaseRetiredRuntime() {
	a.syncMu.Lock()
	a.restartRequested.Store(true)
	a.runCtxMu.Lock()
	a.runtime = nil
	a.runCtxMu.Unlock()
	a.taskClient = nil
	a.syncClient = nil
	a.updater = nil
	a.rpcGeneration = nil
	a.diagnosticModule = nil
	a.certReports = nil
	a.ddns = nil
	a.hostMetricsReports = nil
	a.trafficReports = nil
	a.syncMu.Unlock()
	debug.FreeOSMemory()
}

func (a *App) hotRestartLaunchIdentity() (hotrestart.Identity, error) {
	identity, _, err := a.hotRestartLaunchState()
	return identity, err
}

func (a *App) hotRestartLaunchState() (hotrestart.Identity, time.Duration, error) {
	desired, err := a.store.LoadDesiredSnapshot()
	if err != nil {
		return hotrestart.Identity{}, 0, err
	}
	store, ok := a.store.(hotRestartJournalStore)
	if !ok {
		return hotrestart.Identity{}, 0, errors.New("store does not expose the generation journal required for hot restart")
	}
	journal, err := store.LoadGenerationJournal()
	if err != nil {
		return hotrestart.Identity{}, 0, err
	}
	record := matchingHotRestartRecord(journal, desired.Revision)
	if record == nil {
		if desired.Revision == 0 {
			runtimeDigest, err := hotRestartSnapshotDigest(desired)
			if err != nil {
				return hotrestart.Identity{}, 0, err
			}
			return a.bootstrapHotRestartLaunchState(runtimeDigest)
		}
		if legacyGenerationJournalIsEmpty(journal) {
			return hotrestart.Identity{}, 0, errLegacyGenerationJournal
		}
		if restored, ok := a.restoreHotRestartDesiredFromActive(journal, desired.Revision); ok {
			record = restored
		} else {
			return hotrestart.Identity{}, 0, errors.New("durable generation is not ready for hot restart")
		}
	}
	if strings.TrimSpace(record.SnapshotDigest) == "" || strings.TrimSpace(record.RuntimeSnapshotHash) == "" {
		return hotrestart.Identity{}, 0, errors.New("durable generation identity is incomplete for hot restart")
	}
	generationID := strings.TrimSpace(record.RuntimeGenerationID)
	if generationID == "" {
		return hotrestart.Identity{}, 0, errors.New("durable generation identity is required for hot restart")
	}
	drainTimeout := time.Duration(record.Lease.DrainTimeoutSeconds) * time.Second
	return hotrestart.Identity{
		Revision: record.Revision, SnapshotDigest: record.SnapshotDigest,
		GenerationID: generationID, LeaseID: record.Lease.LeaseID,
	}, drainTimeout, nil
}

func (a *App) restoreHotRestartDesiredFromActive(journal model.GenerationJournal, desiredRevision int64) (*model.GenerationRecord, bool) {
	if a == nil || a.store == nil || journal.Candidate == nil || journal.Active == nil {
		return nil, false
	}
	if journal.Candidate.Phase != model.GenerationPhaseFailed || journal.Candidate.Revision != desiredRevision {
		return nil, false
	}
	if journal.Active.Phase != model.GenerationPhaseActive || strings.TrimSpace(journal.Active.Lease.LeaseID) == "" {
		return nil, false
	}
	applied, err := a.store.LoadAppliedSnapshot()
	if err != nil || applied.Revision != journal.Active.Revision {
		return nil, false
	}
	if err := a.store.SaveDesiredSnapshot(applied); err != nil {
		return nil, false
	}
	return journal.Active, true
}

func legacyGenerationJournalIsEmpty(journal model.GenerationJournal) bool {
	return journal.Version == 0 && strings.TrimSpace(journal.AgentID) == "" && journal.Active == nil &&
		journal.Candidate == nil && journal.LastKnownGood == nil && len(journal.Draining) == 0
}

func (a *App) bootstrapHotRestartLaunchState(runtimeDigest string) (hotrestart.Identity, time.Duration, error) {
	if a == nil || a.runtime == nil {
		return hotrestart.Identity{}, 0, errors.New("bootstrap hot restart runtime is required")
	}
	active, managed := a.runtime.ActiveGenerationIdentity()
	if !managed || active.ID == "" || active.Revision != 0 ||
		!strings.EqualFold(strings.TrimSpace(active.SnapshotHash), strings.TrimSpace(runtimeDigest)) {
		return hotrestart.Identity{}, 0, errors.New("bootstrap runtime generation does not match the durable desired snapshot")
	}
	return hotrestart.Identity{
		Revision:       0,
		SnapshotDigest: active.SnapshotHash,
		GenerationID:   active.ID,
		LeaseID:        bootstrapHotRestartLeaseID(active.SnapshotHash),
	}, hotRestartDrainTimeout, nil
}

func bootstrapHotRestartLeaseID(snapshotDigest string) string {
	digest := strings.ToLower(strings.TrimSpace(snapshotDigest))
	if len(digest) > 16 {
		digest = digest[:16]
	}
	return "bootstrap-" + digest
}

func matchingHotRestartRecord(journal model.GenerationJournal, revision int64) *model.GenerationRecord {
	for _, candidate := range []*model.GenerationRecord{journal.Candidate, journal.Active} {
		if candidate == nil || candidate.Revision != revision || strings.TrimSpace(candidate.Lease.LeaseID) == "" {
			continue
		}
		if candidate == journal.Candidate && candidate.Phase == model.GenerationPhaseStarted {
			return candidate
		}
		if candidate == journal.Active && candidate.Phase == model.GenerationPhaseActive {
			return candidate
		}
	}
	return nil
}

func hotRestartSnapshotDigest(snapshot Snapshot) (string, error) {
	payload, err := json.Marshal(snapshot)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

func (a *App) setRunContext(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	a.runCtxMu.Lock()
	a.runCtx = ctx
	a.runCtxMu.Unlock()
}

func (a *App) hotRestartContext() context.Context {
	a.runCtxMu.RLock()
	ctx := a.runCtx
	a.runCtxMu.RUnlock()
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func (a *App) drainHotRestartParent(ctx context.Context, identity hotrestart.Identity) error {
	if a.generations == nil || a.generations.DrainController() == nil {
		return nil
	}
	controller := a.generations.DrainController()
	activeID := controller.Snapshot().ActiveGenerationID
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	drainTimeout := a.hotRestartDrainTimeout
	if drainTimeout <= 0 {
		drainTimeout = hotRestartDrainTimeout
	}
	if activeID != "" {
		if err := controller.RetireActive(ctx, activeID, drainTimeout); err != nil {
			return fmt.Errorf("retire hot restart parent generation %s: %w", activeID, err)
		}
	}
	transferred := identity.GenerationID
	if transferred == "" {
		transferred = activeID
	}
	published := make(map[string]bool)
	for {
		// A config cutover may have left an older view with live requests.
		// Retiring the latest view alone must not close that view underneath it.
		pending := false
		var cleanupErr error
		var handoff model.GenerationDrainSnapshot
		snapshot := controller.Snapshot()
		for _, status := range snapshot.Generations {
			switch status.State {
			case model.GenerationDrainStateCleanupFailed:
				cleanupErr = fmt.Errorf("generation %s cleanup failed: %s", status.GenerationID, status.CleanupError)
				continue
			case model.GenerationDrainStateDrained, model.GenerationDrainStateForced:
				if !status.CompletedAt.IsZero() {
					if status.GenerationID != transferred && !published[status.GenerationID] {
						handoff.Generations = append(handoff.Generations, status)
					}
					continue
				}
			}
			// A zero session count alone does not prove asynchronous cleanup.
			pending = true
		}
		if fs, ok := a.store.(*core.Filesystem); ok && len(handoff.Generations) != 0 {
			if err := fs.PublishDrainHandoff(handoff, transferred); err != nil {
				cleanupErr = errors.Join(cleanupErr, err)
			} else {
				for _, status := range handoff.Generations {
					published[status.GenerationID] = true
				}
			}
		}
		if !pending {
			return cleanupErr
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
