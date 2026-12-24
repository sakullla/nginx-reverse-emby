package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// The shipped systemd unit keeps the supervisor and every replacement in one
// cgroup. Only a solitary systemd main process can prove the previous service
// instance has gone away. Missing or ambiguous evidence leaves records intact.
func soleServiceProcess() bool {
	if runtime.GOOS != "linux" || os.Getppid() != 1 || os.Getenv("INVOCATION_ID") == "" {
		return false
	}
	current, err := os.ReadFile("/proc/self/cgroup")
	if err != nil || strings.TrimSpace(string(current)) != "0::/system.slice/nre-agent.service" {
		return false
	}
	const unit = "/sys/fs/cgroup/system.slice/nre-agent.service"
	processes, err := os.ReadFile(filepath.Join(unit, "cgroup.procs"))
	if err != nil || strings.TrimSpace(string(processes)) != strconv.Itoa(os.Getpid()) {
		return false
	}
	stats, err := os.ReadFile(filepath.Join(unit, "cgroup.stat"))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(stats), "\n") {
		if line == "nr_descendants 0" {
			return true
		}
	}
	return false
}
