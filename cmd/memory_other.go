//go:build !darwin

package cmd

import "context"

// fetchMemoryPct has no portable source outside darwin; the memory segment
// renders nothing on other platforms.
func fetchMemoryPct(context.Context) string { return "" }
