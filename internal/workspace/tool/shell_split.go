package tool

import "strings"

// shellSubcommands splits a command line into the commands it runs, at top-level &&, ||, ;, |, & and newlines. Quotes and parenthesised groups keep their separators.
func shellSubcommands(command string) []string {
	var parts []string
	var b strings.Builder
	flush := func() {
		if text := strings.TrimSpace(b.String()); text != "" {
			parts = append(parts, text)
		}
		b.Reset()
	}
	var quote rune
	depth := 0
	runes := []rune(command)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if quote == '"' && r == '\\' && i+1 < len(runes) {
			b.WriteRune(r)
			b.WriteRune(runes[i+1])
			i++
			continue
		}
		switch {
		case quote != 0:
			b.WriteRune(r)
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
			b.WriteRune(r)
		case r == '(':
			depth++
			b.WriteRune(r)
		case r == ')':
			if depth > 0 {
				depth--
			}
			b.WriteRune(r)
		case depth == 0 && (r == ';' || r == '&' || r == '|' || r == '\n'):
			if (r == '&' || r == '|') && i+1 < len(runes) && runes[i+1] == r {
				i++
			}
			flush()
		default:
			b.WriteRune(r)
		}
	}
	flush()
	return parts
}

// shellSavePattern is the remembered shape of one subcommand: its first two words and anything after, so "git status --porcelain" remembers "git status *".
func shellSavePattern(subcommand string) string {
	fields := strings.Fields(subcommand)
	for len(fields) > 0 && isEnvAssignment(fields[0]) {
		fields = fields[1:]
	}
	if len(fields) == 0 {
		return subcommand
	}
	if len(fields) == 1 {
		return fields[0] + " *"
	}
	return fields[0] + " " + fields[1] + " *"
}

// isEnvAssignment reports whether a word looks like NAME=value before a command.
func isEnvAssignment(word string) bool {
	name, _, ok := strings.Cut(word, "=")
	if !ok || name == "" {
		return false
	}
	for i, r := range name {
		if r == '_' || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') || (i > 0 && '0' <= r && r <= '9') {
			continue
		}
		return false
	}
	return true
}
