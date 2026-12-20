package hostmetrics

import (
	"context"
	"net"
	"strings"
)

const windowsIfTypeSoftwareLoopback uint32 = 24

func resolveWindowsDiskPath(path string, getenv func(string) string) string {
	trimmed := strings.TrimSpace(path)
	if trimmed != "" && trimmed != "/" && trimmed != `\` {
		return trimmed
	}
	lookup := func(keys ...string) string {
		if getenv == nil {
			return ""
		}
		for _, key := range keys {
			if value := strings.TrimSpace(getenv(key)); value != "" {
				return value
			}
		}
		return ""
	}
	if dataDir := lookup("NRE_DATA_DIR"); len(dataDir) >= 2 && dataDir[1] == ':' && isASCIIAlpha(dataDir[0]) {
		return strings.ToUpper(dataDir[:2]) + `\`
	}
	if sysDrive := lookup("SystemDrive", "SYSTEMDRIVE"); sysDrive != "" {
		sysDrive = strings.TrimRight(sysDrive, `\/`)
		if sysDrive != "" {
			return sysDrive + `\`
		}
	}
	return `C:\`
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func collectWindowsNetworkCounters(
	ctx context.Context,
	interfaces []net.Interface,
	readEntry func(index int) (ifType uint32, rxBytes, txBytes uint64, err error),
) ([]networkCounter, error) {
	counters := make([]networkCounter, 0, len(interfaces))
	var lastErr error
	for _, networkInterface := range interfaces {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if networkInterface.Index <= 0 || networkInterface.Flags&net.FlagLoopback != 0 {
			continue
		}
		ifType, rxBytes, txBytes, err := readEntry(networkInterface.Index)
		if err != nil {
			lastErr = err
			continue
		}
		if ifType == windowsIfTypeSoftwareLoopback {
			continue
		}
		counters = append(counters, networkCounter{
			Name:      networkInterface.Name,
			BytesRecv: rxBytes,
			BytesSent: txBytes,
		})
	}
	if len(counters) == 0 && lastErr != nil {
		return nil, lastErr
	}
	return counters, nil
}
