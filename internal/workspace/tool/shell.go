package tool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/workspace/job"
)

const (
	shellDefaultTimeout = 120 * time.Second
	shellMaxTimeout     = 600 * time.Second
	shellMaxOutput      = 128 * 1024
)

// Markers the shell tool writes after its output, so a view can read how a command ended without parsing prose.
const (
	shellTimeoutMarker = "(command timed out after "
	shellExitMarker    = "(exit code "
)

// ShellTimedOut reports whether a shell result ended at its timeout. The tool appends the marker at the end, so a command's own output that mentions it does not count.
func ShellTimedOut(output string) bool {
	at := strings.LastIndex(output, shellTimeoutMarker)
	if at < 0 {
		return false
	}
	rest := strings.TrimRight(output[at:], " \t\r\n")
	return strings.HasSuffix(rest, ")") && !strings.Contains(rest, "\n")
}

// ShellExit reads the exit code a shell result appended to its output.
func ShellExit(output string) (int, bool) {
	_, rest, ok := strings.CutLast(output, shellExitMarker)
	if !ok {
		return 0, false
	}
	codeText, _, ok := strings.Cut(rest, ")")
	if !ok {
		return 0, false
	}
	code, err := strconv.Atoi(strings.TrimSpace(codeText))
	if err != nil {
		return 0, false
	}
	return code, true
}

// shellProgress writes a command's output to its buffer and reports what it has printed so far, so a running command shows its output in the view.
type shellProgress struct {
	buf      *cappedBuffer
	progress *progressThrottle
}

func (w *shellProgress) Write(p []byte) (int, error) {
	n, err := w.buf.Write(p)
	w.progress.report(w.buf.String)
	return n, err
}

// Shell runs a command in the workspace, in the foreground or the background.
type Shell struct{}

type shellInput struct {
	Command    string `json:"command"`
	Workdir    string `json:"workdir"`
	Cwd        string `json:"cwd"`
	Timeout    int    `json:"timeout"`
	Background bool   `json:"background"`
}

// directory returns the working directory named by workdir or its cwd alias.
func (in shellInput) directory() string {
	if strings.TrimSpace(in.Workdir) != "" {
		return in.Workdir
	}
	return in.Cwd
}

func (Shell) Name() string { return "shell" }

// shellDescription names the operating system and shell commands run in.
func shellDescription() string {
	osName, shellName := "Windows", "cmd"
	switch runtime.GOOS {
	case "windows":
	case "darwin":
		osName, shellName = "macOS", "sh"
	case "linux":
		osName, shellName = "Linux", "sh"
	default:
		osName, shellName = runtime.GOOS, "sh"
	}
	return "Execute a shell command and return its output. Commands run on " + osName + " using " + shellName + ". Commands run in the workspace. Set background to true to run a command in the background; the call returns immediately and you are notified when it finishes. A foreground command still running at its timeout moves to the background. Quote file paths containing spaces or special characters. Prefer dedicated tools over shell commands when possible. Non-zero exits are returned as output, not as tool errors. The current session ID is available in the LINGZHU_SESSION_ID environment variable."
}

func (Shell) Definition() agent.ToolDef {
	return definition("shell",
		shellDescription(),
		`{"type":"object","properties":{"command":{"type":"string","description":"Shell command string to execute"},"workdir":{"type":"string","description":"Working directory to execute the command in. Defaults to the workspace. When possible, avoid changing directories in the command and set the working directory here instead."},"cwd":{"type":"string","description":"Alias for workdir."},"timeout":{"type":"integer","description":"Optional timeout in milliseconds. A foreground command defaults to 120000 and is capped at 600000; a background command stops at this timeout, or runs without one when omitted."},"background":{"type":"boolean","description":"Run the command in the background and return immediately. You will be notified when it finishes."}},"required":["command"]}`)
}

func (t Shell) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in shellInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	command := strings.TrimSpace(in.Command)
	if command == "" {
		return nil, fmt.Errorf("command must not be empty")
	}
	var requests []permission.Request
	if dir := in.directory(); strings.TrimSpace(dir) != "" {
		info, err := env.resolve(dir)
		if err != nil {
			return nil, err
		}
		requests = append(requests, externalRequest(info)...)
	}
	subcommands := shellSubcommands(command)
	save := make([]string, len(subcommands))
	for i, sub := range subcommands {
		save[i] = shellSavePattern(sub)
	}
	return append(requests, permission.Request{
		Action:    "shell",
		Resources: subcommands,
		Save:      save,
	}), nil
}

func (t Shell) Run(parent context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in shellInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	command := strings.TrimSpace(in.Command)
	if command == "" {
		return agent.ToolResult{}, fmt.Errorf("command must not be empty")
	}
	dir := env.Workspace
	if value := in.directory(); strings.TrimSpace(value) != "" {
		info, err := env.resolve(value)
		if err != nil {
			return agent.ToolResult{}, err
		}
		dir = info.abs
	}
	timeout := shellTimeout(in.Timeout, in.Background)
	if in.Background && env.Jobs == nil {
		return agent.ToolResult{}, fmt.Errorf("background commands are unavailable in this window")
	}
	shellEnv := []string{"LINGZHU_SESSION_ID=" + env.SessionID}
	if env.SecretEnv != nil {
		secrets := env.SecretEnv()
		names := make([]string, 0, len(secrets))
		for name := range secrets {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			shellEnv = append(shellEnv, name+"="+secrets[name])
		}
	}
	spec := job.Spec{
		ConversationID: env.ConversationID,
		CallID:         env.CallID,
		Command:        command,
		Workdir:        dir,
		Env:            shellEnv,
	}
	run, err := job.NewRun(spec)
	if err != nil {
		return agent.ToolResult{}, err
	}
	var out *cappedBuffer
	if !in.Background {
		out = &cappedBuffer{limit: shellMaxOutput}
		progress := &shellProgress{buf: out, progress: newProgressThrottle(parent)}
		run.Cmd.Stdout = progress
		run.Cmd.Stderr = run.Cmd.Stdout
	}
	done, err := run.Start()
	if err != nil {
		return agent.ToolResult{}, err
	}
	if in.Background {
		record, adoptErr := env.Jobs.Adopt(spec, run, done, timeout)
		if adoptErr != nil {
			job.Kill(run.Cmd)
			<-done
			return agent.ToolResult{}, adoptErr
		}
		return agent.ToolResult{Output: backgroundNotice(record)}, nil
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		text := out.String()
		return shellResult(text, err)
	case <-timer.C:
		select {
		case err := <-done:
			text := out.String()
			return shellResult(text, err)
		default:
		}
		if env.Jobs != nil {
			record, adoptErr := env.Jobs.Adopt(spec, run, done, 0)
			if adoptErr != nil {
				job.Kill(run.Cmd)
				<-done
				return agent.ToolResult{}, adoptErr
			}
			return agent.ToolResult{Output: backgroundTimeoutNotice(record, timeout)}, nil
		}
		job.Kill(run.Cmd)
		<-done
		text := out.String()
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		text += fmt.Sprintf("%s%s)", shellTimeoutMarker, timeout)
		return agent.ToolResult{Output: text}, nil
	case <-parent.Done():
		job.Kill(run.Cmd)
		<-done
		return agent.ToolResult{}, parent.Err()
	}
}

// shellTimeout is how long a command may run before it ends or moves to the background.
func shellTimeout(milliseconds int, background bool) time.Duration {
	if background && milliseconds <= 0 {
		return 0
	}
	timeout := shellDefaultTimeout
	if milliseconds > 0 {
		timeout = time.Duration(milliseconds) * time.Millisecond
	}
	if timeout > shellMaxTimeout {
		timeout = shellMaxTimeout
	}
	return timeout
}

// shellResult turns a finished foreground command into what the model reads.
func shellResult(text string, err error) (agent.ToolResult, error) {
	if err == nil {
		if text == "" {
			text = "(no output)"
		}
		return agent.ToolResult{Output: text}, nil
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return agent.ToolResult{}, err
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	text += fmt.Sprintf("%s%d)", shellExitMarker, exit.ExitCode())
	return agent.ToolResult{Output: text}, nil
}

// backgroundNotice tells the model that a command keeps running after its call returned.
func backgroundNotice(record job.Record) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Command is running in the background (shell ID: %s).\n", record.ID)
	if record.PID > 0 {
		fmt.Fprintf(&b, "PID: %d\n", record.PID)
	}
	b.WriteString("You will be notified when it finishes. Do not poll for completion; keep working on other tasks or end your response.")
	return b.String()
}

// backgroundTimeoutNotice tells the model that a foreground command outlived its timeout and kept running.
func backgroundTimeoutNotice(record job.Record, timeout time.Duration) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The command did not finish within its timeout of %s and was moved to the background (shell ID: %s).\n", timeout, record.ID)
	if record.PID > 0 {
		fmt.Fprintf(&b, "PID: %d\n", record.PID)
	}
	b.WriteString("Do not start another copy while it is running. You will be notified when it finishes.")
	return b.String()
}
