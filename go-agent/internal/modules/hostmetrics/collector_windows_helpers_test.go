package hostmetrics

import (
	"errors"
	"net"
	"testing"
)

func TestResolveWindowsDiskPath(t *testing.T) {
	tests := []struct {
		name string
		path string
		env  map[string]string
		want string
	}{
		{
			name: "root prefers NRE_DATA_DIR volume",
			path: "/",
			env: map[string]string{
				"NRE_DATA_DIR": `d:\nre-agent\data`,
				"SystemDrive":  "C:",
			},
			want: `D:\`,
		},
		{
			name: "root falls back to SystemDrive when NRE_DATA_DIR unset",
			path: "/",
			env: map[string]string{
				"SystemDrive": "E:",
			},
			want: `E:\`,
		},
		{
			name: "root falls back to C:\\ when env unset",
			path: "/",
			env:  map[string]string{},
			want: `C:\`,
		},
		{
			name: "explicit path preserved",
			path: `F:\custom`,
			env: map[string]string{
				"SystemDrive": "C:",
			},
			want: `F:\custom`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveWindowsDiskPath(tc.path, func(k string) string { return tc.env[k] })
			if got != tc.want {
				t.Fatalf("resolveWindowsDiskPath(%q) = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}

func TestCollectWindowsNetworkCountersSkipsLoopbackAndFailingAdapters(t *testing.T) {
	interfaces := []net.Interface{
		{Index: 1, Name: "Loopback Pseudo-Interface 1", Flags: net.FlagLoopback | net.FlagUp},
		{Index: 2, Name: "Ethernet", Flags: net.FlagUp},
		{Index: 3, Name: "BrokenVirtual", Flags: net.FlagUp},
		{Index: 4, Name: "SoftwareLoopback", Flags: net.FlagUp},
	}

	counters, err := collectWindowsNetworkCounters(t.Context(), interfaces, func(index int) (uint32, uint64, uint64, error) {
		switch index {
		case 2:
			return 6, 1234, 5678, nil
		case 3:
			return 0, 0, 0, errors.New("adapter read error")
		case 4:
			return windowsIfTypeSoftwareLoopback, 99, 99, nil
		default:
			t.Fatalf("unexpected query for index %d", index)
			return 0, 0, 0, nil
		}
	})
	if err != nil {
		t.Fatalf("collectWindowsNetworkCounters() error = %v", err)
	}
	if len(counters) != 1 || counters[0].Name != "Ethernet" || counters[0].BytesRecv != 1234 || counters[0].BytesSent != 5678 {
		t.Fatalf("counters = %+v", counters)
	}
}

func TestCollectWindowsNetworkCountersReturnsErrorWhenAllAdaptersFail(t *testing.T) {
	interfaces := []net.Interface{
		{Index: 2, Name: "BrokenOnly", Flags: net.FlagUp},
	}
	readErr := errors.New("GetIfEntry2 failed")
	_, err := collectWindowsNetworkCounters(t.Context(), interfaces, func(int) (uint32, uint64, uint64, error) {
		return 0, 0, 0, readErr
	})
	if !errors.Is(err, readErr) {
		t.Fatalf("error = %v, want %v", err, readErr)
	}
}
