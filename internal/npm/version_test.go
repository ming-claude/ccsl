package npm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	gojson "github.com/goccy/go-json"
)

func TestCompareSemver(t *testing.T) {
	tests := []struct {
		name string
		a, b string
		want int
	}{
		{"equal versions", "1.2.3", "1.2.3", 0},
		{"a major greater", "2.0.0", "1.0.0", 1},
		{"b major greater", "1.0.0", "2.0.0", -1},
		{"a minor greater", "1.3.0", "1.2.0", 1},
		{"b minor greater", "1.2.0", "1.3.0", -1},
		{"a patch greater", "1.2.4", "1.2.3", 1},
		{"b patch greater", "1.2.3", "1.2.4", -1},
		{"1.10 vs 1.9", "1.10.0", "1.9.0", 1},
		{"0.0.0 equal", "0.0.0", "0.0.0", 0},
		{"major trumps minor", "2.0.0", "1.99.99", 1},
		{"minor trumps patch", "1.2.0", "1.1.99", 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := compareSemver(tc.a, tc.b)
			if got != tc.want {
				t.Errorf("compareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func TestParseSemver(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  [3]int
	}{
		{"full version", "1.2.3", [3]int{1, 2, 3}},
		{"major only", "5", [3]int{5, 0, 0}},
		{"major.minor only", "3.4", [3]int{3, 4, 0}},
		{"zeros", "0.0.0", [3]int{0, 0, 0}},
		{"large numbers", "10.20.30", [3]int{10, 20, 30}},
		{"empty string", "", [3]int{0, 0, 0}},
		{"non-numeric", "abc.def.ghi", [3]int{0, 0, 0}},
		{"partial non-numeric", "1.abc.3", [3]int{1, 0, 3}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseSemver(tc.input)
			if got != tc.want {
				t.Errorf("parseSemver(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

func TestLooksLikeVersion(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"2.1.150", true},
		{"2.1.0-rc.1", true},
		{"10", true},
		{"", false},
		{"not found", false},
		{"Internal Server Error", false},
		{".2.3", false},
	}
	for _, tc := range tests {
		if got := looksLikeVersion(tc.in); got != tc.want {
			t.Errorf("looksLikeVersion(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestCacheRoundtrip(t *testing.T) {
	dir := t.TempDir()
	client := &VersionClient{CacheDir: dir}

	tags := map[string]string{"stable": "1.4.0", "latest": "1.5.0"}
	if err := client.writeCache(&cacheEnvelope{FetchedAt: time.Now().Unix(), Tags: tags}); err != nil {
		t.Fatalf("writeCache: %v", err)
	}

	got := client.readCache()
	if got == nil {
		t.Fatal("readCache returned nil")
	}
	if got.Tags["latest"] != "1.5.0" || got.Tags["stable"] != "1.4.0" {
		t.Errorf("readCache returned %v, want %v", got.Tags, tags)
	}
	if age(got.FetchedAt) > 5*time.Second {
		t.Errorf("cache age %v unexpectedly large", age(got.FetchedAt))
	}

	// Verify the file content on disk.
	data, err := os.ReadFile(filepath.Join(dir, cacheFileName))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var env cacheEnvelope
	if err := gojson.Unmarshal(data, &env); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if env.Tags["latest"] != "1.5.0" {
		t.Errorf("envelope.Tags[latest] = %q, want %q", env.Tags["latest"], "1.5.0")
	}
}

func TestCacheReadMissing(t *testing.T) {
	client := &VersionClient{CacheDir: t.TempDir()}
	if got := client.readCache(); got != nil {
		t.Errorf("readCache on missing file returned %+v, want nil", got)
	}
}

// seedCache writes an envelope directly, so a test can describe the cache state
// it wants without going through a fetch.
func seedCache(t *testing.T, client *VersionClient, env *cacheEnvelope) {
	t.Helper()
	if err := client.writeCache(env); err != nil {
		t.Fatalf("writeCache: %v", err)
	}
}

func TestCheck_ServesFreshCacheWithoutFetching(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{"latest":"9.9.9"}`))
	}))
	defer server.Close()

	client := &VersionClient{CacheDir: t.TempDir(), CacheTTL: 3600, BaseURL: server.URL}
	seedCache(t, client, &cacheEnvelope{FetchedAt: time.Now().Unix(), Tags: map[string]string{"latest": "2.0.0"}})

	info, err := client.Check(context.Background(), "1.5.0", "latest")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if info == nil {
		t.Fatal("Check returned nil")
	}
	if info.Latest != "2.0.0" || !info.HasUpdate || info.CurrentVer != "1.5.0" {
		t.Errorf("info = %+v, want latest=2.0.0 hasUpdate=true current=1.5.0", info)
	}
	if hits.Load() != 0 {
		t.Errorf("fresh cache still hit the registry %d times", hits.Load())
	}

	same, err := client.Check(context.Background(), "2.0.0", "latest")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if same.HasUpdate {
		t.Error("HasUpdate = true for the same version, want false")
	}
}

func TestCheck_FetchesAndCaches(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"latest":"2.0.0","stable":"1.9.0"}`))
	}))
	defer server.Close()

	dir := t.TempDir()
	client := &VersionClient{CacheDir: dir, BaseURL: server.URL}

	info, err := client.Check(context.Background(), "1.5.0", "stable")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if info.Latest != "1.9.0" || info.Channel != "stable" {
		t.Errorf("info = %+v, want latest=1.9.0 channel=stable", info)
	}

	env := client.readCache()
	if env == nil || env.Tags["latest"] != "2.0.0" {
		t.Fatalf("cache = %+v, want the fetched tags", env)
	}
	if env.FailedAt != 0 {
		t.Errorf("FailedAt = %d on a successful fetch, want 0", env.FailedAt)
	}
}

func TestCheck_EmptyVersion(t *testing.T) {
	client := &VersionClient{CacheDir: t.TempDir()}
	info, err := client.Check(context.Background(), "", "latest")
	if info != nil || err != nil {
		t.Errorf("Check(\"\") = %v, %v, want nil, nil", info, err)
	}
}

// An error status carries a JSON body that decodes into map[string]string just
// as cleanly as dist-tags do, so only the status check keeps it out of the cache.
func TestFetch_RejectsErrorStatus(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
	}{
		{"server error", http.StatusInternalServerError, `{"error":"Internal Server Error"}`},
		{"not found", http.StatusNotFound, `{"code":"MethodNotAllowedError","message":"nope"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			client := &VersionClient{CacheDir: t.TempDir(), BaseURL: server.URL}
			info, err := client.Check(context.Background(), "1.5.0", "latest")
			if err == nil {
				t.Fatal("expected an error for a non-200 response")
			}
			if info != nil {
				t.Errorf("info = %+v, want nil", info)
			}

			env := client.readCache()
			if env == nil {
				t.Fatal("expected a failure marker on disk")
			}
			if len(env.Tags) != 0 {
				t.Errorf("cached tags = %v, want none from an error body", env.Tags)
			}
			if env.FailedAt == 0 {
				t.Error("FailedAt = 0, want the failure recorded")
			}
		})
	}
}

// A 200 whose body is not a release list must not be persisted either.
func TestFetch_RejectsUnusableBody(t *testing.T) {
	for _, body := range []string{`{"error":"not found"}`, `{}`, `not json at all`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(body))
		}))

		client := &VersionClient{CacheDir: t.TempDir(), BaseURL: server.URL}
		_, err := client.Check(context.Background(), "1.5.0", "latest")
		server.Close()

		if err == nil {
			t.Errorf("body %q: expected an error", body)
			continue
		}
		if env := client.readCache(); env != nil && len(env.Tags) != 0 {
			t.Errorf("body %q: cached %v, want no tags", body, env.Tags)
		}
	}
}

// One broken render, not every render: after a failure the client backs off
// instead of paying the timeout again.
func TestCheck_NegativeCacheStopsRepeatFetches(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := &VersionClient{CacheDir: t.TempDir(), BaseURL: server.URL}
	for i := range 5 {
		if _, err := client.Check(context.Background(), "1.5.0", "latest"); err == nil {
			t.Fatalf("call %d: expected an error", i)
		}
	}
	if hits.Load() != 1 {
		t.Errorf("registry hit %d times, want 1", hits.Load())
	}
}

// A failure must not throw away tags we already had: the hint keeps rendering
// from the stale answer while the backoff window runs.
func TestCheck_FailureKeepsServingStaleTags(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()

	client := &VersionClient{CacheDir: t.TempDir(), CacheTTL: 60, BaseURL: server.URL}
	seedCache(t, client, &cacheEnvelope{
		FetchedAt: time.Now().Add(-2 * time.Hour).Unix(),
		Tags:      map[string]string{"latest": "2.0.0"},
	})

	for i := range 3 {
		info, err := client.Check(context.Background(), "1.5.0", "latest")
		if info == nil {
			t.Fatalf("call %d: expected the stale tags to be served", i)
		}
		if info.Latest != "2.0.0" {
			t.Errorf("call %d: Latest = %q, want 2.0.0", i, info.Latest)
		}
		if err == nil {
			t.Errorf("call %d: expected an error explaining the staleness", i)
		}
	}
	if hits.Load() != 1 {
		t.Errorf("registry hit %d times, want 1", hits.Load())
	}
}

func TestCheck_ExpiredCacheRefetches(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"latest":"3.0.0"}`))
	}))
	defer server.Close()

	client := &VersionClient{CacheDir: t.TempDir(), CacheTTL: 60, BaseURL: server.URL}
	seedCache(t, client, &cacheEnvelope{
		FetchedAt: time.Now().Add(-2 * time.Hour).Unix(),
		Tags:      map[string]string{"latest": "2.0.0"},
	})

	info, err := client.Check(context.Background(), "1.5.0", "latest")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if info.Latest != "3.0.0" {
		t.Errorf("Latest = %q, want the refetched 3.0.0", info.Latest)
	}
}

// A cancelled render budget says nothing about the registry, so it must not
// open a backoff window — the next render still gets to try.
func TestCheck_CancelledContextWritesNoFailureMarker(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{"latest":"2.0.0"}`))
	}))
	defer server.Close()

	client := &VersionClient{CacheDir: t.TempDir(), BaseURL: server.URL}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.Check(ctx, "1.5.0", "latest"); err == nil {
		t.Fatal("expected an error on a cancelled context")
	}
	if env := client.readCache(); env != nil {
		t.Errorf("cache = %+v, want nothing written for a cancelled fetch", env)
	}

	info, err := client.Check(context.Background(), "1.5.0", "latest")
	if err != nil {
		t.Fatalf("Check after cancellation: %v", err)
	}
	if info == nil || info.Latest != "2.0.0" {
		t.Fatalf("info = %+v, want the fetched 2.0.0", info)
	}
	if hits.Load() != 1 {
		t.Errorf("registry hit %d times, want 1", hits.Load())
	}
}

func TestCheck_RespectsChannel(t *testing.T) {
	tagMap := map[string]string{
		"stable": "2.1.142",
		"latest": "2.1.150",
		"next":   "2.1.150",
	}

	tests := []struct {
		name          string
		current       string
		channel       string
		wantLatest    string
		wantChannel   string
		wantHasUpdate bool
	}{
		{"stable matches current", "2.1.142", "stable", "2.1.142", "stable", false},
		{"stable below current's channel target", "2.1.140", "stable", "2.1.142", "stable", true},
		{"latest is ahead", "2.1.142", "latest", "2.1.150", "latest", true},
		{"next tag", "2.1.142", "next", "2.1.150", "next", true},
		{"unknown channel falls back to latest", "2.1.142", "bogus", "2.1.150", "latest", true},
		{"empty channel falls back to latest", "2.1.142", "", "2.1.150", "latest", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := &VersionClient{CacheDir: t.TempDir(), CacheTTL: 3600}
			seedCache(t, client, &cacheEnvelope{FetchedAt: time.Now().Unix(), Tags: tagMap})

			info, err := client.Check(context.Background(), tc.current, tc.channel)
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			if info == nil {
				t.Fatal("Check returned nil")
			}
			if info.Latest != tc.wantLatest {
				t.Errorf("Latest = %q, want %q", info.Latest, tc.wantLatest)
			}
			if info.Channel != tc.wantChannel {
				t.Errorf("Channel = %q, want %q", info.Channel, tc.wantChannel)
			}
			if info.HasUpdate != tc.wantHasUpdate {
				t.Errorf("HasUpdate = %v, want %v", info.HasUpdate, tc.wantHasUpdate)
			}
			if info.CurrentVer != tc.current {
				t.Errorf("CurrentVer = %q, want %q", info.CurrentVer, tc.current)
			}
		})
	}
}
