package segment

import (
	"testing"
	"time"

	"github.com/ming-claude/ccsl/internal/input"
)

func ptr[T any](v T) *T { return &v }

func TestCacheGroup(t *testing.T) {
	future := time.Now().Add(52*time.Minute + 30*time.Second).Unix()
	past := time.Now().Add(-time.Minute).Unix()

	tests := []struct {
		name     string
		pc       *input.PromptCache
		disabled map[string]bool
		want     string // "" means hidden
	}{
		{name: "absent before first response", pc: nil},
		{
			name: "caching not observed",
			pc:   &input.PromptCache{Warm: false, CachingObserved: false, HitRatio: ptr(0.0)},
		},
		{
			name: "warm shows countdown and hit ratio",
			pc:   &input.PromptCache{Warm: true, CachingObserved: true, ExpiresAt: &future, HitRatio: ptr(0.722)},
			want: "52m 72% hit",
		},
		{
			name: "warm under a minute",
			pc:   &input.PromptCache{Warm: true, CachingObserved: true, ExpiresAt: ptr(time.Now().Add(20 * time.Second).Unix())},
			want: "<1m",
		},
		{
			name: "cold shows recache cost",
			pc:   &input.PromptCache{Warm: false, CachingObserved: true, RecacheTokensIfCold: ptr(50448), HitRatio: ptr(0.5)},
			want: "cold ↻50.4k 50% hit",
		},
		{
			name: "warm flag but expiry passed counts as cold",
			pc:   &input.PromptCache{Warm: true, CachingObserved: true, ExpiresAt: &past},
			want: "cold",
		},
		{
			name: "null recache after compaction",
			pc:   &input.PromptCache{Warm: false, CachingObserved: true},
			want: "cold",
		},
		{
			name:     "ttl child disabled",
			pc:       &input.PromptCache{Warm: true, CachingObserved: true, ExpiresAt: &future, HitRatio: ptr(0.722)},
			disabled: map[string]bool{"cache.ttl": true},
			want:     "72% hit",
		},
		{
			name:     "all children disabled",
			pc:       &input.PromptCache{Warm: true, CachingObserved: true, ExpiresAt: &future, HitRatio: ptr(0.722)},
			disabled: map[string]bool{"cache.ttl": true, "cache.hit": true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &RenderContext{Stdin: &input.StdinData{PromptCache: tt.pc}, Disabled: tt.disabled}
			out, err := (&CacheGroup{}).Render(ctx)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			got := ""
			if out != nil {
				got = out.Primary
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}

	if out, _ := (&CacheGroup{}).Render(&RenderContext{}); out != nil {
		t.Errorf("nil stdin: got %+v, want nil", out)
	}
}
