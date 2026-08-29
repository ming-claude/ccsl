//go:build darwin

package cmd

import (
	"context"
	"strconv"
	"strings"
	"testing"
)

func TestParseVMStat(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		expect map[string]int64
	}{
		{
			name: "normal vm_stat output",
			input: `Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                              123456.
Pages active:                            234567.
Pages inactive:                          345678.
Pages speculative:                       45678.
Pages wired down:                        56789.
"Translation faults":                    9876543.`,
			expect: map[string]int64{
				"Pages free":             123456,
				"Pages active":           234567,
				"Pages inactive":         345678,
				"Pages speculative":      45678,
				"Pages wired down":       56789,
				"\"Translation faults\"": 9876543,
			},
		},
		{
			name:   "empty string",
			input:  "",
			expect: map[string]int64{},
		},
		{
			name:   "malformed output no colons",
			input:  "this has no colons at all\nneither does this line",
			expect: map[string]int64{},
		},
		{
			name: "lines without trailing dots",
			input: `Pages free:                              100
Pages active:                            200`,
			expect: map[string]int64{
				"Pages free":   100,
				"Pages active": 200,
			},
		},
		{
			name:   "header line skipped",
			input:  "Mach Virtual Memory Statistics: (page size of 16384 bytes)",
			expect: map[string]int64{},
		},
		{
			name: "header plus data lines",
			input: `Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                              42.`,
			expect: map[string]int64{
				"Pages free": 42,
			},
		},
		{
			name:   "colon present but value not numeric",
			input:  "Some field: not_a_number.",
			expect: map[string]int64{},
		},
		{
			name: "mixed valid and invalid lines",
			input: `Header line without colon
Pages free:                              10.
Bad line
Pages active:                            abc.
Pages wired down:                        20.`,
			expect: map[string]int64{
				"Pages free":       10,
				"Pages wired down": 20,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseVMStat(tc.input)

			if len(got) != len(tc.expect) {
				t.Fatalf("len(got) = %d, want %d\ngot: %v", len(got), len(tc.expect), got)
			}

			for k, wantVal := range tc.expect {
				gotVal, ok := got[k]
				if !ok {
					t.Errorf("missing key %q", k)
					continue
				}
				if gotVal != wantVal {
					t.Errorf("got[%q] = %d, want %d", k, gotVal, wantVal)
				}
			}
		})
	}
}

// realVMStat is a capture from a 64 GB machine that had been up for weeks:
// 28 GB of inactive file cache, which the previous arithmetic counted as used
// and which pinned the reading at 100%.
const realVMStat = `Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                                    18969.
Pages active:                                1855078.
Pages inactive:                              1856033.
Pages speculative:                               136.
Pages throttled:                                   0.
Pages wired down:                             275841.
Pages purgeable:                               26125.
"Translation faults":                      547643205.
File-backed pages:                           1603123.
Anonymous pages:                             2108124.
Pages stored in compressor:                   287816.
Pages occupied by compressor:                 141607.`

func TestUsedPct(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantPct float64
		wantOK  bool
	}{
		{
			// (2108124 + 275841 + 141607) / 4147664
			name:    "reclaimable cache is not counted as used",
			input:   realVMStat,
			wantPct: 60.9,
			wantOK:  true,
		},
		{
			name: "idle machine",
			input: `Pages free:        3000000.
Pages active:       100000.
Pages inactive:      50000.
Pages speculative:   44304.
Pages wired down:   200000.
Anonymous pages:    120000.
Pages occupied by compressor: 20000.`,
			// (120000 + 200000 + 20000) / 3414304
			wantPct: 9.96,
			wantOK:  true,
		},
		{
			name: "every page anonymous or wired",
			input: `Pages free:        0.
Pages active:      800000.
Pages inactive:    200000.
Pages wired down:  200000.
Anonymous pages:  1000000.`,
			wantPct: 100,
			wantOK:  true,
		},
		{
			name:   "no page counts at all",
			input:  "Mach Virtual Memory Statistics: (page size of 16384 bytes)",
			wantOK: false,
		},
		{
			name:   "empty output",
			input:  "",
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := usedPct(parseVMStat(tc.input))
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if diff := got - tc.wantPct; diff > 0.1 || diff < -0.1 {
				t.Errorf("usedPct = %.2f, want %.2f", got, tc.wantPct)
			}
		})
	}
}

// The whole point of the correction: a machine whose RAM is mostly reclaimable
// file cache must not read as full.
func TestUsedPct_NotPinnedAtFull(t *testing.T) {
	got, ok := usedPct(parseVMStat(realVMStat))
	if !ok {
		t.Fatal("usedPct reported no value")
	}
	if got > 90 {
		t.Errorf("usedPct = %.1f%% on a machine with 28 GB of reclaimable cache", got)
	}
}

func TestFetchMemoryPct_Live(t *testing.T) {
	got := fetchMemoryPct(context.Background())
	if got == "" {
		t.Skip("vm_stat unavailable")
	}
	if !strings.HasSuffix(got, "%") {
		t.Fatalf("fetchMemoryPct = %q, want a percentage", got)
	}
	n, err := strconv.Atoi(strings.TrimSuffix(got, "%"))
	if err != nil {
		t.Fatalf("fetchMemoryPct = %q: %v", got, err)
	}
	if n < 0 || n > 100 {
		t.Errorf("fetchMemoryPct = %q, want 0-100%%", got)
	}
}

func TestFetchMemoryPct_CancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := fetchMemoryPct(ctx); got != "" {
		t.Errorf("fetchMemoryPct on a cancelled context = %q, want \"\"", got)
	}
}
