package main

import (
	"fmt"
	"os"

	"github.com/ming-claude/ccsl/cmd"
)

var version = "dev"

const usage = `ccsl — a status line for Claude Code

Usage:
  ccsl                 render a status line from the JSON payload on stdin
  ccsl                 (with a terminal on stdin) open the configuration editor
  ccsl config          open the configuration editor
  ccsl subagent        render subagent rows from the JSON payload on stdin
  ccsl doctor          explain what this binary would render, and why
  ccsl --version       print the version

Configure it by adding this to ~/.claude/settings.json:

  "statusLine": { "type": "command", "command": "ccsl", "refreshInterval": 10 }

refreshInterval keeps time-based segments moving while the session is idle;
without it Claude Code only re-runs the command when something happens.
`

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v":
			fmt.Println(version)
		case "--help", "-h", "help":
			fmt.Print(usage)
		case "config":
			runConfig()
		case "subagent":
			// Claude Code's subagentStatusLine hook. Like the status line, it
			// discards everything on a non-zero exit.
			cmd.RunSubagentStatusline()
		case "doctor":
			cmd.RunDoctor()
		default:
			// Never fall through to rendering. A mistyped command in
			// settings.json would otherwise emit a plausible-looking status
			// line and exit 0, hiding the mistake indefinitely.
			fmt.Fprintf(os.Stderr, "ccsl: unknown command %q\n\n%s", os.Args[1], usage)
			os.Exit(2)
		}
		return
	}

	// No arguments: a terminal on stdin means a person ran us, a pipe means
	// Claude Code did.
	if isStdinTTY() {
		runConfig()
		return
	}

	// RunStatusline never fails: Claude Code throws away the output of a
	// command that exits non-zero and renders a blank row instead, so every
	// failure inside has to degrade into a shorter line.
	cmd.RunStatusline()
}

func runConfig() {
	if err := cmd.RunConfig(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func isStdinTTY() bool {
	stat, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (stat.Mode() & os.ModeCharDevice) != 0
}
