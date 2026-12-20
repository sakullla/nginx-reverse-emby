//go:build windows

package hosttraffic

import (
	"fmt"
	"net"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	hostTrafficIphlpapi       = windows.NewLazySystemDLL("iphlpapi.dll")
	hostTrafficGetIfEntry2    = hostTrafficIphlpapi.NewProc("GetIfEntry2")
	hostTrafficKernel32       = windows.NewLazySystemDLL("kernel32.dll")
	hostTrafficGetTickCount64 = hostTrafficKernel32.NewProc("GetTickCount64")

	windowsBootIDOnce  sync.Once
	windowsBootIDCache string
)

func snapshotFromSystem(allowed []string) (Snapshot, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return Snapshot{}, fmt.Errorf("list network interfaces: %w", err)
	}
	metas := make([]windowsInterfaceMeta, 0, len(ifaces))
	for _, iface := range ifaces {
		metas = append(metas, windowsInterfaceMeta{
			Index: iface.Index,
			Name:  iface.Name,
			Flags: iface.Flags,
		})
	}
	return collectWindowsSnapshot(allowed, metas, readWindowsIfEntry2, windowsBootID()), nil
}

func readWindowsIfEntry2(index int) (windowsInterfaceCounters, error) {
	row := windows.MibIfRow2{InterfaceIndex: uint32(index)}
	r0, _, _ := hostTrafficGetIfEntry2.Call(uintptr(unsafe.Pointer(&row)))
	if r0 != 0 {
		return windowsInterfaceCounters{}, windows.Errno(r0)
	}
	return windowsInterfaceCounters{
		Type:    row.Type,
		RXBytes: row.InOctets,
		TXBytes: row.OutOctets,
	}, nil
}

func windowsBootID() string {
	windowsBootIDOnce.Do(func() {
		if err := hostTrafficGetTickCount64.Find(); err != nil {
			return
		}
		r0, _, _ := hostTrafficGetTickCount64.Call()
		windowsBootIDCache = formatWindowsBootID(time.Now().UTC(), uint64(r0))
	})
	return windowsBootIDCache
}
