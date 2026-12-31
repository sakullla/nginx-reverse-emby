package hosttraffic

import (
	"errors"
	"net"
	"testing"
)

func TestCollectWindowsSnapshotSkipsLoopbackAndFailingAdapters(t *testing.T) {
	interfaces := []windowsInterfaceMeta{
		{Index: 1, Name: "Loopback Pseudo-Interface 1", Flags: net.FlagLoopback | net.FlagUp},
		{Index: 2, Name: "Ethernet", Flags: net.FlagUp},
		{Index: 3, Name: "Hyper-V Ghost Adapter", Flags: net.FlagUp},
		{Index: 4, Name: "Wi-Fi", Flags: net.FlagUp},
		{Index: 5, Name: "SoftwareLoopbackNoFlag", Flags: net.FlagUp},
	}

	readCounters := func(index int) (windowsInterfaceCounters, error) {
		switch index {
		case 2:
			return windowsInterfaceCounters{Type: 6, RXBytes: 1000, TXBytes: 2000}, nil
		case 3:
			return windowsInterfaceCounters{}, errors.New("adapter unavailable")
		case 4:
			return windowsInterfaceCounters{Type: 71, RXBytes: 300, TXBytes: 400}, nil
		case 5:
			return windowsInterfaceCounters{Type: windowsIfTypeSoftwareLoopback, RXBytes: 9999, TXBytes: 9999}, nil
		default:
			t.Fatalf("unexpected query for index %d", index)
			return windowsInterfaceCounters{}, nil
		}
	}

	snap := collectWindowsSnapshot(nil, interfaces, readCounters, "windows-boot-1700000000")
	if snap.BootID != "windows-boot-1700000000" {
		t.Fatalf("BootID = %q", snap.BootID)
	}
	if len(snap.Interfaces) != 2 {
		t.Fatalf("Interfaces = %+v, want 2 entries", snap.Interfaces)
	}
	if snap.Total.RXBytes != 1300 || snap.Total.TXBytes != 2400 {
		t.Fatalf("Total = %+v, want {1300 2400}", snap.Total)
	}
	if snap.Interfaces["Ethernet"] != (Counters{RXBytes: 1000, TXBytes: 2000}) {
		t.Fatalf("Ethernet counters = %+v", snap.Interfaces["Ethernet"])
	}
	if snap.Interfaces["Wi-Fi"] != (Counters{RXBytes: 300, TXBytes: 400}) {
		t.Fatalf("Wi-Fi counters = %+v", snap.Interfaces["Wi-Fi"])
	}

	// Explicit allowlist narrows to requested adapter.
	filtered := collectWindowsSnapshot([]string{"Ethernet"}, interfaces, readCounters, "windows-boot-1700000000")
	if len(filtered.Interfaces) != 1 || filtered.Total.RXBytes != 1000 || filtered.Total.TXBytes != 2000 {
		t.Fatalf("filtered snapshot = %+v", filtered)
	}
}
