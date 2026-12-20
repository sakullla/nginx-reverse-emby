package main

import (
	"os"
	"runtime/debug"
	"strconv"
	"strings"
)

const (
	defaultControlPlaneGOGC        = 50
	minAutoControlPlaneMemoryLimit = 128 << 20
	maxAutoControlPlaneMemoryLimit = 512 << 20
	unlimitedCgroupMemoryThreshold = 1 << 50
)

// configureRuntimeMemoryTuning applies conservative Go GC defaults when the
// operator has not explicitly set GOGC or GOMEMLIMIT. This prevents pure-Go
// SQLite + embedded agent workloads from ballooning RSS on 1-2 GiB VPS hosts.
func configureRuntimeMemoryTuning() {
	if strings.TrimSpace(os.Getenv("GOGC")) == "" {
		debug.SetGCPercent(defaultControlPlaneGOGC)
	}
	if strings.TrimSpace(os.Getenv("GOMEMLIMIT")) == "" {
		if limit := detectDefaultMemoryLimit(); limit > 0 {
			debug.SetMemoryLimit(limit)
		}
	}
}

func detectDefaultMemoryLimit() int64 {
	if cgroupLimit, ok := readCgroupMemoryLimit(); ok && cgroupLimit > 0 {
		// Leave headroom for OS page cache and sandboxed plugin subprocesses.
		return clampMemoryLimit(cgroupLimit * 65 / 100)
	}
	if hostTotal, ok := readLinuxMemTotal(); ok && hostTotal > 0 {
		return clampMemoryLimit(hostTotal * 35 / 100)
	}
	return 0
}

func clampMemoryLimit(bytes int64) int64 {
	if bytes < minAutoControlPlaneMemoryLimit {
		return minAutoControlPlaneMemoryLimit
	}
	if bytes > maxAutoControlPlaneMemoryLimit {
		return maxAutoControlPlaneMemoryLimit
	}
	return bytes
}

func readCgroupMemoryLimit() (int64, bool) {
	for _, path := range []string{
		"/sys/fs/cgroup/memory.max",
		"/sys/fs/cgroup/memory/memory.limit_in_bytes",
	} {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		text := strings.TrimSpace(string(raw))
		if text == "" || strings.EqualFold(text, "max") {
			continue
		}
		parsed, err := strconv.ParseInt(text, 10, 64)
		if err != nil || parsed <= 0 || parsed >= unlimitedCgroupMemoryThreshold {
			continue
		}
		return parsed, true
	}
	return 0, false
}

func readLinuxMemTotal() (int64, bool) {
	raw, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "MemTotal:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0, false
		}
		kb, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || kb <= 0 {
			return 0, false
		}
		return kb * 1024, true
	}
	return 0, false
}
