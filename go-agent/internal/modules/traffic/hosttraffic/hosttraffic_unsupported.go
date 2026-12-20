//go:build !linux && !windows

package hosttraffic

func snapshotFromSystem([]string) (Snapshot, error) {
	return Snapshot{}, nil
}
