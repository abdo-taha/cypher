package github

import "strings"

// acceptanceCriteria reads the first explicit ATX section, including subheadings.
// Keep examples in fenced code from starting or ending the section.
func acceptanceCriteria(body string) string {
	lines := strings.Split(body, "\n")
	start, level := 0, 0
	var fence string
	for i, line := range lines {
		line = strings.TrimRight(line, " \t\r")
		if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
			continue
		}
		line = strings.TrimLeft(line, " ")
		if fence != "" {
			if strings.HasPrefix(line, fence) && strings.Trim(line, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fence = line[:len(line)-len(strings.TrimLeft(line, line[:1]))]
			continue
		}
		text := strings.TrimLeft(line, "#")
		depth := len(line) - len(text)
		if depth == 0 || depth > 6 || (text != "" && text[0] != ' ' && text[0] != '\t') {
			continue
		}
		if level != 0 {
			if depth <= level {
				return strings.TrimSpace(strings.Join(lines[start:i], "\n"))
			}
			continue
		}
		if strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(text), ":"), "acceptance criteria") {
			start, level = i+1, depth
		}
	}
	if level == 0 {
		return ""
	}
	return strings.TrimSpace(strings.Join(lines[start:], "\n"))
}
