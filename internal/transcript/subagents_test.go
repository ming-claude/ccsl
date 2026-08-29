package transcript

import (
	"os"
	"path/filepath"
	"testing"
)

// journal writes a lifecycle journal under the session's subagents directory,
// at the given relative path, from pairs of (type, agentId).
func journal(t *testing.T, sessionDir, rel string, records ...[2]string) {
	t.Helper()
	path := filepath.Join(sessionDir, "subagents", rel, "journal.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var body []byte
	for _, r := range records {
		body = append(body, []byte(`{"type":"`+r[0]+`","key":"v2:abc","agentId":"`+r[1]+`"}`+"\n")...)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatalf("write journal: %v", err)
	}
}

// setup returns a transcript path whose session directory exists.
func setup(t *testing.T) (transcriptPath, sessionDir string) {
	t.Helper()
	dir := t.TempDir()
	transcriptPath = filepath.Join(dir, "abc-123.jsonl")
	if err := os.WriteFile(transcriptPath, []byte("{}\n"), 0o600); err != nil {
		t.Fatalf("write transcript: %v", err)
	}
	return transcriptPath, filepath.Join(dir, "abc-123")
}

func TestReadSubagents_CountsRunningAndDone(t *testing.T) {
	tp, sd := setup(t)
	journal(t, sd, "workflows/wf_1",
		[2]string{"started", "a1"},
		[2]string{"started", "a2"},
		[2]string{"started", "a3"},
		[2]string{"result", "a1"},
		[2]string{"result", "a2"},
	)

	got := ReadSubagents(tp)
	if got.Running != 1 || got.Done != 2 || got.Total() != 3 {
		t.Errorf("got %+v (total %d), want running=1 done=2 total=3", got, got.Total())
	}
}

// Journals live at two depths: directly under subagents/ for a plain Task, and
// under subagents/workflows/<run id>/ for a workflow.
func TestReadSubagents_WalksBothDepths(t *testing.T) {
	tp, sd := setup(t)
	journal(t, sd, "", [2]string{"started", "plain"})
	journal(t, sd, "workflows/wf_1", [2]string{"started", "wf1"}, [2]string{"result", "wf1"})
	journal(t, sd, "workflows/wf_2", [2]string{"started", "wf2"})

	got := ReadSubagents(tp)
	if got.Running != 2 || got.Done != 1 {
		t.Errorf("got %+v, want running=2 done=1", got)
	}
}

// A journal is appended to across resumes and can name the same agent twice.
func TestReadSubagents_DeduplicatesByAgentID(t *testing.T) {
	tp, sd := setup(t)
	journal(t, sd, "workflows/wf_1",
		[2]string{"started", "a1"},
		[2]string{"started", "a1"},
		[2]string{"result", "a1"},
		[2]string{"result", "a1"},
	)

	got := ReadSubagents(tp)
	if got.Running != 0 || got.Done != 1 {
		t.Errorf("got %+v, want running=0 done=1", got)
	}
}

// A result without a preceding started still counts the agent: the journal may
// have been rotated or the start lost.
func TestReadSubagents_ResultWithoutStarted(t *testing.T) {
	tp, sd := setup(t)
	journal(t, sd, "workflows/wf_1", [2]string{"result", "orphan"})

	got := ReadSubagents(tp)
	if got.Running != 0 || got.Done != 1 {
		t.Errorf("got %+v, want running=0 done=1", got)
	}
}

func TestReadSubagents_AbsentAndMalformed(t *testing.T) {
	t.Run("no session directory", func(t *testing.T) {
		tp, _ := setup(t)
		if got := ReadSubagents(tp); got.Total() != 0 {
			t.Errorf("got %+v, want zero", got)
		}
	})

	t.Run("empty transcript path", func(t *testing.T) {
		if got := ReadSubagents(""); got.Total() != 0 {
			t.Errorf("got %+v, want zero", got)
		}
	})

	t.Run("malformed lines are skipped", func(t *testing.T) {
		tp, sd := setup(t)
		path := filepath.Join(sd, "subagents", "journal.jsonl")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		body := "not json\n" +
			`{"type":"started"}` + "\n" + // no agentId
			"\n" +
			`{"type":"started","agentId":"good"}` + "\n"
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatalf("write: %v", err)
		}
		if got := ReadSubagents(tp); got.Running != 1 || got.Done != 0 {
			t.Errorf("got %+v, want running=1 done=0", got)
		}
	})

	t.Run("unrelated files are ignored", func(t *testing.T) {
		tp, sd := setup(t)
		dir := filepath.Join(sd, "subagents")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		// An agent's own transcript is large and must never be opened here.
		if err := os.WriteFile(filepath.Join(dir, "agent-a1.jsonl"),
			[]byte(`{"type":"started","agentId":"nope"}`+"\n"), 0o600); err != nil {
			t.Fatalf("write: %v", err)
		}
		if got := ReadSubagents(tp); got.Total() != 0 {
			t.Errorf("got %+v, want zero — only journal.jsonl counts", got)
		}
	})
}
