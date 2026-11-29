package tool

import (
	"regexp"
	"runtime"
	"strings"
)

// globRegexp turns a glob into a regular expression. It supports "*", "?",
// character classes, "{a,b}" alternatives, and "**" across path separators.
func globRegexp(pattern string) (*regexp.Regexp, error) {
	pattern = strings.ReplaceAll(pattern, `\`, "/")
	var b strings.Builder
	if runtime.GOOS == "windows" {
		b.WriteString("(?i)")
	}
	b.WriteString("^")
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch c {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				i++
				if i+1 < len(pattern) && pattern[i+1] == '/' {
					i++
					b.WriteString("(?:.*/)?")
				} else {
					b.WriteString(".*")
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		case '[':
			end := strings.IndexByte(pattern[i+1:], ']')
			if end < 0 {
				b.WriteString(`\[`)
				continue
			}
			class := pattern[i : i+end+2]
			if strings.HasPrefix(class, "[!") {
				class = "[^" + class[2:]
			}
			b.WriteString(class)
			i += end + 1
		case '{':
			end := strings.IndexByte(pattern[i+1:], '}')
			if end < 0 {
				b.WriteString(`\{`)
				continue
			}
			parts := strings.Split(pattern[i+1:i+1+end], ",")
			b.WriteString("(?:")
			for j, part := range parts {
				if j > 0 {
					b.WriteString("|")
				}
				b.WriteString(regexp.QuoteMeta(part))
			}
			b.WriteString(")")
			i += end + 1
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	return regexp.Compile(b.String())
}

// globMatch reports whether name matches pattern. A pattern without a slash
// also matches a file's base name at any depth.
func globMatch(re *regexp.Regexp, pattern, name string) bool {
	if re.MatchString(name) {
		return true
	}
	if !strings.Contains(pattern, "/") {
		base := name
		if index := strings.LastIndexByte(base, '/'); index >= 0 {
			base = base[index+1:]
		}
		return re.MatchString(base)
	}
	return false
}

// hasHidden reports whether any path segment starts with a dot.
func hasHidden(name string) bool {
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") && part != "." && part != ".." {
			return true
		}
	}
	return false
}
