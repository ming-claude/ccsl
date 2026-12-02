package transcript

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// writeTasks lays out a task list the way Claude Code does: one JSON file per
// task under ~/.claude/tasks/<session id>, beside a .lock and a .highwatermark.
func writeTasks(t *testing.T, sessionID string, files map[string]string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	dir := filepath.Join(home, ".claude", "tasks", sessionID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReadTasks(t *testing.T) {
	const session = "f0e1d2c3-4b5a-6978-8899-aabbccddeeff"
	writeTasks(t, session, map[string]string{
		".lock":          "",
		".highwatermark": "11",
		"1.json": `{"id":"1","subject":"back up the volumes","description":"long text",
		            "activeForm":"backing up the volumes","status":"completed","blocks":[],"blockedBy":[]}`,
		"2.json": `{"id":"2","subject":"delete the old data","description":"long text",
		            "activeForm":"deleting the old data","status":"in_progress","blocks":[],"blockedBy":[],
		            "metadata":{"owner":"agent"}}`,
		// Sorted numerically: a lexical sort would put this before 2.json.
		"10.json": `{"id":"10","subject":"write the report","status":"pending"}`,
	})

	got := ReadTasks(session)
	want := []Task{
		{ID: "1", Subject: "back up the volumes", ActiveForm: "backing up the volumes", Status: "completed"},
		{ID: "2", Subject: "delete the old data", ActiveForm: "deleting the old data", Status: "in_progress"},
		{ID: "10", Subject: "write the report", Status: "pending"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ReadTasks() = %+v, want %+v", got, want)
	}
}

func TestReadTasksMissing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	if got := ReadTasks("f0e1d2c3-4b5a-6978-8899-aabbccddeeff"); got != nil {
		t.Errorf("ReadTasks() = %+v, want nil", got)
	}
	if got := ReadTasks(""); got != nil {
		t.Errorf("ReadTasks(\"\") = %+v, want nil", got)
	}
}

// The task list is keyed by the session id the transcript reports, so parsing
// a transcript is enough to reach it.
func TestParseLoadsTheSessionTaskList(t *testing.T) {
	const session = "f0e1d2c3-4b5a-6978-8899-aabbccddeeff"
	writeTasks(t, session, map[string]string{
		"1.json": `{"id":"1","subject":"first","status":"completed"}`,
		"2.json": `{"id":"2","subject":"second","activeForm":"doing the second","status":"in_progress"}`,
		"3.json": `{"id":"3","subject":"third","status":"pending"}`,
	})

	data, err := Parse(testdataPath("session.jsonl"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(data.Tasks) != 3 || data.TasksDone != 1 {
		t.Fatalf("Tasks = %+v, done = %d, want 3 tasks and 1 done", data.Tasks, data.TasksDone)
	}
	active := data.ActiveTask()
	if active == nil || active.ActiveForm != "doing the second" {
		t.Errorf("ActiveTask() = %+v, want the in_progress task", active)
	}
}

func TestReadTasksIgnoresDamagedFiles(t *testing.T) {
	const session = "f0e1d2c3-4b5a-6978-8899-aabbccddeeff"
	writeTasks(t, session, map[string]string{
		"1.json": `{"id":"1","subject":"kept","status":"pending"}`,
		"2.json": `{"id":"2",`,
		"3.json": `{"id":"3","status":"pending"}`, // no subject: nothing to show
	})

	got := ReadTasks(session)
	if len(got) != 1 || got[0].Subject != "kept" {
		t.Errorf("ReadTasks() = %+v, want only the intact task", got)
	}
}

func TestReadTasksHonorsClaudeConfigDir(t *testing.T) {
	const session = "f0e1d2c3-4b5a-6978-8899-aabbccddeeff"
	t.Setenv("HOME", t.TempDir())
	custom := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", custom)

	dir := filepath.Join(custom, "tasks", session)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "1.json"), []byte(`{"id":"1","subject":"relocated","status":"pending"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	got := ReadTasks(session)
	if len(got) != 1 || got[0].Subject != "relocated" {
		t.Errorf("ReadTasks() = %+v, want the task under CLAUDE_CONFIG_DIR", got)
	}
}
