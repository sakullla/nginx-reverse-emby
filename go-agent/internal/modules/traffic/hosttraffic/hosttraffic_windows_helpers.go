package hosttraffic

import (
	"fmt"
	"net"
	"strings"
	"time"
)

const windowsIfTypeSoftwareLoopback uint32 = 24

type windowsInterfaceMeta struct {
	Index int
	Name  string
	Flags net.Flags
}

type windowsInterfaceCounters struct {
	Type    uint32
	RXBytes uint64
	TXBytes uint64
}

func formatWindowsBootID(now time.Time, uptimeMS uint64) string {
	if now.IsZero() {
		return ""
	}
	bootTime := now.UTC().Add(-time.Duration(uptimeMS) * time.Millisecond)
	bucket := ((bootTime.Unix() + 5) / 10) * 10
	return fmt.Sprintf("windows-boot-%d", bucket)
}

func collectWindowsSnapshot(
	allowed []string,
	interfaces []windowsInterfaceMeta,
	readCounters func(index int) (windowsInterfaceCounters, error),
	bootID string,
) Snapshot {
	allowedSet := selectedInterfaceSet(allowed)
	snapshot := Snapshot{
		BootID:     bootID,
		Interfaces: map[string]Counters{},
	}
	for _, iface := range interfaces {
		name := strings.TrimSpace(iface.Name)
		if iface.Index <= 0 || name == "" {
			continue
		}
		if len(allowedSet) == 0 && iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if !shouldCollectInterface(name, allowedSet) {
			continue
		}
		entry, err := readCounters(iface.Index)
		if err != nil {
			// Skip transient or unsupported virtual adapters instead of
			// discarding the entire host traffic snapshot.
			continue
		}
		if len(allowedSet) == 0 && entry.Type == windowsIfTypeSoftwareLoopback {
			continue
		}
		counters := Counters{
			RXBytes: entry.RXBytes,
			TXBytes: entry.TXBytes,
		}
		snapshot.Interfaces[name] = counters
		snapshot.Total.RXBytes += counters.RXBytes
		snapshot.Total.TXBytes += counters.TXBytes
	}
	return snapshot
}
