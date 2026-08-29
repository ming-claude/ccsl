//go:build darwin

package cmd

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	vmStatTimeout   = 300 * time.Millisecond
	vmStatWaitDelay = 100 * time.Millisecond
)

// fetchMemoryPct runs vm_stat and returns the memory usage percentage string.
// Returns "" when the figure cannot be established, which renders nothing.
func fetchMemoryPct(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, vmStatTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "vm_stat")
	// Cancelling the context signals vm_stat but does not close the pipe Wait
	// is reading, so without WaitDelay the timeout above bounds nothing.
	cmd.WaitDelay = vmStatWaitDelay

	out, err := cmd.Output()
	if err != nil {
		return ""
	}

	pct, ok := usedPct(parseVMStat(string(out)))
	if !ok {
		return ""
	}
	return fmt.Sprintf("%.0f%%", pct)
}

// usedPct is the share of physical memory that is spoken for: anonymous pages
// (a process's dirty working set, which can only be reclaimed by compressing
// or swapping it out), pages the kernel has wired, and the compressor's own
// footprint. Everything else — free pages, clean file cache, speculative
// read-ahead — is handed to the next allocation on demand.
//
// The page counts below partition physical memory, so their sum stands in for
// the machine's RAM and no second lookup is needed for the denominator.
func usedPct(stats map[string]int64) (float64, bool) {
	free := stats["Pages free"]
	active := stats["Pages active"]
	inactive := stats["Pages inactive"]
	speculative := stats["Pages speculative"]
	throttled := stats["Pages throttled"]
	wired := stats["Pages wired down"]
	compressor := stats["Pages occupied by compressor"]
	anonymous := stats["Anonymous pages"]

	total := free + active + inactive + speculative + throttled + wired + compressor
	if total <= 0 {
		return 0, false
	}

	used := anonymous + wired + compressor
	return float64(used) / float64(total) * 100, true
}

// parseVMStat parses vm_stat output into a map of name → page count.
func parseVMStat(output string) map[string]int64 {
	stats := make(map[string]int64)
	for _, line := range strings.Split(output, "\n") {
		idx := strings.LastIndex(line, ":")
		if idx < 0 {
			continue
		}
		name := strings.TrimSpace(line[:idx])
		valStr := strings.TrimSpace(line[idx+1:])
		valStr = strings.TrimSuffix(valStr, ".")
		val, err := strconv.ParseInt(valStr, 10, 64)
		if err != nil {
			continue
		}
		stats[name] = val
	}
	return stats
}
