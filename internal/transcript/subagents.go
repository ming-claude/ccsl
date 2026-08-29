package transcript

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	gojson "github.com/goccy/go-json"
)

// Subagent turns no longer appear in the main transcript: Claude Code writes
// them to <session dir>/subagents/, and every entry in the main file reports
// isSidechain false. What it does leave in reach is a lifecycle journal per
// subagent group, holding one "started" record per agent and one "result"
// record per agent that finished. The difference is how many are still running.
//
// The journals are the cheap half of that directory — hundreds of bytes to a
// couple of hundred KB, against multi-hundred-KB agent transcripts — so this
// reads only those and never opens an agent's own file.

// SubagentStats counts the session's subagents by lifecycle state.
type SubagentStats struct {
	Running int `json:"running"`
	Done    int `json:"done"`
}

// Total returns every subagent seen this session.
func (s SubagentStats) Total() int { return s.Running + s.Done }

// sessionDir returns the sidecar directory Claude Code keeps beside a
// transcript: the transcript path with its .jsonl suffix removed.
func sessionDir(transcriptPath string) string {
	return strings.TrimSuffix(transcriptPath, ".jsonl")
}

// ReadSubagents counts the subagents of the session owning transcriptPath.
// A session with no subagents has no directory at all, which is not an error.
func ReadSubagents(transcriptPath string) SubagentStats {
	if transcriptPath == "" {
		return SubagentStats{}
	}
	root := filepath.Join(sessionDir(transcriptPath), "subagents")

	var stats SubagentStats
	started := make(map[string]bool)
	finished := make(map[string]bool)

	// Journals sit one or two levels down — directly under subagents/ for a
	// plain Task, and under subagents/workflows/<run id>/ for a workflow.
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			// An unreadable subtree just contributes nothing.
			return nil //nolint:nilerr // absence is the common case, not a failure
		}
		if d.IsDir() || d.Name() != "journal.jsonl" {
			return nil
		}
		countJournal(path, started, finished)
		return nil
	})

	for id := range started {
		if finished[id] {
			stats.Done++
		} else {
			stats.Running++
		}
	}
	return stats
}

// countJournal records the agent ids a single journal file mentions. Ids are
// tracked rather than counted because a journal is appended to across resumes
// and may name the same agent more than once.
func countJournal(path string, started, finished map[string]bool) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, readBuf), maxLine)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var rec struct {
			Type    string `json:"type"`
			AgentID string `json:"agentId"`
		}
		if err := gojson.Unmarshal(line, &rec); err != nil || rec.AgentID == "" {
			continue
		}
		switch rec.Type {
		case "started":
			started[rec.AgentID] = true
		case "result":
			started[rec.AgentID] = true
			finished[rec.AgentID] = true
		}
	}
}
