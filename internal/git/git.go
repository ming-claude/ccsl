package git

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// gitCommandTimeout bounds one command. The caller's context already
	// carries the whole fetch stage's deadline; this only keeps one slow
	// command from spending all of it.
	gitCommandTimeout = 1 * time.Second

	// gitWaitDelay is how long Wait tolerates an output pipe that outlives the
	// child it belonged to.
	gitWaitDelay = 200 * time.Millisecond

	// maxRepoSearchDepth bounds the walk towards the filesystem root.
	maxRepoSearchDepth = 64
)

// GitData holds parsed git repository status information.
type GitData struct {
	Branch     string `json:"branch"`
	Ahead      int    `json:"ahead"`
	Behind     int    `json:"behind"`
	HasRemote  bool   `json:"has_remote"`
	Modified   int    `json:"modified"`
	Added      int    `json:"added"`
	Deleted    int    `json:"deleted"`
	Untracked  int    `json:"untracked"`
	Insertions int    `json:"insertions"`
	Deletions  int    `json:"deletions"`
	IsClean    bool   `json:"is_clean"`
}

// gitBinary is the git to exec, resolved once per process.
//
// On macOS the git on PATH is /usr/bin/git, Apple's xcrun shim: it resolves the
// active developer directory and execs the real binary, which measures at ~4ms
// per invocation — more than the status call itself spends reading the index.
// Resolving the developer directory here, from the same sources xcrun consults,
// spends that once and execs the same binary the shim would have chosen.
var gitBinary = sync.OnceValue(func() string {
	path, err := exec.LookPath("git")
	if err != nil {
		return "git"
	}
	if runtime.GOOS != "darwin" || path != "/usr/bin/git" {
		return path
	}
	for _, dir := range []string{
		os.Getenv("DEVELOPER_DIR"),
		"/var/db/xcode_select_link",
		"/Library/Developer/CommandLineTools",
	} {
		if dir == "" {
			continue
		}
		candidate := filepath.Join(dir, "usr", "bin", "git")
		if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() && fi.Mode().Perm()&0o111 != 0 {
			return candidate
		}
	}
	return path
})

// runGit executes a git command in the given directory.
func runGit(ctx context.Context, cwd string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, gitCommandTimeout)
	defer cancel()

	// --no-optional-locks keeps a status call from taking index.lock, which
	// would otherwise race whatever git command the user is running.
	full := append([]string{"--no-optional-locks"}, args...)
	cmd := exec.CommandContext(ctx, gitBinary(), full...)
	cmd.Dir = cwd
	// Cancelling the context signals the child only. Output() reads through a
	// pipe, and Wait blocks until that pipe closes — which a descendant holding
	// the inherited write end (an fsmonitor daemon, a hook, a credential
	// helper) can defer indefinitely. WaitDelay is what makes the deadline
	// above an actual bound.
	cmd.WaitDelay = gitWaitDelay

	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(out), "\n\r"), nil
}

// isGitRepo walks up from dir looking for a .git entry (directory for a
// regular repo, file for a worktree or submodule). This lets GetData bail
// out without forking git for directories outside any repository. The walk
// stops at maxRepoSearchDepth so a pathological path cannot turn a status
// line into an unbounded sequence of stat calls.
func isGitRepo(dir string) bool {
	for range maxRepoSearchDepth {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
	return false
}

// GetData collects git repository data for the given working directory.
// Returns nil, nil if the directory is not inside a git repository.
//
// The two commands run concurrently because git's own startup dominates them:
// each fork costs ~9ms against ~2-8ms of repository work, so overlapping them
// renders in the time of the slower one. A non-nil error with non-nil data
// means part of the data is missing and the rest is usable.
func GetData(ctx context.Context, cwd string) (*GitData, error) {
	if !isGitRepo(cwd) {
		return nil, nil
	}

	// Each goroutine writes a disjoint set of fields; Wait publishes them.
	data := &GitData{}
	var statusErr, diffErr error
	var wg sync.WaitGroup
	wg.Add(2)

	// Branch, ahead/behind, and per-file change counts.
	go func() {
		defer wg.Done()
		out, err := runGit(ctx, cwd, "status", "--porcelain=v2", "-b")
		if err != nil {
			statusErr = err
			return
		}
		oid := parseStatusV2(out, data)
		// Detached HEAD: the status header already carries the oid, so there is
		// nothing to ask a second git process for.
		if data.Branch == "(detached)" && len(oid) >= 7 {
			data.Branch = oid[:7]
		}
	}()

	// Line counts against HEAD.
	go func() {
		defer wg.Done()
		out, err := runGit(ctx, cwd, "diff", "--numstat", "HEAD")
		if err != nil {
			// An unborn HEAD is not a revision, so the staged tree is the whole
			// change. Only retry when the budget is still live: a diff that was
			// killed by the deadline would only be killed again, at the cost of
			// another fork.
			if ctx.Err() != nil {
				diffErr = err
				return
			}
			out, err = runGit(ctx, cwd, "diff", "--numstat", "--cached")
			if err != nil {
				diffErr = err
				return
			}
		}
		data.Insertions, data.Deletions = parseNumstat(out)
	}()

	wg.Wait()

	// A status failure inside a directory that has a .git entry means a
	// corrupt index, a permission problem, or no git binary — there is no
	// branch to show, so the group renders nothing and says why.
	if statusErr != nil {
		return nil, fmt.Errorf("git status: %w", statusErr)
	}
	if diffErr != nil {
		return data, fmt.Errorf("git diff: %w", diffErr)
	}
	return data, nil
}

// parseStatusV2 parses the output of `git status --porcelain=v2 -b` into
// GitData and returns the HEAD object id parsed from the `# branch.oid` header.
// Callers use that oid to resolve detached HEAD without forking rev-parse.
// Returns "" for empty/unborn-HEAD input.
func parseStatusV2(out string, data *GitData) string {
	if out == "" {
		data.Branch = "(init)"
		data.IsClean = true
		return ""
	}

	var oid string
	hasChanges := false

	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}

		switch {
		case strings.HasPrefix(line, "# branch.oid "):
			oid = strings.TrimPrefix(line, "# branch.oid ")

		case strings.HasPrefix(line, "# branch.head "):
			data.Branch = strings.TrimPrefix(line, "# branch.head ")

		case strings.HasPrefix(line, "# branch.ab "):
			// Format: "# branch.ab +<ahead> -<behind>"
			data.HasRemote = true
			ab := strings.TrimPrefix(line, "# branch.ab ")
			parts := strings.Fields(ab)
			if len(parts) == 2 {
				// parts[0] = "+N", parts[1] = "-N"
				data.Ahead, _ = strconv.Atoi(parts[0][1:])
				data.Behind, _ = strconv.Atoi(parts[1][1:])
			}

		case strings.HasPrefix(line, "# "):
			// Other header lines (branch.upstream) — skip.
			continue

		case line[0] == '?':
			// Untracked file.
			data.Untracked++
			hasChanges = true

		case line[0] == '1' || line[0] == '2' || line[0] == 'u':
			// Ordinary change (1), rename/copy (2), or unmerged (u).
			// XY is at position 2-3 (after "1 " / "2 " / "u ").
			if len(line) < 4 {
				continue
			}
			xy := line[2:4]
			switch {
			case xy[0] == 'A' || xy[1] == 'A':
				data.Added++
			case xy[0] == 'D' || xy[1] == 'D':
				data.Deleted++
			case xy[0] == 'M' || xy[1] == 'M' ||
				xy[0] == 'R' || xy[1] == 'R' ||
				xy[0] == 'C' || xy[1] == 'C' ||
				xy[0] == 'U' || xy[1] == 'U':
				data.Modified++
			}
			hasChanges = true
		}
	}

	if data.Branch == "" {
		data.Branch = "(init)"
	}
	data.IsClean = !hasChanges
	return oid
}

// parseNumstat sums insertions and deletions from `git diff --numstat` output.
func parseNumstat(out string) (ins, del int) {
	if out == "" {
		return 0, 0
	}
	for _, line := range strings.Split(out, "\n") {
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		// Binary files show "-" for counts.
		if parts[0] == "-" || parts[1] == "-" {
			continue
		}
		i, _ := strconv.Atoi(parts[0])
		d, _ := strconv.Atoi(parts[1])
		ins += i
		del += d
	}
	return ins, del
}
