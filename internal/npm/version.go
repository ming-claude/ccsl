package npm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	gojson "github.com/goccy/go-json"

	"github.com/ming-claude/ccsl/internal/fsatomic"
)

const (
	defaultBaseURL = "https://registry.npmjs.org/-/package/@anthropic-ai/claude-code/dist-tags"
	cacheFileName  = "npm-version.json"

	// defaultTimeoutMs must stay comfortably below the fetch stage's budget.
	// A lookup the stage cancels tells us nothing about the registry, so it
	// cannot open a backoff window; only a timeout we impose ourselves can.
	defaultTimeoutMs = 600

	defaultCacheTTL = 3600 // seconds

	// failureTTL is how long a failed lookup suppresses the next one. Without
	// it a blackholed network costs every render the full timeout.
	failureTTL = 5 * time.Minute

	maxBodyBytes = 64 * 1024
)

// VersionInfo holds the latest version from npm and whether an update is available.
type VersionInfo struct {
	Latest     string `json:"latest"`
	HasUpdate  bool   `json:"has_update"`
	CurrentVer string `json:"current_ver"`
	Channel    string `json:"channel"`
}

// VersionClient checks npm for the latest Claude Code version with disk caching.
type VersionClient struct {
	CacheDir  string
	CacheTTL  int    // seconds
	TimeoutMs int    // per-request bound, on top of the caller's context
	BaseURL   string // dist-tags endpoint; defaults to the npm registry
}

// cacheEnvelope is the whole persisted state: the last tags we trusted, when we
// took them, and when a lookup last failed. Tags outlive a failure so a broken
// network degrades to a stale answer rather than to no answer.
type cacheEnvelope struct {
	FetchedAt int64             `json:"fetched_at"`
	Tags      map[string]string `json:"tags"`
	FailedAt  int64             `json:"failed_at,omitempty"`
	Error     string            `json:"error,omitempty"`
}

// Check returns the version info for the given channel, comparing against
// currentVersion. If the channel is not present in npm's dist-tags, it falls
// back to "latest".
//
// A non-nil error with non-nil info means the answer came from a cache that is
// past its TTL because the lookup behind it failed.
func (c *VersionClient) Check(ctx context.Context, currentVersion, channel string) (*VersionInfo, error) {
	if currentVersion == "" {
		return nil, nil
	}

	tags, err := c.getTags(ctx)
	if len(tags) == 0 {
		return nil, err
	}

	actualChannel := channel
	target := tags[actualChannel]
	if target == "" {
		actualChannel = "latest"
		target = tags[actualChannel]
	}
	if target == "" {
		return nil, fmt.Errorf("npm: no version published for channel %q or latest", channel)
	}

	return &VersionInfo{
		Latest:     target,
		HasUpdate:  compareSemver(target, currentVersion) > 0,
		CurrentVer: currentVersion,
		Channel:    actualChannel,
	}, err
}

// getTags answers from the cache when it can and from the registry when it
// must. Its error describes why the tags are stale, if they are.
func (c *VersionClient) getTags(ctx context.Context) (map[string]string, error) {
	env := c.readCache()
	if env != nil {
		if len(env.Tags) > 0 && age(env.FetchedAt) <= c.ttl() {
			return env.Tags, nil
		}
		if env.FailedAt != 0 && age(env.FailedAt) <= failureTTL {
			return env.Tags, fmt.Errorf("npm: within backoff after %s", env.Error)
		}
	}

	tags, err := c.fetchTags(ctx)
	if err == nil {
		_ = c.writeCache(&cacheEnvelope{FetchedAt: time.Now().Unix(), Tags: tags})
		return tags, nil
	}

	// A context that is already done means the render budget ran out, not that
	// the registry is unreachable; recording that as a failure would silence
	// lookups on a perfectly healthy network.
	if ctx.Err() == nil {
		next := &cacheEnvelope{FailedAt: time.Now().Unix(), Error: err.Error()}
		if env != nil {
			next.FetchedAt = env.FetchedAt
			next.Tags = env.Tags
		}
		_ = c.writeCache(next)
	}

	if env != nil && len(env.Tags) > 0 {
		return env.Tags, fmt.Errorf("npm: serving stale tags: %w", err)
	}
	return nil, err
}

func (c *VersionClient) fetchTags(ctx context.Context) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout())
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	// The registry answers 4xx and 5xx with a JSON error object, which decodes
	// into map[string]string exactly as cleanly as dist-tags do. Unchecked, an
	// error page becomes the cached release list.
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("npm registry: %s", resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, err
	}

	tags := make(map[string]string)
	if err := gojson.Unmarshal(body, &tags); err != nil {
		return nil, err
	}
	if !looksLikeVersion(tags["latest"]) {
		return nil, errors.New("npm registry: response carries no usable latest tag")
	}
	return tags, nil
}

// looksLikeVersion is the last gate before a response is persisted for an hour:
// anything the registry returns that does not start with a numeric component is
// not a release list.
func looksLikeVersion(v string) bool {
	major, _, _ := strings.Cut(v, ".")
	if major == "" {
		return false
	}
	_, err := strconv.Atoi(major)
	return err == nil
}

func age(unix int64) time.Duration {
	return time.Since(time.Unix(unix, 0))
}

func (c *VersionClient) ttl() time.Duration {
	ttl := c.CacheTTL
	if ttl <= 0 {
		ttl = defaultCacheTTL
	}
	return time.Duration(ttl) * time.Second
}

func (c *VersionClient) timeout() time.Duration {
	ms := c.TimeoutMs
	if ms <= 0 {
		ms = defaultTimeoutMs
	}
	return time.Duration(ms) * time.Millisecond
}

func (c *VersionClient) baseURL() string {
	if c.BaseURL != "" {
		return c.BaseURL
	}
	return defaultBaseURL
}

func (c *VersionClient) cachePath() string {
	return filepath.Join(c.CacheDir, cacheFileName)
}

func (c *VersionClient) readCache() *cacheEnvelope {
	data, err := os.ReadFile(c.cachePath())
	if err != nil {
		return nil
	}
	var env cacheEnvelope
	if err := gojson.Unmarshal(data, &env); err != nil {
		return nil
	}
	return &env
}

func (c *VersionClient) writeCache(env *cacheEnvelope) error {
	data, err := gojson.Marshal(env)
	if err != nil {
		return err
	}
	return fsatomic.Write(c.cachePath(), data, 0o600, 0o700)
}

// compareSemver compares two semver strings (X.Y.Z).
// Returns -1, 0, or 1 like strings.Compare but for version semantics.
func compareSemver(a, b string) int {
	ap := parseSemver(a)
	bp := parseSemver(b)
	for i := 0; i < 3; i++ {
		if ap[i] < bp[i] {
			return -1
		}
		if ap[i] > bp[i] {
			return 1
		}
	}
	return 0
}

func parseSemver(v string) [3]int {
	var parts [3]int
	for i, s := range strings.SplitN(v, ".", 3) {
		if i >= 3 {
			break
		}
		parts[i], _ = strconv.Atoi(s)
	}
	return parts
}
