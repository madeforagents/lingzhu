package app

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/workspace/skills"
)

// slashCommand is one Markdown command a /name prompt expands to.
type slashCommand struct {
	Name        string
	Description string
	Template    string
}

// discoverCommands reads the commands a workspace sees, project commands winning over global ones per name.
func discoverCommands(workspace, globalDir string) map[string]slashCommand {
	out := map[string]slashCommand{}
	scan := func(root string) {
		_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return nil
			}
			name := strings.TrimSuffix(filepath.ToSlash(rel), filepath.Ext(rel))
			data, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			meta, body := skills.ParseFrontmatter(string(data))
			out[name] = slashCommand{Name: name, Description: meta["description"], Template: strings.TrimRight(body, "\n")}
			return nil
		})
	}
	if globalDir != "" {
		scan(filepath.Join(globalDir, "commands"))
	}
	if workspace != "" {
		scan(filepath.Join(workspace, ".lingzhu", "commands"))
		scan(filepath.Join(workspace, ".lingzhu", "command"))
	}
	return out
}

// slashCommandFor splits a /name prompt and finds its command, when the text is one.
func (a *App) slashCommandFor(conv *agent.Conversation, text string) (slashCommand, string, bool) {
	if !strings.HasPrefix(text, "/") {
		return slashCommand{}, "", false
	}
	body := text[1:]
	name, rest, _ := strings.Cut(body, " ")
	name = strings.TrimSpace(name)
	if name == "" {
		return slashCommand{}, "", false
	}
	cmd, ok := discoverCommands(conv.Workspace, a.dataDir)[name]
	if !ok {
		return slashCommand{}, "", false
	}
	return cmd, strings.TrimSpace(rest), true
}

// expandCommand fills a template: shell blocks run through shell first, then $ARGUMENTS and $1..$9, with a bare argument appended when the template names none.
func expandCommand(cmd slashCommand, rest string, shell func(string) string) string {
	out := cmd.Template
	if shell != nil {
		out = replaceShellBlocks(out, shell)
	}
	used := false
	if strings.Contains(out, "$ARGUMENTS") {
		out = strings.ReplaceAll(out, "$ARGUMENTS", rest)
		used = true
	}
	args := splitCommandArgs(rest)
	for i := 1; i <= 9; i++ {
		marker := "$" + strconv.Itoa(i)
		if !strings.Contains(out, marker) {
			continue
		}
		used = true
		value := ""
		if i == 9 {
			if len(args) > 8 {
				value = strings.Join(args[8:], " ")
			}
		} else if i <= len(args) {
			value = args[i-1]
		}
		out = strings.ReplaceAll(out, marker, value)
	}
	if !used && strings.TrimSpace(rest) != "" {
		out = strings.TrimRight(out, "\n") + "\n\n" + rest
	}
	return out
}

// splitCommandArgs splits an argument string on whitespace, keeping quoted runs together.
func splitCommandArgs(text string) []string {
	var args []string
	var b strings.Builder
	var quote rune
	inField := false
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case quote == '"':
			if r == '\\' && i+1 < len(runes) {
				i++
				b.WriteRune(runes[i])
				continue
			}
			if r == '"' {
				quote = 0
			} else {
				b.WriteRune(r)
			}
		case quote == '\'':
			if r == '\'' {
				quote = 0
			} else {
				b.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			inField = true
		case r == ' ' || r == '\t':
			if inField {
				args = append(args, b.String())
				b.Reset()
				inField = false
			}
		default:
			inField = true
			b.WriteRune(r)
		}
	}
	if inField {
		args = append(args, b.String())
	}
	return args
}

// replaceShellBlocks substitutes each !`command` block with its run output.
func replaceShellBlocks(template string, shell func(string) string) string {
	var out strings.Builder
	rest := template
	for {
		start := strings.Index(rest, "!`")
		if start < 0 {
			out.WriteString(rest)
			break
		}
		end := strings.Index(rest[start+2:], "`")
		if end < 0 {
			out.WriteString(rest)
			break
		}
		out.WriteString(rest[:start])
		out.WriteString(shell(rest[start+2 : start+2+end]))
		rest = rest[start+2+end+1:]
	}
	return out.String()
}

// runCommandBlock asks permission for a template shell block and runs it in the workspace.
func (a *App) runCommandBlock(conv *agent.Conversation, command string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := a.authorizeTool(ctx, conv.ID, permission.Request{
		Action:    "shell",
		Resources: []string{command},
		Save:      []string{command},
	}); err != nil {
		return fmt.Sprintf("(not run: %s)", err)
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	if conv.Workspace != "" {
		cmd.Dir = conv.Workspace
	}
	cmd.Env = append(os.Environ(), "LINGZHU_SESSION_ID="+conv.SessionID)
	var buf bytes.Buffer
	cmd.Stdout = &limitedBuffer{buf: &buf, limit: 32 * 1024}
	cmd.Stderr = &limitedBuffer{buf: &buf, limit: 32 * 1024}
	_ = cmd.Run()
	return strings.TrimSpace(buf.String())
}

// limitedBuffer keeps at most limit bytes.
type limitedBuffer struct {
	buf   *bytes.Buffer
	limit int
	wrote int
}

func (w *limitedBuffer) Write(p []byte) (int, error) {
	if w.wrote < w.limit {
		keep := min(len(p), w.limit-w.wrote)
		w.buf.Write(p[:keep])
		w.wrote += keep
	}
	return len(p), nil
}
