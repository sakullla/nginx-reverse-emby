package observability

import (
	"testing"
	"time"
)

func TestDefaultAccessLogConfigUses3DayDefaultAndEnvOverrides(t *testing.T) {
	t.Setenv("NRE_ACCESS_LOG_ENABLED", "")
	t.Setenv("NRE_ACCESS_LOG_RETENTION_DAYS", "")
	t.Setenv("NRE_LOG_RETENTION_DAYS", "")
	t.Setenv("NRE_ACCESS_LOG_MAX_SIZE", "")
	t.Setenv("NRE_ACCESS_LOG_MAX_SIZE_MB", "")
	t.Setenv("NRE_LOG_MAX_SIZE", "")
	t.Setenv("NRE_LOG_MAX_SIZE_MB", "")
	t.Setenv("NRE_ACCESS_LOG_MIN_FREE_MB", "")
	t.Setenv("NRE_LOG_MIN_FREE_MB", "")

	cfg := DefaultAccessLogConfig("/tmp/access.jsonl")
	if cfg.Retention != 3*24*time.Hour {
		t.Fatalf("default retention = %s, want 72h (3 days)", cfg.Retention)
	}
	if cfg.MaxTotalBytes != 16<<20 {
		t.Fatalf("default max total = %d, want 16MiB", cfg.MaxTotalBytes)
	}
	if cfg.MaxFileBytes != 4<<20 {
		t.Fatalf("default max file = %d, want 4MiB", cfg.MaxFileBytes)
	}

	// Global low-disk overrides: 2 days + 4 MiB cap scales per-file rotation cleanly.
	t.Setenv("NRE_LOG_RETENTION_DAYS", "2")
	t.Setenv("NRE_LOG_MAX_SIZE_MB", "4")
	t.Setenv("NRE_LOG_MIN_FREE_MB", "32")
	lowDisk := DefaultAccessLogConfig("/tmp/access.jsonl")
	if lowDisk.Retention != 2*24*time.Hour {
		t.Fatalf("low-disk retention = %s, want 48h", lowDisk.Retention)
	}
	if lowDisk.MaxTotalBytes != 4<<20 {
		t.Fatalf("low-disk max total = %d, want 4MiB", lowDisk.MaxTotalBytes)
	}
	if lowDisk.MaxFileBytes != 1<<20 {
		t.Fatalf("low-disk max file = %d, want 1MiB", lowDisk.MaxFileBytes)
	}
	if lowDisk.MinFreeBytes != 32<<20 {
		t.Fatalf("low-disk min free = %d, want 32MiB", lowDisk.MinFreeBytes)
	}

	// Access-log-specific overrides take precedence and accept human size suffixes.
	t.Setenv("NRE_ACCESS_LOG_RETENTION_DAYS", "5")
	t.Setenv("NRE_ACCESS_LOG_MAX_SIZE", "512k")
	custom := DefaultAccessLogConfig("/tmp/access.jsonl")
	if custom.Retention != 5*24*time.Hour {
		t.Fatalf("custom retention = %s, want 120h", custom.Retention)
	}
	if custom.MaxTotalBytes != 512<<10 {
		t.Fatalf("custom max total = %d, want 512KiB", custom.MaxTotalBytes)
	}
	if custom.MaxFileBytes != 256<<10 {
		t.Fatalf("custom max file = %d, want 256KiB", custom.MaxFileBytes)
	}
}
