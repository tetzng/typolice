package prose

import (
	"regexp"
	"strings"
)

const (
	quotedModule = `(?:"[^" \t\r\n]+"|'[^' \t\r\n]+')`
	importClause = `(?:[\w$]+|(?:[\w$]+[ \t]*,[ \t]*)?(?:\{[\w$ ,\t]+\}|\*[ \t]+as[ \t]+[\w$]+))`
	moduleName   = `[a-zA-Z_]\w*(?:\.\w+)*`
	moduleAlias  = moduleName + `(?:[ \t]+as[ \t]+\w+)?`
)

var (
	awsCommand = regexp.MustCompile(`^aws[ \t]+(?:s3[ \t]+(?:cp|ls|mb|mv|presign|rb|rm|sync)|` +
		`[a-z0-9-]+[ \t]+(?:describe|get|list|put|create|delete|update|start|stop)-[a-z0-9-]+)\b`)
	installCommand = regexp.MustCompile(`^npm[ \t]+(?:install|i)[ \t]+`)
	importTarget   = regexp.MustCompile(`^(?:(?:import|require)[ \t]*\([ \t]*` + quotedModule + `[ \t]*\)|` +
		`import[ \t]+(?:` + importClause + `[ \t]+from[ \t]+)?` + quotedModule + `)`)
	pythonImport = regexp.MustCompile(`^(?:from[ \t]+` + moduleName + `[ \t]+)?import[ \t]+` +
		moduleAlias + `(?:[ \t]*,[ \t]*` + moduleAlias + `)*[ \t]*(?:[;\r\n#]|$)`)
)

func lineStart(prefix string) bool {
	prefix = strings.TrimRight(prefix, " \t")
	return prefix == "" || strings.HasSuffix(prefix, "\n")
}

func commandLength(text string, i int) int {
	s := text[i:]
	if len(s) < 3 {
		return 0
	}
	if i > 0 && (text[i-1] == '-' || wordBefore(text[:i])) {
		return 0
	}
	var prefix string
	switch s[:3] {
	case "aws":
		prefix = awsCommand.FindString(s)
		if len(prefix) < len(s) && s[len(prefix)] == '-' {
			return 0
		}
	case "npm":
		prefix = installCommand.FindString(s)
	case "imp", "fro", "req":
		if lineStart(text[:i]) {
			if target := pythonImport.FindString(s); target != "" {
				return len(strings.TrimRight(target, ";\r\n#"))
			}
		}
		return len(importTarget.FindString(s))
	default:
		if !lineStart(text[:i]) {
			return 0
		}
		switch {
		case strings.HasPrefix(s, "$ "), strings.HasPrefix(s, "% "):
			end, _ := commandEnd(s, 2, true)
			return end
		case strings.HasPrefix(s, "echo "), strings.HasPrefix(s, "cat "), strings.HasPrefix(s, "printf "):
			if end, piped := commandEnd(s, 0, false); piped {
				return end
			}
		}
	}
	if prefix == "" {
		return 0
	}
	end, _ := commandEnd(s, len(prefix), false)
	return end
}

func commandEnd(s string, end int, prompt bool) (int, bool) {
	install := strings.HasPrefix(s, "npm")
	piped := false
	copyFiles := false
	switch s[strings.LastIndexAny(s[:end], " \t")+1 : end] {
	case "cp", "mv", "sync":
		copyFiles = true
	}
	args := 0
	for end < len(s) {
		i := end
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '|') {
			i++
		}
		if i == len(s) {
			break
		}
		pipe := strings.Contains(s[end:i], "|")
		if pipe || s[i] == '-' {
			copyFiles = false
		}
		if copyFiles && args == 2 {
			break
		}
		args++
		j := argumentEnd(s, i)
		if j == i {
			break
		}
		piped = piped || pipe
		if !prompt && !piped {
			if install && 'A' <= s[i] && s[i] <= 'Z' {
				break
			}
			switch s[i:j] {
			case "and", "or", "then", "to", "for", "in", "with", "aws":
				return end, piped
			}
		}
		end = j
		if s[end-1] == '.' && s[i:j] != "." && s[i:j] != ".." {
			break
		}
	}
	return end, piped
}

func argumentEnd(s string, i int) int {
	if s[i] == '\'' || s[i] == '"' {
		n := strings.IndexAny(s[i+1:], s[i:i+1]+"\r\n")
		if n < 0 || s[i+1+n] != s[i] {
			return i
		}
		return i + n + 2
	}
	if s[i] == '#' {
		return i
	}
	for {
		i = addressEnd(s, i, false)
		if i == len(s) || !strings.ContainsRune("$^*{}", rune(s[i])) {
			return i
		}
		i++
	}
}
