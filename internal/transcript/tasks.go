package transcript

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	gojson "github.com/goccy/go-json"

	"github.com/ming-claude/ccsl/internal/claudedir"
)

// maxTaskFiles bounds the work a runaway task list can impose on a render.
const maxTaskFiles = 64

// rawTask is one file of the task list — field for field a Task, under the
// names the file uses. The schema also carries blocks/blockedBy/metadata,
// which describe dependencies a status line has no room for.
type rawTask struct {
	ID         string `json:"id"`
	Subject    string `json:"subject"`
	ActiveForm string `json:"activeForm"`
	Status     string `json:"status"`
}

// ReadTasks loads the session's task list from <claude dir>/tasks/<session id>,
// where Claude Code keeps one JSON file per task. The list is the live state of
// TaskCreate/TaskUpdate; replaying those tool calls out of the transcript would
// reconstruct the same thing from a worse source.
//
// Tasks are returned in list order (the file names are the task ids, assigned
// in creation order). A missing directory means the session created no tasks.
func ReadTasks(sessionID string) []Task {
	if sessionID == "" {
		return nil
	}
	dir, err := claudedir.Path("tasks", sessionID)
	if err != nil {
		return nil
	}

	names, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	files := make([]string, 0, len(names))
	for _, n := range names {
		// .lock and .highwatermark share the directory with the tasks.
		if n.IsDir() || !strings.HasSuffix(n.Name(), ".json") || strings.HasPrefix(n.Name(), ".") {
			continue
		}
		files = append(files, n.Name())
	}
	sort.Slice(files, func(i, j int) bool {
		a, b := taskOrder(files[i]), taskOrder(files[j])
		if a != b {
			return a < b
		}
		return files[i] < files[j]
	})
	if len(files) > maxTaskFiles {
		files = files[:maxTaskFiles]
	}

	tasks := make([]Task, 0, len(files))
	for _, name := range files {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var rt rawTask
		if err := gojson.Unmarshal(b, &rt); err != nil || rt.Subject == "" {
			continue
		}
		tasks = append(tasks, Task(rt))
	}
	if len(tasks) == 0 {
		return nil
	}
	return tasks
}

// taskOrder sorts "10.json" after "9.json", which a lexical sort would not.
func taskOrder(name string) int {
	n, err := strconv.Atoi(strings.TrimSuffix(name, ".json"))
	if err != nil {
		return 1 << 30
	}
	return n
}
